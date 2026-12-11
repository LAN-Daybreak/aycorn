package repos_test

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/testdb"
)

func TestDocumentRepoLinkTaskChecksProjectInsideTx(t *testing.T) {
	db := testdb.Open(t, 0)
	testdb.MustExec(t, db, `
		INSERT INTO workflow (id, name) VALUES (1, 'WF');
		INSERT INTO stage (id, workflow, name, color, icon, position, type) VALUES
			(1, 1, 'Open', 'gray', 'circle-dashed', 1, 'open');
		INSERT INTO project (id, name, workflow, folder) VALUES (1, 'P1', 1, 1), (2, 'P2', 1, 1);
		INSERT INTO checklist (id, project, name, isDefault) VALUES (1, 1, 'C1', 1), (2, 2, 'C2', 1);
		INSERT INTO task (id, checklist, stage, type, name, priority, timeCreated) VALUES
			(10, 1, 1, 1, 'Task', 'Medium', '2026-01-01T10:00:00Z');
		INSERT INTO document (id, project, title) VALUES (20, 1, 'Spec');
	`)
	repo := &repos.DocumentRepo{DB: db}
	const now = "2026-01-02T10:00:00Z"

	for _, tc := range []struct {
		name          string
		taskID, docID int
		want          error
	}{
		{"missing task", 999, 20, sql.ErrNoRows},
		{"missing document", 10, 999, sql.ErrNoRows},
	} {
		if _, err := repo.LinkTask(tc.taskID, tc.docID, now); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.name, err, tc.want)
		}
	}

	created, err := repo.LinkTask(10, 20, now)
	if err != nil || !created {
		t.Fatalf("first link: created=%v err=%v, want true nil", created, err)
	}
	created, err = repo.LinkTask(10, 20, now)
	if err != nil || created {
		t.Fatalf("repeat link: created=%v err=%v, want false nil (idempotent)", created, err)
	}

	// The project is re-read inside the transaction: once the task moves to
	// another project, linking a document from its old project is rejected.
	testdb.MustExec(t, db, `DELETE FROM task_document; UPDATE task SET checklist = 2 WHERE id = 10;`)
	if _, err := repo.LinkTask(10, 20, now); !errors.Is(err, repos.ErrDocumentTaskProjectMismatch) {
		t.Fatalf("cross-project link: got %v, want ErrDocumentTaskProjectMismatch", err)
	}
	var n int
	testdb.NoErr(t, db.QueryRow(`SELECT COUNT(*) FROM task_document;`).Scan(&n))
	if n != 0 {
		t.Fatalf("task_document rows after rejected link = %d, want 0", n)
	}
}

