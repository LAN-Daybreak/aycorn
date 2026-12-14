package plate

import (
	"reflect"
	"strings"
	"testing"
)

func TestSlugifyHeadingParity(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Overview", "overview"},
		{"API Contracts & Schemas", "api-contracts-schemas"},
		{"Café & Naïve Über", "cafe-naive-uber"},
		{"Cafe\u0301", "cafe"},
		{"foo_bar_baz", "foobarbaz"},
		{"  Leading & Trailing --- ", "leading-trailing"},
		{"Phase 2.2: MCP + FTS5", "phase-22-mcp-fts5"},
		{"!!!???", "section"},
		{"", "section"},
		{"日本語 セクション", "日本語-セクション"},
		// Expected values computed with the frontend's
		// normalize("NFKD") + strip U+0300..U+036F + toLowerCase pipeline.
		{"Tiếng Việt", "tieng-viet"},
		{"Ελληνικά άλφα", "ελληνικα-αλφα"},
		{"x² + y²", "x2-y2"},
		{"ﬁnancial", "financial"},
		{"Ｆｕｌｌｗｉｄｔｈ", "fullwidth"},
		{"Ⅻ chapter", "xii-chapter"},
		{"İstanbul", "istanbul"},
		{"Straße", "straße"},
		{"ΟΔΟΣ ΚΑΙ", "οδος-και"},                                    // final sigma
		{"日Σ", "日σ"},                                                // no cased letter before: not final
		{"한국어", "\u1112\u1161\u11ab\u1100\u116e\u11a8\u110b\u1165"}, // NFKD jamo
	}
	for _, tc := range cases {
		if got := SlugifyHeading(tc.in); got != tc.want {
			t.Errorf("SlugifyHeading(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtractHeadingsIgnoresFencesAndDeduplicates(t *testing.T) {
	md := strings.Join([]string{
		"# **API** Guide ###",
		"",
		"```bash",
		"# This is a bash comment, NOT a heading",
		"## Neither is this",
		"```",
		"",
		"~~~python",
		"# Python comment",
		"~~~",
		"",
		"````markdown",
		"```",
		"# Still inside 4-backtick fence",
		"````",
		"",
		"## [Setup](https://example.com) with `code`",
		"## API",
		"## API 2",
		"## API",
		"### Deep *Section*",
		"###### Level Six",
	}, "\n")

	got := ExtractHeadings(md)
	want := []Heading{
		{Level: 1, Text: "API Guide", Slug: "api-guide"},
		{Level: 2, Text: "Setup with code", Slug: "setup-with-code"},
		{Level: 2, Text: "API", Slug: "api"},
		{Level: 2, Text: "API 2", Slug: "api-2"},
		{Level: 2, Text: "API", Slug: "api-3"},
		{Level: 3, Text: "Deep Section", Slug: "deep-section"},
		{Level: 6, Text: "Level Six", Slug: "level-six"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractHeadings mismatch:\n got: %+v\nwant: %+v", got, want)
	}

	if empty := ExtractHeadings("no headings here"); empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", empty)
	}
}

func TestExtractSectionBoundariesAndFences(t *testing.T) {
	md := strings.Join([]string{
		"# Top",
		"Intro text.",
		"",
		"## Auth Flow",
		"Overview of auth.",
		"",
		"```sh",
		"## Not a section boundary",
		"curl https://example.com",
		"```",
		"",
		"### PKCE Details",
		"S256 challenge required.",
		"",
		"## Storage",
		"SQLite WAL + FTS5.",
	}, "\n")

	sec, ok := ExtractSection(md, "auth-flow")
	if !ok {
		t.Fatal("expected to find auth-flow section")
	}
	if !strings.HasPrefix(sec, "## Auth Flow\n") {
		t.Fatalf("section should start at matched heading, got:\n%s", sec)
	}
	if !strings.Contains(sec, "## Not a section boundary") || !strings.Contains(sec, "### PKCE Details") {
		t.Fatalf("section should include fenced block and child H3, got:\n%s", sec)
	}
	if strings.Contains(sec, "## Storage") {
		t.Fatalf("section should stop before sibling H2, got:\n%s", sec)
	}

	// Leading '#' and uppercase slug lookup work.
	sub, ok := ExtractSection(md, "#PKCE-Details")
	if !ok || sub != "### PKCE Details\nS256 challenge required." {
		t.Fatalf("ExtractSection(#PKCE-Details) = (%q, %v)", sub, ok)
	}

	if _, ok := ExtractSection(md, "nonexistent"); ok {
		t.Fatal("expected false for missing section")
	}
}

func TestMatchHeadingsPrioritizesTitlesOverBody(t *testing.T) {
	md := strings.Join([]string{
		"# Overview",
		"We use oauth tokens everywhere.",
		"",
		"## Database",
		"SQLite details.",
		"",
		"## OAuth 2.1",
		"PKCE details.",
	}, "\n")

	matched := MatchHeadings(md, []string{"oauth"}, 5)
	if len(matched) != 2 {
		t.Fatalf("expected 2 matched headings, got %+v", matched)
	}
	if matched[0].Slug != "oauth-21" {
		t.Fatalf("expected direct heading title match first, got %+v", matched)
	}
	if matched[1].Slug != "overview" {
		t.Fatalf("expected body match second, got %+v", matched)
	}
}

func TestMatchHeadingsFoldsDiacritics(t *testing.T) {
	md := "# Menu\nThe café opens at nine.\n\n## Résumé tips\nKeep it short."
	matched := MatchHeadings(md, []string{"cafe", "resume"}, 5)
	if len(matched) != 2 || matched[0].Slug != "resume-tips" || matched[1].Slug != "menu" {
		t.Fatalf("diacritic-insensitive match got %+v, want [resume-tips menu]", matched)
	}
}

// CommonMark fence rules, mirrored by extractMarkdownHeadings in
// app/src/features/editor/document-headings.ts: a closing fence carries no info
// string, and a backtick fence's info string cannot contain a backtick.
func TestExtractHeadingsCommonMarkFenceRules(t *testing.T) {
	md := strings.Join([]string{
		"```",
		"```bash",
		"# Inside fence",
		"```",
		"# Visible",
		"``` `x`",
		"# Also Visible",
	}, "\n")
	got := ExtractHeadings(md)
	want := []Heading{
		{Level: 1, Text: "Visible", Slug: "visible"},
		{Level: 1, Text: "Also Visible", Slug: "also-visible"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fence rules mismatch:\n got: %+v\nwant: %+v", got, want)
	}
}

func TestExtractHeadingsSkipsYAMLFrontmatter(t *testing.T) {
	md := strings.Join([]string{
		"---",
		"name: poteto-mode",
		"# YAML comment that is not a Markdown heading",
		"description: concise responses",
		"---",
		"",
		"# Poteto mode",
		"",
		"## Non-negotiables",
	}, "\n")
	got := ExtractHeadings(md)
	want := []Heading{
		{Level: 1, Text: "Poteto mode", Slug: "poteto-mode"},
		{Level: 2, Text: "Non-negotiables", Slug: "non-negotiables"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("frontmatter headings mismatch:\n got: %+v\nwant: %+v", got, want)
	}
}
