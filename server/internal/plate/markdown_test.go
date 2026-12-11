package plate

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMarkdownRoundTrip(t *testing.T) {
	input := strings.Join([]string{
		"# Heading One",
		"## Heading Two",
		"A paragraph with **bold**, *italic*, ~~strike~~, `code`, and [Aycorn](https://aycorn.daybreak.build).",
		"> A quoted line",
		"- Bullet item",
		"1. Numbered item",
		"- [ ] Unchecked todo",
		"- [x] Checked todo",
		"---",
		"```go",
		"fmt.Println(\"hi\")",
		"```",
	}, "\n")

	plateJSON := FromMarkdown(input)

	var nodes []map[string]any
	if err := json.Unmarshal([]byte(plateJSON), &nodes); err != nil {
		t.Fatalf("FromMarkdown produced invalid JSON array: %v\n%s", err, plateJSON)
	}
	if len(nodes) == 0 {
		t.Fatal("expected non-empty Plate nodes")
	}

	got, lossy := ToMarkdownWithMeta(plateJSON)
	if lossy {
		t.Fatalf("expected standard Markdown roundtrip not to be lossy")
	}
	for _, want := range []string{
		"# Heading One",
		"## Heading Two",
		"**bold**",
		"*italic*",
		"~~strike~~",
		"`code`",
		"[Aycorn](https://aycorn.daybreak.build)",
		"> A quoted line",
		"- Bullet item",
		"1. Numbered item",
		"- [ ] Unchecked todo",
		"- [x] Checked todo",
		"---",
		"```go\nfmt.Println(\"hi\")\n```",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ToMarkdown missing %q in:\n%s", want, got)
		}
	}
}

func TestToMarkdownWithMetaDetectsLossyNodesAndAppendPreservesThem(t *testing.T) {
	richBody := `[{"type":"p","children":[{"text":"Colored","color":"#ff0000"}]},{"type":"table","children":[{"type":"tr","children":[{"type":"td","children":[{"type":"p","children":[{"text":"Cell"}]}]}]}]}]`

	md, lossy := ToMarkdownWithMeta(richBody)
	if !lossy {
		t.Fatal("expected lossy=true for colored text and table nodes")
	}
	if !strings.Contains(md, "Colored") || !strings.Contains(md, "Cell") {
		t.Fatalf("expected text extraction from rich nodes, got: %q", md)
	}

	appended := AppendMarkdown(richBody, "- Follow-up note")
	if !strings.Contains(appended, `"type":"table"`) || !strings.Contains(appended, `"color":"#ff0000"`) {
		t.Fatalf("AppendMarkdown dropped existing rich nodes: %s", appended)
	}
	if !strings.Contains(appended, "Follow-up note") {
		t.Fatalf("AppendMarkdown missing appended node: %s", appended)
	}

	imgBody := `[{"type":"p","children":[{"text":"Screenshot:"}]},{"type":"img","url":"/api/attachment/1","children":[{"text":""}]}]`
	_, imgLossy := ToMarkdownWithMeta(imgBody)
	if !imgLossy {
		t.Fatal("expected lossy=true for img node")
	}
	imgAppended := AppendMarkdown(imgBody, "Extra context")
	if !strings.Contains(imgAppended, `"type":"img"`) || !strings.Contains(imgAppended, `"/api/attachment/1"`) {
		t.Fatalf("AppendMarkdown dropped img node: %s", imgAppended)
	}
}

func TestLiteralMarkdownCharactersRoundTrip(t *testing.T) {
	raw := `[{"type":"p","children":[{"text":"Use a * b and [brackets] safely"}]}]`
	md, lossy := ToMarkdownWithMeta(raw)
	if lossy {
		t.Fatal("expected plain text not to be lossy")
	}
	roundtripped := FromMarkdown(md)
	if strings.Contains(roundtripped, `"italic":true`) {
		t.Fatalf("literal asterisks turned into italic: %s", roundtripped)
	}
	if !strings.Contains(roundtripped, "Use a * b and [brackets] safely") {
		t.Fatalf("literal punctuation corrupted on roundtrip: %s", roundtripped)
	}
}

