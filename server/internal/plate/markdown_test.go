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
