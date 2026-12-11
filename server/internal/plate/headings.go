package plate

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Heading represents a Markdown ATX heading with its deterministic GitHub-style slug.
type Heading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	Slug  string `json:"slug"`
}

var (
	reATXHeading      = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.+?)\s*$`)
	reTrailingHashes  = regexp.MustCompile(`\s+#+\s*$`)
	reInlineImage     = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	reInlineLink      = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	reInlineCodeSpan  = regexp.MustCompile("`([^`]+)`")
	reEmphasisMarkers = regexp.MustCompile(`(\*\*|__|\*|_|~~)`)
)

// foldText applies NFKD compatibility decomposition, drops combining
// diacritical marks (U+0300..U+036F), and lowercases, mirroring the frontend's
// text.normalize("NFKD").replace(/[\u0300-\u036f]/g, "").toLowerCase()
// (including JavaScript's context-sensitive final sigma).
func foldText(text string) string {
	runes := []rune(norm.NFKD.String(text))
	kept := runes[:0]
	for _, r := range runes {
		if r < 0x0300 || r > 0x036f {
			kept = append(kept, r)
		}
	}
	var b strings.Builder
	b.Grow(len(text))
	for i, r := range kept {
		if r == 'Σ' && isFinalSigma(kept, i) {
			b.WriteRune('ς')
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// isFinalSigma reports whether the capital sigma at runes[i] ends a word
// (preceded by a cased letter, not followed by one): the Unicode Final_Sigma
// context JavaScript's toLowerCase honours. Combining marks are already gone.
func isFinalSigma(runes []rune, i int) bool {
	return i > 0 && isCased(runes[i-1]) && (i+1 == len(runes) || !isCased(runes[i+1]))
}

func isCased(r rune) bool {
	return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r)
}

// SlugifyHeading computes a GitHub-style deterministic heading slug matching
// the frontend's slugifyHeading in app/src/features/editor/document-headings.ts.
func SlugifyHeading(text string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range foldText(text) {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
			lastDash = false
		case unicode.IsSpace(r) || r == '-':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}

	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "section"
	}
	return slug
}

func stripMarkdownInline(raw string) string {
	s := reTrailingHashes.ReplaceAllString(raw, "")
	s = reInlineImage.ReplaceAllString(s, "$1")
	s = reInlineLink.ReplaceAllString(s, "$1")
	s = reInlineCodeSpan.ReplaceAllString(s, "$1")
	s = reEmphasisMarkers.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

type headingEntry struct {
	heading Heading
	lineIdx int
}

func parseFenceStart(line string) (byte, int, bool) {
	// CommonMark allows 0-3 leading spaces before a fence.
	spaces := 0
	for spaces < len(line) && spaces < 4 && line[spaces] == ' ' {
		spaces++
	}
	if spaces > 3 {
		return 0, 0, false
	}
	rest := line[spaces:]
	ch, n, _, ok := parseFenceOpen(rest)
	return ch, n, ok
}

func parseFenceEnd(line string, fenceChar byte, minLen int) bool {
	spaces := 0
	for spaces < len(line) && spaces < 4 && line[spaces] == ' ' {
		spaces++
	}
	if spaces > 3 {
		return false
	}
	return isFenceClose(strings.TrimRight(line[spaces:], " \t"), fenceChar, minLen)
}

func normalizeLineEndings(markdown string) []string {
	s := strings.ReplaceAll(markdown, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Split(s, "\n")
}

func parseHeadingEntries(lines []string) []headingEntry {
	raw := make([]headingEntry, 0)
	var inFenceChar byte
	inFenceLen := 0

	startIdx := 0
	if _, closeIdx, ok := parseYAMLFrontmatter(lines); ok {
		startIdx = closeIdx + 1
	}

	for idx := startIdx; idx < len(lines); idx++ {
		line := lines[idx]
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

		m := reATXHeading.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		text := stripMarkdownInline(m[2])
		if text == "" {
			continue
		}
		raw = append(raw, headingEntry{
			heading: Heading{
				Level: len(m[1]),
				Text:  text,
			},
			lineIdx: idx,
		})
	}

	// Mirrors deduplicateHeadingSlugs in app/src/features/editor/document-headings.ts.
	used := make(map[string]bool, len(raw))
	baseCounts := make(map[string]int, len(raw))
	for i := range raw {
		base := SlugifyHeading(raw[i].heading.Text)
		candidate := base
		count := baseCounts[base]
		if count > 0 || used[candidate] {
			count = max(count+1, 2)
			candidate = base + "-" + strconv.Itoa(count)
			for used[candidate] {
				count++
				candidate = base + "-" + strconv.Itoa(count)
			}
			baseCounts[base] = count
		} else {
			baseCounts[base] = 1
		}
		used[candidate] = true
		raw[i].heading.Slug = candidate
	}
	return raw
}

// ExtractHeadings extracts all ATX headings from Markdown, ignoring lines
// inside fenced code blocks (``` or ~~~), and assigns deterministic deduplicated
// slugs matching the frontend. Always returns a non-nil slice.
func ExtractHeadings(markdown string) []Heading {
	if strings.TrimSpace(markdown) == "" {
		return []Heading{}
	}
	entries := parseHeadingEntries(normalizeLineEndings(markdown))
	out := make([]Heading, len(entries))
	for i, e := range entries {
		out[i] = e.heading
	}
	return out
}

// ExtractSection returns the Markdown slice starting at the heading matching
// slug and ending immediately before the next heading of equal or higher level
// (ignoring headings inside fenced code blocks).
func ExtractSection(markdown, slug string) (string, bool) {
	target := strings.TrimPrefix(strings.TrimSpace(slug), "#")
	if target == "" || strings.TrimSpace(markdown) == "" {
		return "", false
	}

	lines := normalizeLineEndings(markdown)
	entries := parseHeadingEntries(lines)

	matchIdx := -1
	for i, e := range entries {
		if e.heading.Slug == target {
			matchIdx = i
			break
		}
	}
	if matchIdx == -1 {
		lower := strings.ToLower(target)
		for i, e := range entries {
			if e.heading.Slug == lower {
				matchIdx = i
				break
			}
		}
	}
	if matchIdx == -1 {
		return "", false
	}

	startLine := entries[matchIdx].lineIdx
	targetLevel := entries[matchIdx].heading.Level
	endLine := len(lines)
	for i := matchIdx + 1; i < len(entries); i++ {
		if entries[i].heading.Level <= targetLevel {
			endLine = entries[i].lineIdx
			break
		}
	}

	section := strings.TrimRight(strings.Join(lines[startLine:endLine], "\n"), " \t\n")
	return section, true
}

// MatchHeadings returns up to maxMatches headings in markdown whose heading
// text or direct section body contains any of the given search terms, compared
// case- and diacritic-insensitively (like the FTS5 remove_diacritics index).
// Headings matching directly in their title are returned before body matches.
// Always returns a non-nil slice.
func MatchHeadings(markdown string, terms []string, maxMatches int) []Heading {
	if strings.TrimSpace(markdown) == "" || maxMatches <= 0 {
		return []Heading{}
	}

	foldedTerms := make([]string, 0, len(terms))
	for _, t := range terms {
		if ft := foldText(strings.TrimSpace(t)); ft != "" {
			foldedTerms = append(foldedTerms, ft)
		}
	}
	if len(foldedTerms) == 0 {
		return []Heading{}
	}
	containsAny := func(s string) bool {
		folded := foldText(s)
		for _, term := range foldedTerms {
			if strings.Contains(folded, term) {
				return true
			}
		}
		return false
	}

	lines := normalizeLineEndings(markdown)
	entries := parseHeadingEntries(lines)
	var titleMatches, bodyMatches []Heading
	for i, e := range entries {
		if containsAny(e.heading.Text) {
			titleMatches = append(titleMatches, e.heading)
			continue
		}
		endLine := len(lines)
		if i+1 < len(entries) {
			endLine = entries[i+1].lineIdx
		}
		if e.lineIdx+1 < endLine && containsAny(strings.Join(lines[e.lineIdx+1:endLine], "\n")) {
			bodyMatches = append(bodyMatches, e.heading)
		}
	}

	out := append(titleMatches, bodyMatches...)
	if len(out) > maxMatches {
		out = out[:maxMatches]
	}
	if out == nil {
		return []Heading{}
	}
	return out
}
