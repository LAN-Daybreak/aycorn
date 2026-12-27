package repos

import (
	"database/sql"

	models "github.com/waseem-polus/aycorn/server/internal/models"
)

type ProjectRepo struct {
	DB *sql.DB
}

// projectSelect uses correlated subqueries for task counts instead of outer
// JOIN + GROUP BY so callers (e.g. FindPinnedProjects) can safely join other
// tables without multiplying task counts or requiring GROUP BY maintenance.
const projectSelect = `
SELECT p.id, p.name, p.icon, p.color,
       EXISTS(SELECT 1 FROM pinned_project pp WHERE pp.project = p.id),
       p.archived, p.folder, p.workflow, w.name,
       (SELECT COUNT(*) FROM task t
          JOIN checklist c ON c.id = t.checklist
         WHERE c.project = p.id),
       (SELECT COUNT(*) FROM task t
          JOIN checklist c ON c.id = t.checklist
          JOIN stage s ON s.id = t.stage
         WHERE c.project = p.id AND s.type = 'done'),
       p.timeCreated, p.timeModified
FROM project p
JOIN workflow w ON p.workflow = w.id`

func scanProject(s rowScanner, p *models.Project) error {
	return s.Scan(
		&p.ID, &p.Name, &p.Icon, &p.Color, &p.Pinned, &p.Archived, &p.Folder,
		&p.Workflow, &p.WorkflowName, &p.TaskCount, &p.DoneTaskCount,
		&p.TimeCreated, &p.TimeModified,
	)
}

// All returns pinned projects first (in their manual pin order), followed by
// unpinned projects most recently updated first — the order the projects page
// renders cards in. A nil archived filter returns both open and archived, which
// is what callers outside the projects page (task pickers, the upcoming page)
// want: archiving is a projects-page concern only.
func (repo *ProjectRepo) All(archived *bool) ([]models.Project, error) {
	query := projectSelect + " LEFT JOIN pinned_project pin ON pin.project = p.id"
	args := []any{}
	if archived != nil {
		query += " WHERE p.archived = ?"
		args = append(args, *archived)
	}
	return queryRows(repo.DB, scanProject, query+" ORDER BY (pin.project IS NULL) ASC, pin.sortIndex ASC, p.timeModified DESC, p.id ASC;", args...)
}

func (repo *ProjectRepo) FindOne(id int) (*models.Project, error) {
	return queryOne(repo.DB, scanProject, projectSelect+" WHERE p.id = ?;", id)
}

// DeletionSummary counts everything deleted with the project, including
// completed tasks and outdated documents, in one unfiltered snapshot.
func (repo *ProjectRepo) DeletionSummary(id int) (*models.ProjectDeletionSummary, error) {
	return queryOne(repo.DB, func(s rowScanner, summary *models.ProjectDeletionSummary) error {
		return s.Scan(&summary.Name, &summary.TaskCount, &summary.ChecklistCount, &summary.DocumentCount)
	}, `
		SELECT COALESCE(p.name, ''),
		       (SELECT COUNT(*) FROM task t JOIN checklist c ON c.id = t.checklist WHERE c.project = p.id),
		       (SELECT COUNT(*) FROM checklist WHERE project = p.id),
		       (SELECT COUNT(*) FROM document WHERE project = p.id)
		FROM project p WHERE p.id = ?;`, id)
}

func (repo *ProjectRepo) FindPinnedProjects() ([]models.Project, error) {
	query := projectSelect + `
JOIN pinned_project pin ON pin.project = p.id
WHERE p.archived = 0
ORDER BY pin.sortIndex ASC, p.id ASC;`
	return queryRows(repo.DB, scanProject, query)
}

// UpdateProject deliberately does not write `pinned`, `archived`, or `workflow`:
// pinning lives in pinned_project, archiving has to force-unpin in the same tx,
// and workflow switches must go through SwitchWorkflow so task stages are remapped.
func (repo *ProjectRepo) UpdateProject(project *models.Project) (bool, error) {
	return execModified(
		repo.DB,
		"UPDATE project SET name = ?, folder = ?, icon = ?, color = ? WHERE id = ?;",
		project.Name, project.Folder, project.Icon, project.Color, project.ID,
	)
}

func (repo *ProjectRepo) CreateProject(workflowId int, folderId int) (int64, error) {
	const insert = "INSERT INTO project (name, workflow, folder) "
	if folderId == 0 {
		return repo.createWithDefaultChecklist(insert+
			"SELECT '', ?, id FROM project_folder WHERE isDefault = 1 LIMIT 1 RETURNING id;", workflowId)
	}
	return repo.createWithDefaultChecklist(insert+"VALUES ('', ?, ?) RETURNING id;", workflowId, folderId)
}

func (repo *ProjectRepo) DuplicateProjectConfig(sourceID int) (int, error) {
	id, err := repo.createWithDefaultChecklist(`
		INSERT INTO project (name, workflow, folder, icon, color)
		SELECT name || ' (copy)', workflow, folder, icon, color
		FROM project WHERE id = ? RETURNING id;`, sourceID)
	return int(id), err
}

