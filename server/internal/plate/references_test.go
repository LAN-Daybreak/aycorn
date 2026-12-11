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
