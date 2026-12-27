package plate

import (
	"regexp"
	"strconv"
	"strings"
)

// DocumentReferences holds deduplicated internal document references parsed
// from a document's Markdown and/or Plate JSON body.
type DocumentReferences struct {
	DocIDs []int
	Titles []string
}

var (
	// Matches /document/{id}; boundary checks in extractInternalDocIDs exclude
	// external host URLs (e.g. https://example.com/document/42) and trailing
	// path suffixes without consuming adjacent whitespace between back-to-back
	// links.
	reInternalDocPath = regexp.MustCompile(`/document/([0-9]+)`)
	// Matches exact Plate link URLs like "/document/42" or "/document/42#section".
	rePlateDocURL = regexp.MustCompile(`^/document/([0-9]+)(?:[?#].*)?$`)
	// Matches Obsidian-style wiki-links [[Document Title]] or [[Title|Alias]] or [[Title#Heading]].
	reWikiLink = regexp.MustCompile(`\[\[([^\[\]\r\n]+)\]\]`)
)

func isDocPathLeadingBoundary(b byte) bool {
	switch b {
	case ' ', '\t', '(', '[', '<', '"', '\'':
		return true
	default:
		return false
	}
}

func isDocPathTrailingBoundary(b byte) bool {
	switch b {
	case ' ', '\t', ')', ']', '>', '"', '\'', '#', '?', '.', ',', ';', ':', '!':
		return true
	default:
		return false
	}
}

// stripInlineCodeSpans removes CommonMark inline backtick code spans from a
// single line so links/wiki-links inside `code` are ignored.
func stripInlineCodeSpans(line string) string {
	if !strings.ContainsRune(line, '`') {
		return line
	}
	var b strings.Builder
	b.Grow(len(line))
	i := 0
	for i < len(line) {
		if line[i] != '`' {
			b.WriteByte(line[i])
			i++
			continue
		}
		tickStart := i
		for i < len(line) && line[i] == '`' {
			i++
		}
		tickLen := i - tickStart
		delimiter := line[tickStart:i]

		// Find matching closing delimiter of the exact same length.
		closed := false
		search := i
		for search < len(line) {
			idx := strings.Index(line[search:], delimiter)
			if idx < 0 {
				break
			}
			pos := search + idx
			// Ensure the closing backtick run has exact length tickLen.
			beforeOK := pos == i || line[pos-1] != '`'
			afterPos := pos + tickLen
			afterOK := afterPos == len(line) || line[afterPos] != '`'
			if beforeOK && afterOK {
				i = afterPos
				closed = true
				b.WriteByte(' ')
				break
			}
			search = pos + 1
		}
		if !closed {
			// Unmatched backtick run: emit literally.
			b.WriteString(delimiter)
		}
	}
	return b.String()
}

// ExtractDocumentReferences extracts internal `/document/{id}` links and
// `[[Document Title]]` wiki-links from Markdown and Plate JSON, ignoring fenced
// code blocks and inline code spans.
func ExtractDocumentReferences(markdown, bodyJSON string) DocumentReferences {
	seenIDs := make(map[int]struct{})
	seenTitles := make(map[string]struct{})
	refs := DocumentReferences{
		DocIDs: []int{},
		Titles: []string{},
	}

	addID := func(raw string) {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			return
		}
		if _, ok := seenIDs[id]; ok {
			return
		}
		seenIDs[id] = struct{}{}
		refs.DocIDs = append(refs.DocIDs, id)
	}

	addTitle := func(raw string) {
		// Support [[Title|Alias]] and [[Title#Heading]].
		if idx := strings.IndexByte(raw, '|'); idx >= 0 {
			raw = raw[:idx]
		}
		if idx := strings.IndexByte(raw, '#'); idx >= 0 {
			raw = raw[:idx]
		}
		title := strings.TrimSpace(raw)
		if title == "" {
			return
		}
		key := strings.ToLower(title)
		if _, ok := seenTitles[key]; ok {
			return
		}
		seenTitles[key] = struct{}{}
		refs.Titles = append(refs.Titles, title)
	}

	// 1. Scan Markdown outside fenced code blocks and inline code spans.
	if strings.TrimSpace(markdown) != "" {
		lines := normalizeLineEndings(markdown)
		var inFenceChar byte
		inFenceLen := 0
		for _, line := range lines {
			if inFenceChar == 0 {
				if ch, n, ok := parseFenceStart(line); ok {
					inFenceChar = ch
					inFenceLen = n
					continue
				}
			} else {
				if parseFenceEnd(line, inFenceChar, inFenceLen) {
					inFenceChar = 0
					inFenceLen = 0
				}
				continue
			}

			cleaned := stripInlineCodeSpans(line)
			for _, idx := range reInternalDocPath.FindAllStringSubmatchIndex(cleaned, -1) {
				start, end, idStart, idEnd := idx[0], idx[1], idx[2], idx[3]
				if start > 0 && !isDocPathLeadingBoundary(cleaned[start-1]) {
					continue
				}
				if end < len(cleaned) && !isDocPathTrailingBoundary(cleaned[end]) {
					continue
				}
				addID(cleaned[idStart:idEnd])
			}
			for _, m := range reWikiLink.FindAllStringSubmatch(cleaned, -1) {
				if len(m) > 1 {
					addTitle(m[1])
				}
			}
		}
	}

	// 2. Also inspect Plate JSON link nodes so links saved via the rich editor
	// are always captured even if body/markdown differ slightly.
	ParseBody(bodyJSON).visitURLs(func(_, u string) {
		if m := rePlateDocURL.FindStringSubmatch(strings.TrimSpace(u)); len(m) > 1 {
			addID(m[1])
		}
	})

	return refs
}

// TaskAttachmentIDs returns distinct local images in description order. Only
// the exact paths produced by task uploads count, never links or text.
func (b Body) TaskAttachmentIDs() []int {
	var ids []int
	seen := make(map[int]bool)
	b.visitURLs(func(nodeType, u string) {
		if nodeType != "img" {
			return
		}
		raw, ok := strings.CutPrefix(u, "/api/attachment/")
		if !ok {
			return
		}
		id, err := strconv.Atoi(raw)
		if err == nil && id > 0 && strconv.Itoa(id) == raw && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	})
	return ids
}

// Follow only the editor's node tree, skipping code and arbitrary metadata.
func (b Body) visitURLs(visit func(nodeType, url string)) {
	var walk func([]map[string]any)
	walk = func(nodes []map[string]any) {
		for _, node := range nodes {
			kind, _ := node["type"].(string)
			if kind == "code_block" || kind == "code_line" || node["code"] == true {
				continue
			}
			if u, ok := node["url"].(string); ok {
				visit(kind, u)
			}
			walk(childMaps(node))
		}
	}
	walk(b.nodes)
}