func TestFromMarkdownStripsUnsafeLinkSchemes(t *testing.T) {
	plateJSON := FromMarkdown("Click [bad](javascript:alert(1)) and [data](data:text/html,hi) and [ok](https://example.com).")
	if strings.Contains(plateJSON, "javascript:") || strings.Contains(plateJSON, "data:") {
		t.Fatalf("unsafe link scheme leaked into Plate JSON: %s", plateJSON)
	}
	if !strings.Contains(plateJSON, "https://example.com") {
		t.Fatalf("expected safe https link to be preserved: %s", plateJSON)
	}
}

func TestEmptyAndInvalidBody(t *testing.T) {
	if got := FromMarkdown("   \n\t "); got != "[]" {
		t.Fatalf("expected [], got %q", got)
	}
	if got := ToMarkdown("[]"); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
	if got := ToMarkdown(""); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
}

func TestGFMTableImageAndMermaidRoundTrip(t *testing.T) {
	// Representative complex proposal fixture: GFM tables with alignment,
	// Mermaid flowchart with subgraphs/<br/>/cylinders, SQL & C# code blocks,
	// blockquotes, nested lists, and safe vs unsafe images.
	input := strings.Join([]string{
		"# Platform Architecture Proposal",
		"",
		"| Tier | Topology | Notes |",
		"| :--- | :---: | ---: |",
		"| **Base** | `crm-base-01` | Shared pool with RLS |",
		"| **Enterprise** | `crm-ent-slug` | Dedicated silo |",
		"",
		"```mermaid",
		"flowchart TB",
		`    subgraph Edge["Edge Layer"]`,
		`        GW["API Gateway<br/>Per-Tenant Limits"]`,
		`        DB[("control_plane_db<br/>Pooled + RLS")]`,
		"    end",
		`    GW -->|"JWT"| DB`,
		"```",
		"",
		"```sql",
		"SELECT id, title FROM document WHERE isOutdated = 0;",
		"```",
		"",
		"```csharp",
		"var id = Guid.CreateVersion7();",
		"```",
		"",
		"![Architecture diagram](/api/document/attachment/7)",
		"![External image](https://example.com/diagram.png)",
		"![Unsafe image](javascript:alert(1))",
		"",
		"> **Decision:** Keep schema identical across all tiers.",
		"",
		"1. Service isolation axis",
		"   - Scheduler owns `scheduler_db`",
		"   - CRM Core owns customer shards",
	}, "\n")

	plateJSON := FromMarkdown(input)
	var nodes []map[string]any
	if err := json.Unmarshal([]byte(plateJSON), &nodes); err != nil {
		t.Fatalf("FromMarkdown produced invalid JSON: %v", err)
	}

	// Verify table, mermaid/sql/csharp code blocks, and safe images exist while unsafe image URL is stripped.
	if strings.Contains(plateJSON, "javascript:alert") {
		t.Fatalf("unsafe image URL leaked into Plate JSON: %s", plateJSON)
	}

	var hasTable, hasMermaid, hasSQL, hasCSharp, hasLocalImg, hasHTTPSImg bool
	for _, n := range nodes {
		switch n["type"] {
		case "table":
			rows := childMaps(n)
			if len(rows) == 3 {
				hasTable = true
			}
		case "code_block":
			switch n["lang"] {
			case "mermaid":
				hasMermaid = true
			case "sql":
				hasSQL = true
			case "csharp":
				hasCSharp = true
			}
		case "img":
			switch n["url"] {
			case "/api/document/attachment/7":
				hasLocalImg = true
			case "https://example.com/diagram.png":
				hasHTTPSImg = true
			}
		}
	}
	if !hasTable || !hasMermaid || !hasSQL || !hasCSharp || !hasLocalImg || !hasHTTPSImg {
		t.Fatalf("missing parsed nodes: table=%v mermaid=%v sql=%v csharp=%v localImg=%v httpsImg=%v\nJSON=%s",
			hasTable, hasMermaid, hasSQL, hasCSharp, hasLocalImg, hasHTTPSImg, plateJSON)
	}

	roundTripped, lossy := ToMarkdownWithMeta(plateJSON)
	if !lossy {
		t.Fatal("expected lossy=true because document contains img nodes")
	}
	for _, want := range []string{
		"| Tier | Topology | Notes |",
		"| **Base** | `crm-base-01` | Shared pool with RLS |",
		"```mermaid\nflowchart TB",
		`DB[("control_plane_db<br/>Pooled + RLS")]`,
		"```sql\nSELECT id, title FROM document WHERE isOutdated = 0;\n```",
		"```csharp\nvar id = Guid.CreateVersion7();\n```",
		"![Architecture diagram](/api/document/attachment/7)",
		"![External image](https://example.com/diagram.png)",
	} {
		if !strings.Contains(roundTripped, want) {
			t.Errorf("roundTripped markdown missing %q in:\n%s", want, roundTripped)
		}
	}
}

