package plate

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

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
	trimmed := strings.TrimSpace(bodyJSON)
	if trimmed == "" || trimmed == "[]" {
		return "", false
	}
	var nodes []map[string]any
	if err := json.Unmarshal([]byte(trimmed), &nodes); err != nil {
		return trimmed, true
	}

	lossy := false
	var lines []string
	for _, node := range nodes {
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
		return "> " + s, l
	case "hr":
		return "---", false
	case "code_block":
		lang, _ := node["lang"].(string)
		var codeLines []string
		for _, child := range childMaps(node) {
			codeLines = append(codeLines, renderPlainText(child))
		}
		return "```" + lang + "\n" + strings.Join(codeLines, "\n") + "\n```", false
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
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto", "tel":
		return true
	default:
		return false
	}
}

var (
	reOrderedList = regexp.MustCompile(`^(\s*)\d+\.\s+(.*)$`)
	reBulletList  = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)
	reTodoList    = regexp.MustCompile(`^(\s*)[-*+]\s+\[([ xX])\]\s+(.*)$`)
	reHeading     = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	reInlineToken = regexp.MustCompile("`([^`]+)`|\\[([^\\]]+)\\]\\(([^)\\s]+)\\)|\\*\\*([^*]+)\\*\\*|~~([^~]+)~~|\\*([^*]+)\\*")
)

// FromMarkdown converts Markdown text into a valid Plate.js JSON document
// array compatible with Aycorn's Plate v53 rich-text editor.
func FromMarkdown(md string) string {
	normalized := strings.ReplaceAll(md, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return "[]"
	}

	lines := strings.Split(normalized, "\n")
	nodes := make([]map[string]any, 0, len(lines))

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			continue
		}

		// Fenced code block.
		if strings.HasPrefix(trimmed, "```") {
			lang := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			var codeLines []map[string]any
			for i++; i < len(lines); i++ {
				if strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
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

		// Blockquote.
		if strings.HasPrefix(trimmed, "> ") || trimmed == ">" {
			text := strings.TrimPrefix(trimmed, ">")
			text = strings.TrimPrefix(text, " ")
			nodes = append(nodes, map[string]any{
				"type":     "blockquote",
				"children": parseInline(text),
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
