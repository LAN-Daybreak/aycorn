package plate

import (
	"reflect"
	"strings"
	"testing"
)

func TestExtractDocumentReferences(t *testing.T) {
	md := strings.Join([]string{
		"# Overview",
		"See [Arch](/document/12) and [Details](/document/15#api-section).",
		"Back-to-back paths: /document/1 /document/2 and (/document/3).",
		"Wiki links: [[Design Spec]], [[design spec|DS]], [[Runbook#Failover]].",
		"Ignore inline code `/document/99` and ``[[Ignored Inline]]``.",
		"Ignore external https://example.com/document/77 and /api/document/88 and /document/66/download.",
		"```markdown",
		"See [CodeBlock](/document/101) and [[Code Block Wiki]]",
		"```",
		"~~~",
		"/document/102 and [[Tilde Fence]]",
		"~~~",
	}, "\n")

	body := `[
		{"type":"p","children":[{"text":"See "},{"type":"a","url":"/document/42#intro","children":[{"text":"Spec"}]}]},
		{"type":"code_block","children":[{"type":"code_line","children":[{"type":"a","url":"/document/999","children":[{"text":"No"}]}]}]}
	]`

	refs := ExtractDocumentReferences(md, body)

	wantIDs := []int{12, 15, 1, 2, 3, 42}
	if !reflect.DeepEqual(refs.DocIDs, wantIDs) {
		t.Fatalf("DocIDs = %v, want %v", refs.DocIDs, wantIDs)
	}

	wantTitles := []string{"Design Spec", "Runbook"}
	if !reflect.DeepEqual(refs.Titles, wantTitles) {
		t.Fatalf("Titles = %v, want %v", refs.Titles, wantTitles)
	}
}

func TestTaskAttachmentIDs(t *testing.T) {
	body := `[
		{"type":"img","url":"/api/attachment/23"},
		{"type":"toggle","children":[{"type":"img","url":"/api/attachment/4"}]},
		{"type":"img","url":"/api/attachment/23"},
		{"type":"p","children":[{"text":"![](/api/attachment/5)"},{"type":"a","url":"/api/attachment/6"}]},
		{"type":"code_block","children":[{"type":"img","url":"/api/attachment/7"}]},
		{"type":"p","metadata":{"type":"img","url":"/api/attachment/8"}},
		{"type":"img","url":"/api/document/attachment/9"},
		{"type":"img","url":"https://example.com/api/attachment/10"},
		{"type":"img","url":"//example.com/api/attachment/11"},
		{"type":"img","url":"/api/attachment/12?x"},
		{"type":"img","url":"/api/attachment/13/extra"},
		{"type":"img","url":"/api/attachment/+14"},
		{"type":"img","url":"/api/attachment/0"},
		{"type":"img","url":"/api/attachment/9999999999999999999999"}
	]`
	if got := ParseBody(body).TaskAttachmentIDs(); !reflect.DeepEqual(got, []int{23, 4}) {
		t.Fatalf("TaskAttachmentIDs = %v, want [23 4]", got)
	}
	if got := ParseBody(body[:len(body)-1]).TaskAttachmentIDs(); len(got) != 0 {
		t.Fatalf("malformed body exposed attachment IDs: %v", got)
	}
}
