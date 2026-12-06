package repos

import (
	"database/sql"

	models "github.com/waseem-polus/aycorn/server/internal/models"
)

type WorkflowRepo struct {
	DB *sql.DB
}

type StageDefault struct {
	Name        string
	Description string
	Color       string
	Icon        string
	Type        string
}

var StageDefaults = map[string]StageDefault{
	"open":  {Name: "Open", Description: "Tasks are being planned", Color: "gray", Icon: "circle-dashed", Type: "open"},
	"todo":  {Name: "Todo", Description: "Tasks are ready to start", Color: "orange", Icon: "circle", Type: "todo"},
	"doing": {Name: "Doing", Description: "Tasks are being worked on", Color: "green", Icon: "circle-dot", Type: "doing"},
	"done":  {Name: "Done", Description: "Tasks are completed", Color: "purple", Icon: "circle-check", Type: "done"},
}

const workflowSelect = "SELECT id, name, COALESCE(description, ''), timeCreated, timeModified FROM workflow"

func scanWorkflow(s rowScanner, w *models.Workflow) error {
	return s.Scan(&w.ID, &w.Name, &w.Description, &w.TimeCreated, &w.TimeModified)
}

func (repo *WorkflowRepo) All() ([]models.Workflow, error) {
	return queryRows(repo.DB, scanWorkflow, workflowSelect+" ORDER BY id;")
}

func (repo *WorkflowRepo) FindOne(id int) (*models.Workflow, error) {
	return queryOne(repo.DB, scanWorkflow, workflowSelect+" WHERE id = ?;", id)
}

func (repo *WorkflowRepo) CreateWithStages(name, description string, stages []models.Stage) (int64, error) {
	var newID int64
	err := withTx(repo.DB, func(tx *sql.Tx) error {
		var err error
		newID, err = execInsertID(tx, "INSERT INTO workflow (name, description) VALUES (?, ?);", name, description)
		if err != nil {
			return err
		}
		stmt, err := tx.Prepare(`
			INSERT INTO stage (workflow, name, description, color, icon, position, type)
			VALUES (?, ?, ?, ?, ?, ?, ?);
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, st := range stages {
			if _, err := stmt.Exec(newID, st.Name, st.Description, st.Color, st.Icon, st.Position, st.Type); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return newID, nil
}

func (repo *WorkflowRepo) Update(workflow *models.Workflow) (bool, error) {
	return execModified(repo.DB, "UPDATE workflow SET name = ?, description = ? WHERE id = ?;", workflow.Name, workflow.Description, workflow.ID)
}

func (repo *WorkflowRepo) Delete(id int) (bool, error) {
	return execModified(repo.DB, "DELETE FROM workflow WHERE id = ?;", id)
}

func (repo *WorkflowRepo) DeleteMany(ids []int) (int, error) {
	return deleteManyByID(repo.DB, "workflow", ids)
}
