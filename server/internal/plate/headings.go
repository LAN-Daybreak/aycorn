package plate

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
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

// latinDecompose maps common precomposed Latin characters with diacritics to
// their ASCII base equivalents so SlugifyHeading matches JavaScript's
// String.prototype.normalize("NFKD").replace(/[\u0300-\u036f]/g, "") without
// pulling in an external Unicode normalization dependency.
var latinDecompose = map[rune]string{
	'À': "a", 'Á': "a", 'Â': "a", 'Ã': "a", 'Ä': "a", 'Å': "a", 'Ā': "a", 'Ă': "a", 'Ą': "a",
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'ā': "a", 'ă': "a", 'ą': "a",
	'Ç': "c", 'Ć': "c", 'Ĉ': "c", 'Ċ': "c", 'Č': "c",
	'ç': "c", 'ć': "c", 'ĉ': "c", 'ċ': "c", 'č': "c",
	'Ď': "d", 'ď': "d",
	'È': "e", 'É': "e", 'Ê': "e", 'Ë': "e", 'Ē': "e", 'Ĕ': "e", 'Ė': "e", 'Ę': "e", 'Ě': "e",
	'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ē': "e", 'ĕ': "e", 'ė': "e", 'ę': "e", 'ě': "e",
	'Ĝ': "g", 'Ğ': "g", 'Ġ': "g", 'Ģ': "g",
	'ĝ': "g", 'ğ': "g", 'ġ': "g", 'ģ': "g",
	'Ĥ': "h", 'ĥ': "h",
	'Ì': "i", 'Í': "i", 'Î': "i", 'Ï': "i", 'Ĩ': "i", 'Ī': "i", 'Ĭ': "i", 'Į': "i", 'İ': "i",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ĩ': "i", 'ī': "i", 'ĭ': "i", 'į': "i",
	'Ĵ': "j", 'ĵ': "j",
	'Ķ': "k", 'ķ': "k",
	'Ĺ': "l", 'Ļ': "l", 'Ľ': "l", 'ĺ': "l", 'ļ': "l", 'ľ': "l",
	'Ñ': "n", 'Ń': "n", 'Ņ': "n", 'Ň': "n",
	'ñ': "n", 'ń': "n", 'ņ': "n", 'ň': "n",
	'Ò': "o", 'Ó': "o", 'Ô': "o", 'Õ': "o", 'Ö': "o", 'Ō': "o", 'Ŏ': "o", 'Ő': "o",
	'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ō': "o", 'ŏ': "o", 'ő': "o",
	'Ŕ': "r", 'Ŗ': "r", 'Ř': "r", 'ŕ': "r", 'ŗ': "r", 'ř': "r",
	'Ś': "s", 'Ŝ': "s", 'Ş': "s", 'Š': "s", 'ś': "s", 'ŝ': "s", 'ş': "s", 'š': "s",
	'Ţ': "t", 'Ť': "t", 'ţ': "t", 'ť': "t",
	'Ù': "u", 'Ú': "u", 'Û': "u", 'Ü': "u", 'Ũ': "u", 'Ū': "u", 'Ŭ': "u", 'Ů': "u", 'Ű': "u", 'Ų': "u",
	'ù': "u", 'ú': "u", 'û': "u", 'ü': "u", 'ũ': "u", 'ū': "u", 'ŭ': "u", 'ů': "u", 'ű': "u", 'ų': "u",
	'Ŵ': "w", 'ŵ': "w",
	'Ý': "y", 'Ÿ': "y", 'Ŷ': "y", 'ý': "y", 'ÿ': "y", 'ŷ': "y",
	'Ź': "z", 'Ż': "z", 'Ž': "z", 'ź': "z", 'ż': "z", 'ž': "z",
}

// SlugifyHeading computes a GitHub-style deterministic heading slug matching
// the frontend's slugifyHeading in app/src/features/editor/document-headings.ts.
func SlugifyHeading(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	lastDash := false

	for _, r := range text {
		// Strip combining diacritical marks (U+0300..U+036F).
		if r >= 0x0300 && r <= 0x036f {
			continue
		}
		if mapped, ok := latinDecompose[r]; ok {
			b.WriteString(mapped)
			lastDash = false
			continue
		}
		lr := unicode.ToLower(r)
		switch {
		case unicode.IsLetter(lr) || unicode.IsNumber(lr):
			b.WriteRune(lr)
			lastDash = false
		case unicode.IsSpace(lr) || lr == '-':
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

	for idx, line := range lines {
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

	used := make(map[string]struct{}, len(raw))
	baseCounts := make(map[string]int, len(raw))
	for i := range raw {
		base := SlugifyHeading(raw[i].heading.Text)
		candidate := base
		count := baseCounts[base]
		if count > 0 {
			count++
			if count < 2 {
				count = 2
			}
			candidate = base + "-" + strconv.Itoa(count)
			for {
				if _, taken := used[candidate]; !taken {
					break
				}
				count++
				candidate = base + "-" + strconv.Itoa(count)
			}
			baseCounts[base] = count
		} else if _, taken := used[candidate]; taken {
			count = 2
			candidate = base + "-" + strconv.Itoa(count)
			for {
				if _, taken := used[candidate]; !taken {
					break
				}
				count++
				candidate = base + "-" + strconv.Itoa(count)
			}
			baseCounts[base] = count
		} else {
			baseCounts[base] = 1
		}
		used[candidate] = struct{}{}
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
// text or direct section body contains any of the given lowercased search
// terms. Headings matching directly in their title are returned before body
// matches. Always returns a non-nil slice.
func MatchHeadings(markdown string, terms []string, maxMatches int) []Heading {
	if strings.TrimSpace(markdown) == "" || len(terms) == 0 || maxMatches <= 0 {
		return []Heading{}
	}

	cleanTerms := make([]string, 0, len(terms))
	for _, t := range terms {
		lt := strings.ToLower(strings.TrimSpace(t))
		if lt != "" {
			cleanTerms = append(cleanTerms, lt)
		}
	}
	if len(cleanTerms) == 0 {
		return []Heading{}
	}

	lines := normalizeLineEndings(markdown)
	entries := parseHeadingEntries(lines)
	if len(entries) == 0 {
		return []Heading{}
	}

	containsAny := func(s string) bool {
		lower := strings.ToLower(s)
		for _, term := range cleanTerms {
			if strings.Contains(lower, term) {
				return true
			}
		}
		return false
	}

	var titleMatches []Heading
	var bodyMatches []Heading
	for i, e := range entries {
		if containsAny(e.heading.Text) {
			titleMatches = append(titleMatches, e.heading)
			continue
		}
		endLine := len(lines)
		if i+1 < len(entries) {
			endLine = entries[i+1].lineIdx
		}
		if e.lineIdx+1 < endLine {
			body := strings.Join(lines[e.lineIdx+1:endLine], "\n")
			if containsAny(body) {
				bodyMatches = append(bodyMatches, e.heading)
			}
		}
	}

	out := make([]Heading, 0, min(len(titleMatches)+len(bodyMatches), maxMatches))
	for _, h := range titleMatches {
		if len(out) >= maxMatches {
			break
		}
		out = append(out, h)
	}
	for _, h := range bodyMatches {
		if len(out) >= maxMatches {
			break
		}
		out = append(out, h)
	}
	return out
}
