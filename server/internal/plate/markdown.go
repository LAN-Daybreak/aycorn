package plate

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

// Body holds a decoded description so rendering Markdown and inspecting
// attachment references can share a single JSON decode.
type Body struct {
	nodes    []map[string]any
	fallback string
}

func ParseBody(bodyJSON string) Body {
	trimmed := strings.TrimSpace(bodyJSON)
	if trimmed == "" || trimmed == "[]" {
		return Body{}
	}
	var nodes []map[string]any
	if err := json.Unmarshal([]byte(trimmed), &nodes); err != nil {
		// Preserve unreadable descriptions as text without trusting any nodes.
		return Body{fallback: trimmed}
	}
	return Body{nodes: nodes}
}

// ToMarkdown converts a Plate.js Slate JSON document array into readable
// Markdown so LLMs can inspect task descriptions without raw Slate JSON noise.
func ToMarkdown(bodyJSON string) string {
	md, _ := ToMarkdownWithMeta(bodyJSON)
	return md
}

// ToMarkdownWithMeta converts a Plate.js Slate JSON document array into
// Markdown and reports whether lossy=true when the document contains rich
// nodes or marks (such as tables, images, colors, underline, mentions, or
// toggles) that cannot be faithfully preserved by Markdown replacement.
func ToMarkdownWithMeta(bodyJSON string) (string, bool) {
	return ParseBody(bodyJSON).MarkdownWithMeta()
}

func (b Body) MarkdownWithMeta() (string, bool) {
	if b.fallback != "" {
		return b.fallback, true
	}

	lossy := false
	var lines []string
	for _, node := range b.nodes {
		rendered, nodeLossy := renderBlock(node, 0)
		if nodeLossy {
			lossy = true
		}
		lines = append(lines, rendered)
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), lossy
}

// AppendMarkdown appends Markdown-parsed Plate nodes to an existing Plate.js
// JSON body array without modifying or stripping any existing rich nodes.
func AppendMarkdown(existingBodyJSON, extraMarkdown string) string {
	extraJSON := FromMarkdown(extraMarkdown)
	if extraJSON == "[]" {
		trimmed := strings.TrimSpace(existingBodyJSON)
		if trimmed == "" {
			return "[]"
		}
		return trimmed
	}

	var extraNodes []json.RawMessage
	if err := json.Unmarshal([]byte(extraJSON), &extraNodes); err != nil {
		return existingBodyJSON
	}

	var existingNodes []json.RawMessage
	trimmed := strings.TrimSpace(existingBodyJSON)
	if trimmed != "" && trimmed != "[]" {
		if err := json.Unmarshal([]byte(trimmed), &existingNodes); err != nil {
			existingNodes = nil
		}
	}

	combined := append(existingNodes, extraNodes...)
	encoded, err := json.Marshal(combined)
	if err != nil {
		return extraJSON
	}
	return string(encoded)
}

// BodyOrMarkdown returns bodyJSON, or a body rebuilt from markdown when the
// stored body is empty ("" or "[]"), e.g. imported or seeded documents. Append
// helpers start from it so they never drop content that exists only as Markdown.
func BodyOrMarkdown(bodyJSON, markdown string) string {
	trimmed := strings.TrimSpace(bodyJSON)
	if trimmed == "" || trimmed == "[]" {
		return FromMarkdown(markdown)
	}
	return trimmed
}