func TestDocumentRepoFTS5SearchTriggersRankingAndSanitization(t *testing.T) {
	db := testdb.Open(t, 0)
	testdb.MustExec(t, db, `
		INSERT INTO workflow (id, name) VALUES (1, 'WF');
		INSERT INTO stage (id, workflow, name, color, icon, position, type) VALUES
			(1, 1, 'Open', 'gray', 'circle-dashed', 1, 'open');
		INSERT INTO project (id, name, workflow, folder) VALUES (1, 'P1', 1, 1), (2, 'P2', 1, 1);
		INSERT INTO checklist (id, project, name, isDefault) VALUES (1, 1, 'C1', 1), (2, 2, 'C2', 1);
		INSERT INTO task (id, checklist, stage, type, name, priority, timeCreated) VALUES
			(10, 1, 1, 1, 'Task A', 'Medium', '2026-01-01T10:00:00Z'),
			(20, 2, 1, 1, 'Task B', 'Medium', '2026-01-01T10:00:00Z');
	`)
	repo := &repos.DocumentRepo{DB: db}

	// Create docs via repo so FTS triggers populate document_fts automatically.
	now := "2026-01-02T10:00:00Z"
	docBodyMatch, err := repo.CreateFromMarkdown(models.Document{
		DocumentSummary: models.DocumentSummary{
			Project: 1, Title: "General Notes", Kind: "markdown", FileName: "notes.md",
			Mime: "text/markdown", TimeCreated: now, TimeModified: now,
		},
		Body: "[]", Markdown: "# Intro\n\nThis note briefly mentions kubernetes deployment and auth-flow.",
	}, []string{"Ops"}, nil)
	testdb.NoErr(t, err)

	docTitleMatch, err := repo.CreateFromMarkdown(models.Document{
		DocumentSummary: models.DocumentSummary{
			Project: 1, Title: "Kubernetes Architecture", Kind: "markdown", FileName: "k8s-arch.md",
			Mime: "text/markdown", TimeCreated: now, TimeModified: now,
		},
		Body: "[]", Markdown: "# Kubernetes Architecture\n\nCluster topology and operators.",
	}, []string{"Architecture", "Ops"}, []int{10})
	testdb.NoErr(t, err)

	docOutdated, err := repo.CreateFromMarkdown(models.Document{
		DocumentSummary: models.DocumentSummary{
			Project: 1, Title: "Kubernetes Legacy v1", Kind: "markdown", FileName: "k8s-v1.md",
			Mime: "text/markdown", IsOutdated: true, TimeCreated: now, TimeModified: now,
		},
		Body: "[]", Markdown: "# Legacy\n\nOld kubernetes notes.",
	}, []string{"Legacy"}, nil)
	testdb.NoErr(t, err)

	_, err = repo.CreateFromMarkdown(models.Document{
		DocumentSummary: models.DocumentSummary{
			Project: 2, Title: "Other Project Kubernetes", Kind: "markdown", FileName: "other.md",
			Mime: "text/markdown", TimeCreated: now, TimeModified: now,
		},
		Body: "[]", Markdown: "# Other\n\nKubernetes in project 2.",
	}, nil, nil)
	testdb.NoErr(t, err)

	// 1. BM25 weighting: title match ranks above body match; outdated excluded by default.
	rows, _, err := repo.Search(models.DocumentSearchOptions{Query: "kubernetes", Limit: 20, Filters: models.DocumentFilters{ProjectID: 1, IncludeOutdated: false}})
	testdb.NoErr(t, err)
	if len(rows) != 2 {
		t.Fatalf("search kubernetes (p1, no outdated) len=%d, want 2", len(rows))
	}
	if rows[0].Document.ID != docTitleMatch || rows[1].Document.ID != docBodyMatch {
		t.Fatalf("BM25 order mismatch: got [%d, %d], want [%d, %d]",
			rows[0].Document.ID, rows[1].Document.ID, docTitleMatch, docBodyMatch)
	}
	if rows[0].Score <= rows[1].Score {
		t.Fatalf("expected title match score (%f) > body match score (%f)", rows[0].Score, rows[1].Score)
	}
	if len(rows[0].Document.Tags) != 2 || len(rows[0].Document.LinkedTasks) != 1 {
		t.Fatalf("expected hydrated tags & linked tasks, got tags=%+v tasks=%+v", rows[0].Document.Tags, rows[0].Document.LinkedTasks)
	}

	// 2. includeOutdated=true surfaces outdated doc.
	rowsWithOutdated, _, err := repo.Search(models.DocumentSearchOptions{Query: "kubernetes", Limit: 20, Filters: models.DocumentFilters{ProjectID: 1, IncludeOutdated: true}})
	testdb.NoErr(t, err)
	if len(rowsWithOutdated) != 3 {
		t.Fatalf("search kubernetes (includeOutdated=true) len=%d, want 3", len(rowsWithOutdated))
	}

	// 3. TagNames filter (case-insensitive) narrows to Architecture docs.
	archRows, _, err := repo.Search(models.DocumentSearchOptions{
		Query: "kubernetes", Limit: 20,
		Filters: models.DocumentFilters{ProjectID: 1, TagNames: []string{"architecture"}},
	})
	testdb.NoErr(t, err)
	if len(archRows) != 1 || archRows[0].Document.ID != docTitleMatch {
		t.Fatalf("tag filter search got %+v, want only docTitleMatch", archRows)
	}

	// 4. AND -> OR fallback when multi-word query has partial hits.
	orRows, _, err := repo.Search(models.DocumentSearchOptions{Query: "kubernetes nonexistentwordxyz", Limit: 20, Filters: models.DocumentFilters{ProjectID: 1}})
	testdb.NoErr(t, err)
	if len(orRows) != 2 {
		t.Fatalf("OR fallback expected 2 rows, got %d", len(orRows))
	}

	// 5. FTS5 query injection / punctuation / operator stress test: zero SQLite errors.
	nastyQueries := []string{
		"",
		"   ",
		"---",
		"???",
		`"unclosed quote`,
		`AND`,
		`OR`,
		`NOT`,
		`NEAR`,
		`title:kubernetes`,
		`nonexistent_col:foo`,
		`auth-flow`,
		`c++`,
		`(unbalanced`,
		`foo*bar`,
		`a"b"c`,
		`https://example.com/a:b?c=1&d=2`,
		`' OR 1=1 --`,
		`kubernetes NOT notes`,
	}
	for _, q := range nastyQueries {
		if _, _, err := repo.Search(models.DocumentSearchOptions{Query: q, Limit: 20}); err != nil {
			t.Fatalf("Search(%q) returned unexpected error: %v", q, err)
		}
	}

	// 6. Trigger sync on UPDATE and DELETE.
	newTitle := "Renamed Quantum Guide"
	testdb.NoErr(t, repo.UpdateAtomic(docBodyMatch, repos.DocumentAtomicUpdate{
		Title: &newTitle,
		ContentFn: func(kind, existingBody, existingMarkdown string) (string, string, bool, error) {
			return "[]", "# Quantum\n\nCompletely replaced content.", true, nil
		},
	}))
	afterUpdateOld, _, err := repo.Search(models.DocumentSearchOptions{Query: "deployment", Limit: 20, Filters: models.DocumentFilters{ProjectID: 1}})
	testdb.NoErr(t, err)
	if len(afterUpdateOld) != 0 {
		t.Fatalf("expected old FTS content removed after update, got %d rows", len(afterUpdateOld))
	}
	afterUpdateNew, _, err := repo.Search(models.DocumentSearchOptions{Query: "quantum", Limit: 20, Filters: models.DocumentFilters{ProjectID: 1}})
	testdb.NoErr(t, err)
	if len(afterUpdateNew) != 1 || afterUpdateNew[0].Document.ID != docBodyMatch {
		t.Fatalf("expected updated FTS content searchable, got %+v", afterUpdateNew)
	}

	testdb.NoErr(t, repo.Delete(docOutdated))
	afterDelete, _, err := repo.Search(models.DocumentSearchOptions{Query: "legacy", Limit: 20, Filters: models.DocumentFilters{ProjectID: 1, IncludeOutdated: true}})
	testdb.NoErr(t, err)
	if len(afterDelete) != 0 {
		t.Fatalf("expected deleted doc removed from FTS, got %d rows", len(afterDelete))
	}

	// 7. ResolveOrCreateTagsByName reuses existing tags case-insensitively and defaults new ones to gray.
	resolvedIDs, err := repo.ResolveOrCreateTagsByName(1, []string{"architecture", "NewTag"})
	testdb.NoErr(t, err)
	if len(resolvedIDs) != 2 {
		t.Fatalf("expected 2 resolved tag IDs, got %v", resolvedIDs)
	}
	tagsP1, err := repo.ListTagsByProject(1)
	testdb.NoErr(t, err)
	foundNewTag := false
	for _, tg := range tagsP1 {
		if tg.Name == "NewTag" {
			foundNewTag = true
			if tg.Color != "gray" {
				t.Fatalf("auto-created tag color = %q, want gray", tg.Color)
			}
		}
	}
	if !foundNewTag {
		t.Fatalf("expected NewTag to be created in project 1, got %+v", tagsP1)
	}

	// 8. CreateFromMarkdown rolls back atomically on cross-project or missing task IDs.
	var docCountBefore, tagCountBefore int
	testdb.NoErr(t, db.QueryRow(`SELECT COUNT(*) FROM document;`).Scan(&docCountBefore))
	testdb.NoErr(t, db.QueryRow(`SELECT COUNT(*) FROM document_tag;`).Scan(&tagCountBefore))

	if _, err := repo.CreateFromMarkdown(models.Document{
		DocumentSummary: models.DocumentSummary{
			Project: 1, Title: "Should Rollback", Kind: "markdown", FileName: "rb.md",
			Mime: "text/markdown", TimeCreated: now, TimeModified: now,
		},
		Body: "[]", Markdown: "# Rollback",
	}, []string{"OrphanTag"}, []int{20}); !errors.Is(err, repos.ErrDocumentTaskProjectMismatch) {
		t.Fatalf("cross-project CreateFromMarkdown err = %v, want ErrDocumentTaskProjectMismatch", err)
	}
	if _, err := repo.CreateFromMarkdown(models.Document{
		DocumentSummary: models.DocumentSummary{
			Project: 1, Title: "Missing Task", Kind: "markdown", FileName: "rb2.md",
			Mime: "text/markdown", TimeCreated: now, TimeModified: now,
		},
		Body: "[]", Markdown: "# Rollback 2",
	}, []string{"OrphanTag2"}, []int{99999}); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing-task CreateFromMarkdown err = %v, want sql.ErrNoRows", err)
	}

	var docCountAfter, tagCountAfter int
	testdb.NoErr(t, db.QueryRow(`SELECT COUNT(*) FROM document;`).Scan(&docCountAfter))
	testdb.NoErr(t, db.QueryRow(`SELECT COUNT(*) FROM document_tag;`).Scan(&tagCountAfter))
	if docCountAfter != docCountBefore || tagCountAfter != tagCountBefore {
		t.Fatalf("failed CreateFromMarkdown left orphans: docs %d->%d, tags %d->%d",
			docCountBefore, docCountAfter, tagCountBefore, tagCountAfter)
	}

	// Verify FTS5 integrity command passes cleanly.
	if _, err := db.Exec(`INSERT INTO document_fts(document_fts) VALUES('integrity-check');`); err != nil {
		t.Fatalf("document_fts integrity-check failed: %v", err)
	}
}

