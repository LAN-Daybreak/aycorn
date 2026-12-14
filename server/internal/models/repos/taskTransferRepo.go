package repos

import (
	"database/sql"
	"strings"
	"time"

	models "github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

type TransferDestination struct {
	ChecklistID int
	ProjectID   int
	WorkflowID  int
}

func (repo *TaskRepo) ResolveDestination(checklistId int) (*TransferDestination, error) {
	return queryOne(
		repo.DB,
		func(s rowScanner, d *TransferDestination) error {
			return s.Scan(&d.ChecklistID, &d.ProjectID, &d.WorkflowID)
		},
		"SELECT c.id, c.project, p.workflow FROM checklist c INNER JOIN project p ON p.id = c.project WHERE c.id = ?;",
		checklistId,
	)
}

// WorkflowIDsForTasks returns the distinct workflow IDs for the projects
// owning the given tasks.
func (repo *TaskRepo) WorkflowIDsForTasks(ids []int) ([]int, error) {
	if len(ids) == 0 {
		return []int{}, nil
	}
	placeholders, args := intIdPlaceholders(ids)
	return queryScalars[int](
		repo.DB,
		`SELECT DISTINCT p.workflow
		   FROM task t
		  INNER JOIN checklist c ON c.id = t.checklist
		  INNER JOIN project p ON p.id = c.project
		  WHERE t.id IN (`+placeholders+`);`,
		args...,
	)
}

func (repo *TaskRepo) FindManyForTransfer(ids []int) ([]models.TaskWithProject, error) {
	if len(ids) == 0 {
		return []models.TaskWithProject{}, nil
	}
	placeholders, args := intIdPlaceholders(ids)
	return queryRows(
		repo.DB, scanTaskWithProjectAndBody,
		"SELECT c.project, COALESCE(t.body, '[]'), "+taskSelectBase+" "+taskFromJoin+" WHERE t.id IN ("+placeholders+");",
		args...,
	)
}

func (repo *TaskRepo) MoveMany(ids []int, checklistId int, stageId *int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	affected := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		oldProjects, err := taskProjectsByID(tx, ids)
		if err != nil {
			return err
		}
		destProjectID, err := checklistProjectID(tx, checklistId)
		if err != nil {
			return err
		}
		placeholders, idArgs := intIdPlaceholders(ids)
		query := "UPDATE task SET checklist = ?"
		args := []any{checklistId}
		if stageId != nil {
			query += ", stage = ?"
			args = append(args, *stageId)
		}
		affected, err = execAffected(tx, query+" WHERE id IN ("+placeholders+");", append(args, idArgs...)...)
		if err != nil {
			return err
		}
		if err := pruneCrossProjectTaskDocumentsInTx(tx, oldProjects, destProjectID, ids); err != nil {
			return err
		}
		return syncMovedTasksOrderInTx(tx, oldProjects, destProjectID, ids)
	})
	return affected, err
}

type CopyPlan struct {
	Source        models.TaskWithProject
	Name          string
	ChecklistID   int
	StageID       int
	TimeCompleted *time.Time
}