// AppendLinkListItem appends a bulleted link to `url` labelled `title` to a
// document's Plate body and Markdown. The link node is built directly (not
// parsed from Markdown) so titles containing `[`, `]` or `\` stay clickable.
// An empty body is first rebuilt from the Markdown so existing content is kept.
// The Markdown line joins a trailing bullet list tightly.
func AppendLinkListItem(bodyJSON, markdown, title, url string) (newBody, newMarkdown string) {
	base := BodyOrMarkdown(bodyJSON, markdown)
	var nodes []any
	if err := json.Unmarshal([]byte(base), &nodes); err != nil {
		nodes = nil
	}
	item := map[string]any{
		"type":          "p",
		"indent":        float64(1),
		"listStyleType": "disc",
		"children": []any{
			map[string]any{"text": ""},
			map[string]any{
				"type":     "a",
				"url":      url,
				"children": []any{map[string]any{"text": title}},
			},
			map[string]any{"text": ""},
		},
	}
	encoded, err := json.Marshal(append(nodes, item))
	if err != nil {
		encoded = []byte(base)
	}

	line, _ := renderBlock(item, 0)
	existing := strings.TrimRight(markdown, "\r\n \t")
	switch {
	case strings.TrimSpace(existing) == "":
		newMarkdown = line
	case endsWithBulletItem(existing):
		newMarkdown = existing + "\n" + line
	default:
		newMarkdown = existing + "\n\n" + line
	}
	return string(encoded), newMarkdown
}

func endsWithBulletItem(markdown string) bool {
	last := markdown
	if idx := strings.LastIndexByte(markdown, '\n'); idx >= 0 {
		last = markdown[idx+1:]
	}
	last = strings.TrimLeft(last, " \t")
	return strings.HasPrefix(last, "- ") || strings.HasPrefix(last, "* ") || strings.HasPrefix(last, "+ ")
}

func renderBlock(node map[string]any, depth int) (string, bool) {
	nodeType, _ := node["type"].(string)
	indent := 0
	if v, ok := node["indent"].(float64); ok && v > 0 {
		indent = int(v) - 1
		if indent < 0 {
			indent = 0
		}
	}
	pad := strings.Repeat("  ", depth+indent)

	// Plate v53 indent-list style on paragraph nodes.
	if listStyle, ok := node["listStyleType"].(string); ok && listStyle != "" {
		content, lossy := renderInlineChildren(node)
		switch listStyle {
		case "todo":
			checked, _ := node["checked"].(bool)
			box := "[ ]"
			if checked {
				box = "[x]"
			}
			return pad + "- " + box + " " + content, lossy
		case "decimal":
			return pad + "1. " + content, lossy
		default:
			return pad + "- " + content, lossy
		}
	}

	switch nodeType {
	case "h1":
		s, l := renderInlineChildren(node)
		return "# " + s, l
	case "h2":
		s, l := renderInlineChildren(node)
		return "## " + s, l
	case "h3":
		s, l := renderInlineChildren(node)
		return "### " + s, l
	case "h4":
		s, l := renderInlineChildren(node)
		return "#### " + s, l
	case "h5":
		s, l := renderInlineChildren(node)
		return "##### " + s, l
	case "h6":
		s, l := renderInlineChildren(node)
		return "###### " + s, l
	case "blockquote":
		s, l := renderInlineChildren(node)
		return "> " + strings.ReplaceAll(s, "\n", "\n> "), l
	case "hr":
		return "---", false
	case "code_block":
		lang, _ := node["lang"].(string)
		var codeLines []string
		for _, child := range childMaps(node) {
			codeLines = append(codeLines, renderPlainText(child))
		}
		codeBody := strings.Join(codeLines, "\n")
		fence := "```"
		for strings.Contains(codeBody, fence) {
			fence += "`"
		}
		return fence + lang + "\n" + codeBody + "\n" + fence, false
	case "table":
		return renderTable(node)
	case "img":
		src, _ := node["url"].(string)
		alt, _ := node["alt"].(string)
		if alt == "" {
			if capNodes, ok := node["caption"].([]any); ok {
				var parts []string
				for _, item := range capNodes {
					if m, ok := item.(map[string]any); ok {
						if txt := strings.TrimSpace(renderPlainText(m)); txt != "" {
							parts = append(parts, txt)
						}
					}
				}
				alt = strings.Join(parts, " ")
			}
		}
		if src != "" && isSafeImageURL(src) {
			return "![" + escapeMarkdownText(alt) + "](" + src + ")", true
		}
		return "", true
	case "ul", "ol":
		lossy := false
		var items []string
		prefix := "- "
		if nodeType == "ol" {
			prefix = "1. "
		}
		for _, child := range childMaps(node) {
			s, l := renderListItem(child, depth+1)
			if l {
				lossy = true
			}
			items = append(items, pad+prefix+s)
		}
		return strings.Join(items, "\n"), lossy
	case "li":
		s, l := renderListItem(node, depth+1)
		return pad + "- " + s, l
	case "callout":
		s, _ := renderInlineChildren(node)
		return "> " + s, true
	case "p", "":
		return renderInlineChildren(node)
	default:
		// Unsupported rich block (e.g. table, img, toggle, equation): preserve text and flag lossy.
		s, _ := renderInlineChildren(node)
		return s, true
	}
}