func (repo *ProjectRepo) createWithDefaultChecklist(insert string, args ...any) (int64, error) {
	var id int64
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		// RETURNING yields ErrNoRows if the source project or default folder is missing.
		if err := tx.QueryRow(insert, args...).Scan(&id); err != nil {
			return err
		}
		return execMustAffect(tx, "INSERT INTO checklist (name, project, isDefault) VALUES ('Default', ?, true);", id)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (repo *ProjectRepo) UpdateManyPinned(ids []int, pinned bool) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if !pinned {
		placeholders, args := intIdPlaceholders(ids)
		return execAffected(repo.DB, "DELETE FROM pinned_project WHERE project IN ("+placeholders+");", args...)
	}

	pinnedCount := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		next := 0
		if err := tx.QueryRow("SELECT COALESCE(MAX(sortIndex), -1) + 1 FROM pinned_project;").Scan(&next); err != nil {
			return err
		}
		stmt, err := tx.Prepare(
			"INSERT OR IGNORE INTO pinned_project (project, sortIndex)" +
				" SELECT id, ? FROM project WHERE id = ? AND archived = 0;",
		)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, id := range ids {
			res, err := stmt.Exec(next, id)
			if err != nil {
				return err
			}
			if affected, err := res.RowsAffected(); err != nil {
				return err
			} else if affected > 0 {
				pinnedCount++
				next++
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return pinnedCount, nil
}

func (repo *ProjectRepo) UpdateManyArchived(ids []int, archived bool) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	affected := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		placeholders, args := intIdPlaceholders(ids)
		var err error
		affected, err = execAffected(
			tx,
			"UPDATE project SET archived = ? WHERE id IN ("+placeholders+") AND archived <> ?;",
			append(append([]any{archived}, args...), archived)...,
		)
		if err != nil {
			return err
		}
		if archived {
			_, err = tx.Exec("DELETE FROM pinned_project WHERE project IN ("+placeholders+");", args...)
		}
		return err
	})
	if err != nil {
		return 0, err
	}
	return affected, nil
}

func (repo *ProjectRepo) UpdateManyFolder(ids []int, folderId int) (int, error) {
	return updateManyFields(repo.DB, "project", ids, map[string]any{"folder": folderId})
}

func (repo *ProjectRepo) UpdateManyFields(ids []int, fields map[string]any) (int, error) {
	return updateManyFields(repo.DB, "project", ids, fields)
}

func (repo *ProjectRepo) ReorderPinned(ids []int) error {
	return withTx(repo.DB, func(tx *sql.Tx) error {
		stmt, err := tx.Prepare("UPDATE pinned_project SET sortIndex = ? WHERE project = ?;")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for i, id := range ids {
			if _, err := stmt.Exec(i, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (repo *ProjectRepo) PinnedIDs() ([]int, error) {
	return queryScalars[int](repo.DB, "SELECT project FROM pinned_project ORDER BY sortIndex ASC, project ASC;")
}

func (repo *ProjectRepo) DeleteMany(ids []int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	affected := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		placeholders, args := intIdPlaceholders(ids)
		if _, err := tx.Exec(
			"DELETE FROM task WHERE checklist IN (SELECT id FROM checklist WHERE project IN ("+placeholders+"));",
			args...,
		); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM checklist WHERE project IN ("+placeholders+");", args...); err != nil {
			return err
		}
		var err error
		affected, err = execAffected(tx, "DELETE FROM project WHERE id IN ("+placeholders+");", args...)
		return err
	})
	if err != nil {
		return 0, err
	}
	return affected, nil
}

func (repo *ProjectRepo) SwitchWorkflow(
	projectId, oldWorkflowId, newWorkflowId, fallbackStageId int,
	mappings map[int]int,
) (int, error) {
	moved := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		mapStmt, err := tx.Prepare(
			"UPDATE task SET stage = ? WHERE stage = ?" +
				" AND checklist IN (SELECT id FROM checklist WHERE project = ?);",
		)
		if err != nil {
			return err
		}
		defer mapStmt.Close()

		for fromId, toId := range mappings {
			res, err := mapStmt.Exec(toId, fromId, projectId)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			moved += int(n)
		}

		n, err := execAffected(
			tx,
			"UPDATE task SET stage = ?"+
				" WHERE checklist IN (SELECT id FROM checklist WHERE project = ?)"+
				" AND stage IN (SELECT id FROM stage WHERE workflow = ?);",
			fallbackStageId, projectId, oldWorkflowId,
		)
		if err != nil {
			return err
		}
		moved += n

		_, err = tx.Exec("UPDATE project SET workflow = ? WHERE id = ?;", newWorkflowId, projectId)
		return err
	})
	if err != nil {
		return 0, err
	}
	return moved, nil
}

func (repo *ProjectRepo) CountByWorkflow(workflowId int) (int, error) {
	var count int
	err := repo.DB.QueryRow("SELECT COUNT(*) FROM project WHERE workflow = ?;", workflowId).Scan(&count)
	return count, err
}
