package repos

import (
	"database/sql"

	models "github.com/waseem-polus/aycorn/server/internal/models"
)

type StageRepo struct {
	DB *sql.DB
}

const stageSelect = "SELECT s.id, s.workflow, s.name, COALESCE(s.description, ''), s.color, s.icon, s.position, s.type, COUNT(t.id), s.timeCreated, s.timeModified FROM stage s LEFT JOIN task t ON t.stage = s.id"

func scanStage(s rowScanner, st *models.Stage) error {
	return s.Scan(
		&st.ID, &st.Workflow, &st.Name, &st.Description, &st.Color, &st.Icon,
		&st.Position, &st.Type, &st.TaskCount, &st.TimeCreated, &st.TimeModified,
	)
}

func (repo *StageRepo) All() ([]models.Stage, error) {
	return queryRows(repo.DB, scanStage, stageSelect+" GROUP BY s.id ORDER BY s.workflow, s.position;")
}

func (repo *StageRepo) CountByWorkflow(workflowId int) (int, error) {
	var count int
	err := repo.DB.QueryRow("SELECT COUNT(*) FROM stage WHERE workflow = ?;", workflowId).Scan(&count)
	return count, err
}

func (repo *StageRepo) ByWorkflow(workflowId int, limit int) ([]models.Stage, error) {
	query := stageSelect + " WHERE s.workflow = ? GROUP BY s.id ORDER BY s.position"
	args := []any{workflowId}
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}
	return queryRows(repo.DB, scanStage, query+";", args...)
}

func (repo *StageRepo) ByWorkflowForProject(workflowId int, projectId int) ([]models.Stage, error) {
	query := stageSelect +
		" AND t.checklist IN (SELECT id FROM checklist WHERE project = ?)" +
		" WHERE s.workflow = ? GROUP BY s.id ORDER BY s.position;"
	return queryRows(repo.DB, scanStage, query, projectId, workflowId)
}

func (repo *StageRepo) FindOne(id int) (*models.Stage, error) {
	return queryOne(repo.DB, scanStage, stageSelect+" WHERE s.id = ? GROUP BY s.id;", id)
}

func (repo *StageRepo) FirstByType(workflowId int, stageType string) (*models.Stage, error) {
	return queryOne(repo.DB, scanStage, stageSelect+" WHERE s.workflow = ? AND s.type = ? GROUP BY s.id ORDER BY s.position LIMIT 1;", workflowId, stageType)
}

func (repo *StageRepo) Create(stage *models.Stage) (int64, error) {
	return execInsertID(
		repo.DB,
		"INSERT INTO stage (workflow, name, description, color, icon, position, type) VALUES (?, ?, ?, ?, ?, ?, ?);",
		stage.Workflow, stage.Name, stage.Description, stage.Color, stage.Icon, stage.Position, stage.Type,
	)
}

func (repo *StageRepo) Update(stage *models.Stage) (bool, error) {
	return execModified(
		repo.DB,
		"UPDATE stage SET name = ?, description = ?, color = ?, icon = ?, position = ?, type = ? WHERE id = ?;",
		stage.Name, stage.Description, stage.Color, stage.Icon, stage.Position, stage.Type, stage.ID,
	)
}

func (repo *StageRepo) Delete(id int) (bool, error) {
	return execModified(repo.DB, "DELETE FROM stage WHERE id = ?;", id)
}

func (repo *StageRepo) FindManyByIds(ids []int) ([]models.Stage, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	placeholders, args := intIdPlaceholders(ids)
	return queryRows(repo.DB, scanStage, stageSelect+" WHERE s.id IN ("+placeholders+") GROUP BY s.id;", args...)
}

func (repo *StageRepo) DeleteManyWithTaskMove(ids []int, mappings map[int]int) (int, error) {
	return deleteManyWithTaskReassign(repo.DB, "stage", "stage", " AND type <> 'open'", ids, mappings)
}

func (repo *StageRepo) MaxPosition(workflowId int) (int, error) {
	var max int
	err := repo.DB.QueryRow("SELECT COALESCE(MAX(position), 0) FROM stage WHERE workflow = ?;", workflowId).Scan(&max)
	return max, err
}

func (repo *StageRepo) UpdateTypeMany(ids []int, stageType string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	placeholders, args := intIdPlaceholders(ids)
	return execAffected(
		repo.DB,
		"UPDATE stage SET type = ? WHERE id IN ("+placeholders+") AND type <> 'open';",
		append([]any{stageType}, args...)...,
	)
}

func (repo *StageRepo) UpdateColorMany(ids []int, color string) (int, error) {
	return updateManyFields(repo.DB, "stage", ids, map[string]any{"color": color})
}

func (repo *StageRepo) UpdateIconMany(ids []int, icon string) (int, error) {
	return updateManyFields(repo.DB, "stage", ids, map[string]any{"icon": icon})
}

func (repo *StageRepo) BulkMove(workflowId int, ids []int, beforeId *int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	moved := 0
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		current, err := queryScalars[int](tx, "SELECT id FROM stage WHERE workflow = ? ORDER BY position;", workflowId)
		if err != nil {
			return err
		}

		selected := make(map[int]struct{}, len(ids))
		for _, id := range ids {
			selected[id] = struct{}{}
		}

		var block, remaining []int
		for _, id := range current {
			if _, ok := selected[id]; ok {
				block = append(block, id)
			} else {
				remaining = append(remaining, id)
			}
		}

		insertIdx := len(remaining)
		if beforeId != nil {
			anchorPos := -1
			for i, id := range current {
				if id == *beforeId {
					anchorPos = i
					break
				}
			}
			if anchorPos != -1 {
				anchorId := *beforeId
				if _, isSelected := selected[anchorId]; isSelected {
					anchorId = 0
					for i := anchorPos + 1; i < len(current); i++ {
						if _, sel := selected[current[i]]; !sel {
							anchorId = current[i]
							break
						}
					}
				}
				if anchorId != 0 {
					for i, id := range remaining {
						if id == anchorId {
							insertIdx = i
							break
						}
					}
				}
			}
		}

		final := make([]int, 0, len(current))
		final = append(final, remaining[:insertIdx]...)
		final = append(final, block...)
		final = append(final, remaining[insertIdx:]...)

		moved = len(block)
		return reorderStagesInTx(tx, workflowId, final)
	})
	if err != nil {
		return 0, err
	}
	return moved, nil
}

func reorderStagesInTx(tx *sql.Tx, workflowId int, orderedStageIds []int) error {
	stmt, err := tx.Prepare("UPDATE stage SET position = ? WHERE id = ? AND workflow = ?;")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i, stageId := range orderedStageIds {
		if _, err := stmt.Exec(i+1, stageId, workflowId); err != nil {
			return err
		}
	}
	return nil
}

func (repo *StageRepo) Reorder(workflowId int, orderedStageIds []int) error {
	return withTx(repo.DB, func(tx *sql.Tx) error {
		return reorderStagesInTx(tx, workflowId, orderedStageIds)
	})
}