func renderTable(node map[string]any) (string, bool) {
	// Plate tables carry layout/header metadata that plain Markdown replacement
	// cannot round-trip without losing formatting, so flag lossy=true.
	lossy := true

	rawRows := childMaps(node)
	if len(rawRows) == 0 {
		return "", lossy
	}

	var rows [][]string
	maxCols := 0
	for _, tr := range rawRows {
		cells := childMaps(tr)
		if len(cells) == 0 {
			continue
		}
		row := make([]string, 0, len(cells))
		for _, cell := range cells {
			if v, ok := cell["colSpan"].(float64); ok && v > 1 {
				lossy = true
			}
			if v, ok := cell["rowSpan"].(float64); ok && v > 1 {
				lossy = true
			}
			cellBlocks := childMaps(cell)
			var parts []string
			if len(cellBlocks) > 0 {
				for _, b := range cellBlocks {
					txt, l := renderInlineChildren(b)
					if l {
						lossy = true
					}
					parts = append(parts, txt)
				}
			} else {
				txt, l := renderInlineChildren(cell)
				if l {
					lossy = true
				}
				parts = append(parts, txt)
			}
			cellText := strings.Join(parts, "<br/>")
			cellText = strings.ReplaceAll(cellText, "\n", "<br/>")
			cellText = strings.ReplaceAll(cellText, "|", `\|`)
			row = append(row, strings.TrimSpace(cellText))
		}
		if len(row) > maxCols {
			maxCols = len(row)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 || maxCols == 0 {
		return "", lossy
	}

	formatRow := func(cols []string) string {
		padded := make([]string, maxCols)
		for i := 0; i < maxCols; i++ {
			if i < len(cols) {
				padded[i] = cols[i]
			}
		}
		return "| " + strings.Join(padded, " | ") + " |"
	}

	sep := make([]string, maxCols)
	for i := range sep {
		sep[i] = "---"
	}

	out := make([]string, 0, len(rows)+1)
	out = append(out, formatRow(rows[0]))
	out = append(out, "| "+strings.Join(sep, " | ")+" |")
	for _, row := range rows[1:] {
		out = append(out, formatRow(row))
	}
	return strings.Join(out, "\n"), lossy
}

func renderListItem(node map[string]any, depth int) (string, bool) {
	lossy := false
	var parts []string
	for _, child := range childMaps(node) {
		ct, _ := child["type"].(string)
		if ct == "ul" || ct == "ol" {
			s, l := renderBlock(child, depth)
			if l {
				lossy = true
			}
			parts = append(parts, "\n"+s)
		} else {
			s, l := renderInlineChildren(child)
			if l {
				lossy = true
			}
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return renderInlineChildren(node)
	}
	return strings.Join(parts, ""), lossy
}

func hasUnsupportedLeafMarks(node map[string]any) bool {
	for _, key := range []string{"underline", "color", "backgroundColor", "highlight", "kbd", "sub", "sup", "comment"} {
		if v, ok := node[key]; ok && v != nil && v != false && v != "" {
			return true
		}
	}
	return false
}

func renderInlineChildren(node map[string]any) (string, bool) {
	if text, ok := node["text"].(string); ok {
		return formatLeaf(node, text), hasUnsupportedLeafMarks(node)
	}
	lossy := false
	var b strings.Builder
	for _, child := range childMaps(node) {
		if text, ok := child["text"].(string); ok {
			if hasUnsupportedLeafMarks(child) {
				lossy = true
			}
			b.WriteString(formatLeaf(child, text))
			continue
		}
		ct, _ := child["type"].(string)
		switch ct {
		case "a":
			href, _ := child["url"].(string)
			label, l := renderInlineChildren(child)
			if l {
				lossy = true
			}
			if href != "" && isSafeLinkURL(href) {
				b.WriteString("[" + label + "](" + href + ")")
			} else {
				b.WriteString(label)
			}
		case "code_line":
			b.WriteString(renderPlainText(child))
		default:
			lossy = true
			s, _ := renderInlineChildren(child)
			b.WriteString(s)
		}
	}
	return b.String(), lossy
}

func renderPlainText(node map[string]any) string {
	if text, ok := node["text"].(string); ok {
		return text
	}
	var b strings.Builder
	for _, child := range childMaps(node) {
		b.WriteString(renderPlainText(child))
	}
	return b.String()
}

func escapeMarkdownText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\', '*', '`', '~', '[', ']':
			b.WriteByte('\\')
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func unescapeMarkdownText(s string) string {
	if !strings.ContainsRune(s, '\\') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case '\\', '*', '`', '~', '[', ']', '_':
				b.WriteByte(s[i+1])
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func formatLeaf(node map[string]any, text string) string {
	if text == "" {
		return ""
	}
	if v, _ := node["code"].(bool); v {
		return "`" + text + "`"
	}
	out := escapeMarkdownText(text)
	if v, _ := node["bold"].(bool); v {
		out = "**" + out + "**"
	}
	if v, _ := node["italic"].(bool); v {
		out = "*" + out + "*"
	}
	if v, _ := node["strikethrough"].(bool); v {
		out = "~~" + out + "~~"
	}
	return out
}

func childMaps(node map[string]any) []map[string]any {
	raw, ok := node["children"].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func isSafeLinkURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	// Browsers treat `\` as `/`, so `/\evil.example` would navigate off-site.
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n\\") {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto", "tel":
		return true
	case "":
		// Allow in-document heading anchors (#overview) and safe single-slash
		// root-relative internal links (/document/42#intro) while rejecting
		// protocol-relative URLs (//evil.example), their encoded forms, and
		// bare schemes.
		if strings.HasPrefix(trimmed, "#") {
			return len(trimmed) > 1
		}
		lower := strings.ToLower(trimmed)
		return u.Host == "" &&
			strings.HasPrefix(trimmed, "/") &&
			!strings.HasPrefix(trimmed, "//") &&
			!strings.HasPrefix(lower, "/%2f") &&
			!strings.HasPrefix(lower, "/%5c")
	default:
		return false
	}
}

func isSafeImageURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n") {
		return false
	}
	if strings.HasPrefix(trimmed, "/api/attachment/") || strings.HasPrefix(trimmed, "/api/document/attachment/") {
		return !strings.Contains(trimmed, "..")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Host != ""
	default:
		return false
	}
}