func (repo *TaskRepo) CopyMany(plans []CopyPlan, copyRelationships bool) ([]int, error) {
	if len(plans) == 0 {
		return []int{}, nil
	}
	type idPair struct {
		oldID       int
		newID       int64
		sameProject bool
	}
	newIDs := make([]int, 0, len(plans))
	pairs := make([]idPair, 0, len(plans))
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		insert, err := tx.Prepare(`
			INSERT INTO task (name, body, checklist, stage, type, timePlannedStart, timePlannedEnd, hasTimePlannedStart, hasTimePlannedEnd, timeCompleted, priority)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
		`)
		if err != nil {
			return err
		}
		defer insert.Close()

		projectByChecklist := map[int]int{}
		addedByProject := map[int][]int{}
		projectOrder := []int{}

		for _, plan := range plans {
			res, err := insert.Exec(
				plan.Name, plan.Source.Body, plan.ChecklistID, plan.StageID, plan.Source.Type.ID,
				timefmt.Format(plan.Source.TimePlannedStart), timefmt.Format(plan.Source.TimePlannedEnd),
				plan.Source.HasTimePlannedStart, plan.Source.HasTimePlannedEnd,
				timefmt.Format(plan.TimeCompleted), plan.Source.Priority,
			)
			if err != nil {
				return err
			}
			id, err := res.LastInsertId()
			if err != nil {
				return err
			}
			newIDs = append(newIDs, int(id))

			destProj, cached := projectByChecklist[plan.ChecklistID]
			if !cached {
				destProj, err = checklistProjectID(tx, plan.ChecklistID)
				if err != nil {
					return err
				}
				projectByChecklist[plan.ChecklistID] = destProj
			}
			pairs = append(pairs, idPair{
				oldID:       plan.Source.ID,
				newID:       id,
				sameProject: destProj == plan.Source.ProjectID,
			})
			if _, seen := addedByProject[destProj]; !seen {
				projectOrder = append(projectOrder, destProj)
			}
			addedByProject[destProj] = append(addedByProject[destProj], int(id))

			if copyRelationships {
				if err := copyTaskRelationshipsInTx(tx, plan.Source.ID, id); err != nil {
					return err
				}
			}
		}

		for _, projID := range projectOrder {
			if err := addTasksToProjectOrderInTx(tx, projID, addedByProject[projID]); err != nil {
				return err
			}
		}

		// Copy task_assignee rows set-based keyed on the old -> new task ID map.
		const chunkSize = 250
		for start := 0; start < len(pairs); start += chunkSize {
			end := start + chunkSize
			if end > len(pairs) {
				end = len(pairs)
			}
			chunk := pairs[start:end]
			values := strings.TrimRight(strings.Repeat("(?, ?),", len(chunk)), ",")
			args := make([]any, 0, len(chunk)*2)
			for _, p := range chunk {
				args = append(args, p.oldID, p.newID)
			}
			if _, err := tx.Exec(
				`WITH id_map(old_id, new_id) AS (VALUES `+values+`)
				 INSERT INTO task_assignee (task, name, position)
				 SELECT m.new_id, ta.name, ta.position
				   FROM id_map m
				  INNER JOIN task_assignee ta ON ta.task = m.old_id;`,
				args...,
			); err != nil {
				return err
			}
		}

		// Copy task_document links when duplicating within the same project and
		// copyRelationships is enabled. Cross-project copies omit document links
		// because documents are strictly project-scoped.
		if copyRelationships {
			sameProjPairs := make([]idPair, 0, len(pairs))
			for _, p := range pairs {
				if p.sameProject {
					sameProjPairs = append(sameProjPairs, p)
				}
			}
			nowTime := time.Now().UTC()
			now := timefmt.Format(&nowTime).(string)
			for start := 0; start < len(sameProjPairs); start += chunkSize {
				end := start + chunkSize
				if end > len(sameProjPairs) {
					end = len(sameProjPairs)
				}
				chunk := sameProjPairs[start:end]
				values := strings.TrimRight(strings.Repeat("(?, ?),", len(chunk)), ",")
				args := make([]any, 0, len(chunk)*2+1)
				for _, p := range chunk {
					args = append(args, p.oldID, p.newID)
				}
				args = append(args, now)
				if _, err := tx.Exec(
					`WITH id_map(old_id, new_id) AS (VALUES `+values+`)
					 INSERT OR IGNORE INTO task_document (task, document, timeCreated)
					 SELECT m.new_id, td.document, ?
					   FROM id_map m
					  INNER JOIN task_document td ON td.task = m.old_id;`,
					args...,
				); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return newIDs, nil
}

func copyTaskRelationshipsInTx(tx *sql.Tx, sourceId int, newId int64) error {
	if _, err := tx.Exec(`
		INSERT OR IGNORE INTO task_relationship (fromTask, toTask, relationshipType)
		SELECT ?, toTask, relationshipType FROM task_relationship WHERE fromTask = ?;
	`, newId, sourceId); err != nil {
		return err
	}
	_, err := tx.Exec(`
		INSERT OR IGNORE INTO task_relationship (fromTask, toTask, relationshipType)
		SELECT fromTask, ?, relationshipType FROM task_relationship WHERE toTask = ?;
	`, newId, sourceId)
	return err
}

// pruneCrossProjectTaskDocumentsInTx removes task_document links when tasks
// move into a different project, preserving links for same-project checklist
// moves because documents are strictly project-scoped.
func pruneCrossProjectTaskDocumentsInTx(tx *sql.Tx, oldProjects map[int]int, destProjectID int, ids []int) error {
	movedAcrossProjects := make([]int, 0, len(ids))
	for _, id := range ids {
		if oldProj, ok := oldProjects[id]; ok && oldProj != destProjectID {
			movedAcrossProjects = append(movedAcrossProjects, id)
		}
	}
	if len(movedAcrossProjects) == 0 {
		return nil
	}
	placeholders, taskArgs := intIdPlaceholders(movedAcrossProjects)
	args := append(taskArgs, destProjectID)
	_, err := tx.Exec(
		`DELETE FROM task_document
		  WHERE task IN (`+placeholders+`)
		    AND document IN (SELECT id FROM document WHERE project <> ?);`,
		args...,
	)
	return err
}
