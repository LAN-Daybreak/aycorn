package plate

import (
	"encoding/json"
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
	trimmedBody := strings.TrimSpace(bodyJSON)
	if trimmedBody != "" && trimmedBody != "[]" {
		var nodes []any
		if err := json.Unmarshal([]byte(trimmedBody), &nodes); err == nil {
			var walk func(v any)
			walk = func(v any) {
				switch node := v.(type) {
				case []any:
					for _, child := range node {
						walk(child)
					}
				case map[string]any:
					if t, _ := node["type"].(string); t == "code_block" || t == "code_line" {
						return
					}
					if isCode, _ := node["code"].(bool); isCode {
						return
					}
					if u, ok := node["url"].(string); ok {
						if m := rePlateDocURL.FindStringSubmatch(strings.TrimSpace(u)); len(m) > 1 {
							addID(m[1])
						}
					}
					if children, ok := node["children"]; ok {
						walk(children)
					}
				}
			}
			walk(nodes)
		}
	}

	return refs
}