func parseFenceOpen(trimmed string) (fenceChar byte, fenceLen int, lang string, ok bool) {
	if len(trimmed) < 3 {
		return 0, 0, "", false
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0, "", false
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	info := strings.TrimSpace(trimmed[n:])
	if ch == '`' && strings.ContainsRune(info, '`') {
		return 0, 0, "", false
	}
	if fields := strings.Fields(info); len(fields) > 0 {
		lang = fields[0]
	}
	return ch, n, lang, true
}

func isFenceClose(trimmed string, fenceChar byte, minLen int) bool {
	if len(trimmed) < minLen {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] != fenceChar {
			return false
		}
	}
	return true
}

func splitTableRow(line string) []string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "|") {
		trimmed = trimmed[1:]
	}
	if strings.HasSuffix(trimmed, "|") && !isEscapedAt(trimmed, len(trimmed)-1) {
		trimmed = trimmed[:len(trimmed)-1]
	}
	var cells []string
	var cur strings.Builder
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] == '\\' && i+1 < len(trimmed) && trimmed[i+1] == '|' {
			cur.WriteByte('|')
			i++
			continue
		}
		if trimmed[i] == '|' {
			cells = append(cells, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(trimmed[i])
	}
	cells = append(cells, strings.TrimSpace(cur.String()))
	return cells
}

func isTableSeparatorLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, "-") || !strings.Contains(trimmed, "|") {
		return false
	}
	cells := splitTableRow(trimmed)
	if len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		if !reTableSepCell.MatchString(cell) {
			return false
		}
	}
	return true
}

var (
	reOrderedList  = regexp.MustCompile(`^(\s*)\d+\.\s+(.*)$`)
	reBulletList   = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)
	reTodoList     = regexp.MustCompile(`^(\s*)[-*+]\s+\[([ xX])\]\s+(.*)$`)
	reHeading      = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	reBlockImage   = regexp.MustCompile("^!\\[([^\\]]*)\\]\\(([^)\\s]+)(?:\\s+\"[^\"]*\")?\\)$")
	reTableSepCell = regexp.MustCompile(`^:?-{1,}:?$`)
	reYAMLKeyLine  = regexp.MustCompile(`^[A-Za-z0-9_.-]+\s*:`)
	// Link labels may contain backslash-escaped characters (e.g. `\]`), which
	// ToMarkdown emits for titles containing Markdown syntax.
	reInlineToken = regexp.MustCompile("`([^`]+)`|\\[((?:\\\\.|[^\\]\\\\])+)\\]\\(([^)\\s]+)\\)|\\*\\*([^*]+)\\*\\*|~~([^~]+)~~|\\*([^*]+)\\*")
)

// parseYAMLFrontmatter detects a leading YAML frontmatter block (`---\n...\n---`)
// containing at least one key: value line, returning its content lines and the
// index of the closing delimiter line.
func parseYAMLFrontmatter(lines []string) ([]string, int, bool) {
	if len(lines) < 3 || strings.TrimSpace(lines[0]) != "---" {
		return nil, 0, false
	}
	hasKey := false
	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "---" || trimmed == "..." {
			if i == 1 || !hasKey {
				return nil, 0, false
			}
			return lines[1:i], i, true
		}
		if reYAMLKeyLine.MatchString(trimmed) {
			hasKey = true
		}
	}
	return nil, 0, false
}

