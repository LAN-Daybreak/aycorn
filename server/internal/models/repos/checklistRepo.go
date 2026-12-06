package repos

import (
	"database/sql"

	models "github.com/waseem-polus/aycorn/server/internal/models"
)

type ChecklistRepo struct {
	DB *sql.DB
}

func (repo *ChecklistRepo) InProject(projectId int) ([]models.ChecklistDetails, error) {
	query := `
		SELECT c.id, c.name, COALESCE(c.description, ''), c.project,
			c.timeCreated, c.timeModified, c.isDefault,
			COUNT(t.id),
			SUM(CASE WHEN s.type = 'done' THEN 1 ELSE 0 END),
			CASE
				WHEN COUNT(t.id) = 0 THEN 'unused'
				WHEN SUM(CASE WHEN s.type != 'done' THEN 1 ELSE 0 END) = 0 THEN 'done'
				ELSE 'doing'
			END
		FROM checklist c
			LEFT JOIN task t ON t.checklist = c.id
			LEFT JOIN stage s ON s.id = t.stage
		WHERE c.project = ?
		GROUP BY c.id
		ORDER BY c.id;
	`
	checklists, err := queryRows(repo.DB, func(s rowScanner, c *models.ChecklistDetails) error {
		c.StageCounts = []models.StageCount{}
		return s.Scan(
			&c.ID, &c.Name, &c.Description, &c.Project,
			&c.TimeCreated, &c.TimeModified, &c.IsDefault,
			&c.TotalCount, &c.DoneCount, &c.Status,
		)
	}, query, projectId)
	if err != nil {
		return nil, err
	}

	indexByID := make(map[int]int, len(checklists))
	for i, c := range checklists {
		indexByID[c.ID] = i
	}

	type checklistStageCount struct {
		checklistID int
		models.StageCount
	}
	stageCounts, err := queryRows(repo.DB, func(s rowScanner, r *checklistStageCount) error {
		return s.Scan(&r.checklistID, &r.StageID, &r.Count)
	}, `
		SELECT t.checklist, t.stage, COUNT(*)
		FROM task t
		WHERE t.checklist IN (SELECT id FROM checklist WHERE project = ?)
		GROUP BY t.checklist, t.stage;
	`, projectId)
	if err != nil {
		return nil, err
	}
	for _, sc := range stageCounts {
		if i, ok := indexByID[sc.checklistID]; ok {
			checklists[i].StageCounts = append(checklists[i].StageCounts, sc.StageCount)
		}
	}
	return checklists, nil
}

func (repo *ChecklistRepo) FindOne(id int64) (*models.Checklist, error) {
	return queryOne(repo.DB, func(s rowScanner, c *models.Checklist) error {
		return s.Scan(&c.ID, &c.Name, &c.Description, &c.Project, &c.TimeCreated, &c.TimeModified, &c.IsDefault)
	}, "SELECT id, name, COALESCE(description, ''), project, timeCreated, timeModified, isDefault FROM checklist WHERE id = ?;", id)
}

func (repo *ChecklistRepo) CreateDefaultChecklist(projectId int) error {
	_, err := repo.DB.Exec("INSERT INTO checklist (name, project, isDefault) VALUES ('Default', ?, true);", projectId)
	return err
}

func (repo *ChecklistRepo) CreateChecklist(projectId int, name string) (*models.Checklist, error) {
	id, err := execInsertID(repo.DB, "INSERT INTO checklist (name, project, isDefault) VALUES (?, ?, ?) RETURNING id;", name, projectId, false)
	if err != nil {
		return nil, err
	}
	return repo.FindOne(id)
}

func (repo *ChecklistRepo) UpdateChecklist(checklist *models.Checklist) (bool, error) {
	return execModified(
		repo.DB,
		"UPDATE checklist SET name = ?, description = ?, isDefault = ? WHERE id = ?;",
		checklist.Name, checklist.Description, checklist.IsDefault, checklist.ID,
	)
}

func (repo *ChecklistRepo) DeleteWithTransfer(checklistId, transferChecklistId, promoteID int) (bool, error) {
	deleted := false
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		if transferChecklistId > 0 {
			if _, err := tx.Exec("UPDATE task SET checklist = ? WHERE checklist = ?;", transferChecklistId, checklistId); err != nil {
				return err
			}
		}
		if promoteID > 0 {
			if _, err := tx.Exec("UPDATE checklist SET isDefault = true WHERE id = ?;", promoteID); err != nil {
				return err
			}
		}
		var err error
		deleted, err = execModified(tx, "DELETE FROM checklist WHERE id = ?;", checklistId)
		return err
	})
	if err != nil {
		return false, err
	}
	return deleted, nil
}
