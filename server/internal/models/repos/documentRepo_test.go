package repos_test

import (
	"database/sql"
	"errors"
	"testing"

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