// FromMarkdown converts Markdown text into a valid Plate.js JSON document
// array compatible with Aycorn's Plate v53 rich-text editor.
func FromMarkdown(md string) string {
	normalized := strings.ReplaceAll(md, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return "[]"
	}

	lines := strings.Split(normalized, "\n")
	nodes := make([]map[string]any, 0, len(lines))

	startIdx := 0
	if fmLines, closeIdx, ok := parseYAMLFrontmatter(lines); ok {
		codeLines := make([]map[string]any, 0, len(fmLines))
		for _, fl := range fmLines {
			codeLines = append(codeLines, map[string]any{
				"type":     "code_line",
				"children": []map[string]any{{"text": fl}},
			})
		}
		nodes = append(nodes, map[string]any{
			"type":     "code_block",
			"lang":     "yaml",
			"children": codeLines,
		})
		startIdx = closeIdx + 1
	}

	for i := startIdx; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			continue
		}

		// Fenced code block (``` or ~~~).
		if fenceChar, fenceLen, lang, ok := parseFenceOpen(trimmed); ok {
			var codeLines []map[string]any
			for i++; i < len(lines); i++ {
				if isFenceClose(strings.TrimSpace(lines[i]), fenceChar, fenceLen) {
					break
				}
				codeLines = append(codeLines, map[string]any{
					"type":     "code_line",
					"children": []map[string]any{{"text": lines[i]}},
				})
			}
			if len(codeLines) == 0 {
				codeLines = []map[string]any{{
					"type":     "code_line",
					"children": []map[string]any{{"text": ""}},
				}}
			}
			block := map[string]any{
				"type":     "code_block",
				"children": codeLines,
			}
			if lang != "" {
				block["lang"] = lang
			}
			nodes = append(nodes, block)
			continue
		}

		// GFM table (header row + separator row + 0..N body rows).
		if strings.Contains(trimmed, "|") && i+1 < len(lines) && isTableSeparatorLine(lines[i+1]) {
			headerCells := splitTableRow(line)
			colCount := len(headerCells)
			headerRow := make([]map[string]any, 0, colCount)
			for _, cell := range headerCells {
				headerRow = append(headerRow, map[string]any{
					"type":     "th",
					"children": []map[string]any{{"type": "p", "children": parseInline(cell)}},
				})
			}
			tableRows := []map[string]any{
				{"type": "tr", "children": headerRow},
			}
			i += 2
			for i < len(lines) {
				rowTrimmed := strings.TrimSpace(lines[i])
				if rowTrimmed == "" || !strings.Contains(rowTrimmed, "|") {
					i--
					break
				}
				if _, _, _, isFence := parseFenceOpen(rowTrimmed); isFence {
					i--
					break
				}
				if strings.HasPrefix(rowTrimmed, "#") || strings.HasPrefix(rowTrimmed, ">") {
					i--
					break
				}
				cells := splitTableRow(lines[i])
				rowCells := make([]map[string]any, 0, max(colCount, len(cells)))
				for c := 0; c < max(colCount, len(cells)); c++ {
					text := ""
					if c < len(cells) {
						text = cells[c]
					}
					rowCells = append(rowCells, map[string]any{
						"type":     "td",
						"children": []map[string]any{{"type": "p", "children": parseInline(text)}},
					})
				}
				tableRows = append(tableRows, map[string]any{
					"type":     "tr",
					"children": rowCells,
				})
				i++
			}
			nodes = append(nodes, map[string]any{
				"type":     "table",
				"children": tableRows,
			})
			continue
		}

		// Standalone Markdown image block: ![alt](url).
		if m := reBlockImage.FindStringSubmatch(trimmed); m != nil {
			alt := unescapeMarkdownText(m[1])
			src := m[2]
			if isSafeImageURL(src) {
				imgNode := map[string]any{
					"type":     "img",
					"url":      src,
					"children": []map[string]any{{"text": ""}},
				}
				if alt != "" {
					imgNode["alt"] = alt
				}
				nodes = append(nodes, imgNode)
			} else if alt != "" {
				nodes = append(nodes, map[string]any{
					"type":     "p",
					"children": []map[string]any{{"text": alt}},
				})
			}
			continue
		}

		// Horizontal rule.
		if trimmed == "---" || trimmed == "***" || trimmed == "___" {
			nodes = append(nodes, map[string]any{
				"type":     "hr",
				"children": []map[string]any{{"text": ""}},
			})
			continue
		}

		// Heading.
		if m := reHeading.FindStringSubmatch(trimmed); m != nil {
			level := len(m[1])
			nodes = append(nodes, map[string]any{
				"type":     "h" + string(rune('0'+level)),
				"children": parseInline(m[2]),
			})
			continue
		}

		// Blockquote: consecutive "> " lines form one blockquote whose lines
		// are joined by soft line breaks.
		if isBlockquoteLine(trimmed) {
			var children []map[string]any
			for ; i < len(lines); i++ {
				quoteLine := strings.TrimSpace(lines[i])
				if !isBlockquoteLine(quoteLine) {
					break
				}
				if children != nil {
					children = append(children, map[string]any{"text": "\n"})
				}
				text := strings.TrimPrefix(strings.TrimPrefix(quoteLine, ">"), " ")
				children = append(children, parseInline(text)...)
			}
			i--
			nodes = append(nodes, map[string]any{
				"type":     "blockquote",
				"children": children,
			})
			continue
		}

		// Todo list item (- [ ] / - [x]).
		if m := reTodoList.FindStringSubmatch(line); m != nil {
			indent := len(m[1])/2 + 1
			checked := strings.EqualFold(m[2], "x")
			nodes = append(nodes, map[string]any{
				"type":          "p",
				"indent":        indent,
				"listStyleType": "todo",
				"checked":       checked,
				"children":      parseInline(m[3]),
			})
			continue
		}

		// Bullet list item.
		if m := reBulletList.FindStringSubmatch(line); m != nil {
			indent := len(m[1])/2 + 1
			nodes = append(nodes, map[string]any{
				"type":          "p",
				"indent":        indent,
				"listStyleType": "disc",
				"children":      parseInline(m[2]),
			})
			continue
		}

		// Ordered list item.
		if m := reOrderedList.FindStringSubmatch(line); m != nil {
			indent := len(m[1])/2 + 1
			nodes = append(nodes, map[string]any{
				"type":          "p",
				"indent":        indent,
				"listStyleType": "decimal",
				"children":      parseInline(m[2]),
			})
			continue
		}

		// Regular paragraph.
		nodes = append(nodes, map[string]any{
			"type":     "p",
			"children": parseInline(line),
		})
	}

	if len(nodes) == 0 {
		return "[]"
	}
	encoded, err := json.Marshal(nodes)
	if err != nil {
		return "[]"
	}
	return string(encoded)
}