func TestFromMarkdownMergesConsecutiveBlockquoteLines(t *testing.T) {
	input := "> First quoted line\n> Second **bold** line\n\n> Separate quote"
	plateJSON := FromMarkdown(input)

	var nodes []map[string]any
	if err := json.Unmarshal([]byte(plateJSON), &nodes); err != nil {
		t.Fatalf("invalid Plate JSON: %v\n%s", err, plateJSON)
	}
	if len(nodes) != 2 || nodes[0]["type"] != "blockquote" || nodes[1]["type"] != "blockquote" {
		t.Fatalf("expected two blockquotes, got: %s", plateJSON)
	}

	got := ToMarkdown(plateJSON)
	if !strings.Contains(got, "> First quoted line\n> Second **bold** line") {
		t.Fatalf("multi-line blockquote did not round-trip:\n%s", got)
	}
	if !strings.Contains(got, "> Separate quote") {
		t.Fatalf("separate blockquote missing:\n%s", got)
	}
}

func TestFromMarkdownYAMLFrontmatter(t *testing.T) {
	input := `---
name: poteto-mode
description: concise, detailed responses
icon: crown
---

# Poteto mode

Body paragraph.`

	plateJSON := FromMarkdown(input)
	var nodes []map[string]any
	if err := json.Unmarshal([]byte(plateJSON), &nodes); err != nil {
		t.Fatalf("invalid Plate JSON: %v", err)
	}
	if len(nodes) < 3 {
		t.Fatalf("expected >= 3 nodes, got %d: %s", len(nodes), plateJSON)
	}
	if nodes[0]["type"] != "code_block" || nodes[0]["lang"] != "yaml" {
		t.Fatalf("expected leading yaml code_block, got type=%v lang=%v", nodes[0]["type"], nodes[0]["lang"])
	}
	if nodes[1]["type"] != "h1" {
		t.Fatalf("expected h1 after frontmatter, got %v", nodes[1]["type"])
	}

	// A document starting with an ordinary horizontal rule must remain an hr.
	hrOnly := "---\n\nJust a rule\n\n---"
	var hrNodes []map[string]any
	if err := json.Unmarshal([]byte(FromMarkdown(hrOnly)), &hrNodes); err != nil {
		t.Fatalf("invalid hr JSON: %v", err)
	}
	if len(hrNodes) == 0 || hrNodes[0]["type"] != "hr" {
		t.Fatalf("expected leading hr when no YAML keys exist, got %v", hrNodes)
	}
}