// Regression coverage for the unicode61 remove_diacritics tokenizer (no porter
// stemming), snippet sentinels, and single-rune prefix terms.
func TestDocumentRepoSearchMatchingAndSnippets(t *testing.T) {
	db := testdb.Open(t, 0)
	testdb.MustExec(t, db, `
		INSERT INTO workflow (id, name) VALUES (1, 'WF');
		INSERT INTO project (id, name, workflow, folder) VALUES (1, 'P1', 1, 1);
	`)
	repo := &repos.DocumentRepo{DB: db}
	const now = "2026-01-02T10:00:00Z"
	create := func(title, markdown string) int {
		t.Helper()
		id, err := repo.CreateFromMarkdown(models.Document{
			DocumentSummary: models.DocumentSummary{
				Project: 1, Title: title, Kind: "markdown", FileName: "doc.md",
				Mime: "text/markdown", TimeCreated: now, TimeModified: now,
			},
			Body: "[]", Markdown: markdown,
		}, nil, nil)
		testdb.NoErr(t, err)
		return id
	}
	search := func(q string) []repos.DocumentSearchRow {
		t.Helper()
		rows, _, err := repo.Search(models.DocumentSearchOptions{Query: q, Limit: 20})
		testdb.NoErr(t, err)
		return rows
	}
	ids := func(rows []repos.DocumentSearchRow) []int {
		out := make([]int, len(rows))
		for i, r := range rows {
			out[i] = r.Document.ID
		}
		return out
	}

	deployDoc := create("Release Notes", "## Deployment\n\nEmployment of the architecture café.")
	heredocDoc := create("Heredoc Wombat Guide", "cat <<EOF\nhello\nEOF")
	cppDoc := create("Language", "Written in C++.")
	cobraDoc := create("Snakes", "A cobra crawled by.")

	// Porter stemmed "deploy" to "deploi" and missed "deployment"; prefix
	// matching on unstemmed tokens finds every variant, and diacritics fold.
	for _, q := range []string{"deploy", "employ", "architect", "cafe", "café"} {
		if got := ids(search(q)); len(got) != 1 || got[0] != deployDoc {
			t.Errorf("search %q = %v, want [%d]", q, got, deployDoc)
		}
	}

	// A literal "<<" in the body must not hide a title-only hit's snippet.
	rows := search("wombat")
	if len(rows) != 1 || rows[0].Document.ID != heredocDoc {
		t.Fatalf("search wombat = %v, want [%d]", ids(rows), heredocDoc)
	}
	if rows[0].Snippet != "Heredoc <<Wombat>> Guide" {
		t.Errorf("title-only snippet = %q, want highlighted title", rows[0].Snippet)
	}
	// Body hits are still highlighted with the public << >> markers.
	if rows := search("hello"); len(rows) != 1 || !strings.Contains(rows[0].Snippet, "<<hello>>") {
		t.Errorf("body snippet = %+v, want <<hello>> highlight", rows)
	}

	// "C++" tokenizes to "c": exact token only, not every word starting with c.
	if got := ids(search("C++")); len(got) != 1 || got[0] != cppDoc {
		t.Errorf("search C++ = %v, want only [%d] (not cobra doc %d)", got, cppDoc, cobraDoc)
	}
}