func isBlockquoteLine(trimmed string) bool {
	return strings.HasPrefix(trimmed, "> ") || trimmed == ">"
}

func isEscapedAt(s string, idx int) bool {
	backslashes := 0
	for i := idx - 1; i >= 0 && s[i] == '\\'; i-- {
		backslashes++
	}
	return backslashes%2 == 1
}

func parseInline(text string) []map[string]any {
	if text == "" {
		return []map[string]any{{"text": ""}}
	}

	matches := reInlineToken.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return []map[string]any{{"text": unescapeMarkdownText(text)}}
	}

	nodes := make([]map[string]any, 0, len(matches)*2+1)
	pos := 0
	for _, m := range matches {
		if isEscapedAt(text, m[0]) {
			continue
		}
		if m[0] > pos {
			nodes = append(nodes, map[string]any{"text": unescapeMarkdownText(text[pos:m[0]])})
		}
		switch {
		case m[2] != -1: // `code`
			nodes = append(nodes, map[string]any{"text": text[m[2]:m[3]], "code": true})
		case m[4] != -1: // [label](url)
			label := unescapeMarkdownText(text[m[4]:m[5]])
			href := text[m[6]:m[7]]
			if isSafeLinkURL(href) {
				nodes = append(nodes, map[string]any{
					"type":     "a",
					"url":      href,
					"children": []map[string]any{{"text": label}},
				})
			} else {
				nodes = append(nodes, map[string]any{"text": label})
			}
		case m[8] != -1: // **bold**
			nodes = append(nodes, map[string]any{"text": unescapeMarkdownText(text[m[8]:m[9]]), "bold": true})
		case m[10] != -1: // ~~strike~~
			nodes = append(nodes, map[string]any{"text": unescapeMarkdownText(text[m[10]:m[11]]), "strikethrough": true})
		case m[12] != -1: // *italic*
			nodes = append(nodes, map[string]any{"text": unescapeMarkdownText(text[m[12]:m[13]]), "italic": true})
		}
		pos = m[1]
	}
	if pos < len(text) {
		nodes = append(nodes, map[string]any{"text": unescapeMarkdownText(text[pos:])})
	}
	if len(nodes) == 0 {
		return []map[string]any{{"text": ""}}
	}
	return nodes
}