func TestFromMarkdownStressComplexGFMAndMermaid(t *testing.T) {
	input := `# Stress Test

| Col | Notes |
| :--- | :--- |
| **API** | Supports ` + "`GET`" + ` \| ` + "`POST`" + ` |

` + "```mermaid" + `
sequenceDiagram
    participant U as User
    participant API as Server
    U->>API: POST /api/project/1/documents/import
` + "```" + `

` + "```mermaid" + `
erDiagram
    PROJECT ||--o{ DOCUMENT : owns
` + "```" + `

- [x] Done item
  - [ ] Nested todo
- Unsafe: ![bad](javascript:alert(1)) [bad](javascript:alert(1))`

	plateJSON := FromMarkdown(input)
	if strings.Contains(strings.ToLower(plateJSON), "javascript:") {
		t.Fatalf("unsafe javascript: URL leaked into Plate JSON: %s", plateJSON)
	}
	var nodes []map[string]any
	if err := json.Unmarshal([]byte(plateJSON), &nodes); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	mermaidBlocks := 0
	tables := 0
	for _, n := range nodes {
		if n["type"] == "table" {
			tables++
		}
		if n["type"] == "code_block" && n["lang"] == "mermaid" {
			ch, _ := n["children"].([]any)
			if len(ch) < 2 {
				t.Fatalf("expected multi-line mermaid block, got %d lines", len(ch))
			}
			mermaidBlocks++
		}
	}
	if tables != 1 || mermaidBlocks != 2 {
		t.Fatalf("expected 1 table and 2 mermaid blocks, got tables=%d mermaid=%d", tables, mermaidBlocks)
	}
}

func TestIsSafeLinkURLRejectsOpenRedirects(t *testing.T) {
	cases := map[string]bool{
		"/document/42#intro":    true,
		"#overview":             true,
		"#":                     false,
		"https://example.com/x": true,
		"//evil.example/x":      false,
		`/\evil.example/x`:      false,
		`/a\b`:                  false,
		"/%5cevil.example/x":    false,
		"/%5Cevil.example/x":    false,
		"/%2fevil.example/x":    false,
		"/%2Fevil.example/x":    false,
		"/docs/a%2Fb":           true,
		"javascript:alert(1)":   false,
	}
	for raw, want := range cases {
		if got := isSafeLinkURL(raw); got != want {
			t.Errorf("isSafeLinkURL(%q) = %v, want %v", raw, got, want)
		}
	}
	if body := FromMarkdown(`[a](/\evil.example/x)`); strings.Contains(body, `"url"`) {
		t.Fatalf("backslash link survived as a link node: %s", body)
	}
}

func TestAppendLinkListItem(t *testing.T) {
	// Empty body: rebuilt from Markdown so existing content is kept; the link
	// joins the trailing list tightly and keeps a title with Markdown syntax.
	body, md := AppendLinkListItem("[]", "# Doc\n\nIntro.\n\n- one\n", `A [b] \ c`, "/document/7")
	if md != "# Doc\n\nIntro.\n\n- one\n- [A \\[b\\] \\\\ c](/document/7)" {
		t.Fatalf("markdown = %q", md)
	}
	if !strings.Contains(body, `"Intro."`) || !strings.Contains(body, `"one"`) {
		t.Fatalf("existing content dropped from body: %s", body)
	}
	if !strings.Contains(body, `{"children":[{"text":"A [b] \\ c"}],"type":"a","url":"/document/7"}`) {
		t.Fatalf("link node missing or mangled: %s", body)
	}
	// The Markdown round-trips to a real link with the exact title.
	if got := FromMarkdown(md); !strings.Contains(got, `"text":"A [b] \\ c"}],"type":"a"`) {
		t.Fatalf("markdown line does not parse back to the link: %s", got)
	}

	// Non-list content gets a blank line before the new list.
	_, md = AppendLinkListItem(`[{"type":"p","children":[{"text":"x"}]}]`, "x", "T", "/document/1")
	if md != "x\n\n- [T](/document/1)" {
		t.Fatalf("markdown after paragraph = %q", md)
	}
}
