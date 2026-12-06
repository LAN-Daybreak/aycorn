package repos

import (
	"database/sql"

	models "github.com/waseem-polus/aycorn/server/internal/models"
)

type TaskTypeRepo struct {
	DB *sql.DB
}

const taskTypeColumns = "id, name, COALESCE(description, ''), icon, color, isDefault, category"

func scanTaskType(s rowScanner, tt *models.TaskType) error {
	return s.Scan(&tt.ID, &tt.Name, &tt.Description, &tt.Icon, &tt.Color, &tt.IsDefault, &tt.Category)
}

func (repo *TaskTypeRepo) AllWithCounts(filter string) ([]models.TaskTypeGlobal, error) {
	query := `
		SELECT ` + taskTypeColumns + `,
			(SELECT COUNT(DISTINCT c.project) FROM task t INNER JOIN checklist c ON c.id = t.checklist WHERE t.type = tt.id) AS projectCount,
			(SELECT COUNT(*) FROM task t WHERE t.type = tt.id) AS taskCount
		FROM task_type tt `
	switch filter {
	case "in-use":
		query += "WHERE EXISTS (SELECT 1 FROM task t WHERE t.type = tt.id) "
	case "unused":
		query += "WHERE NOT EXISTS (SELECT 1 FROM task t WHERE t.type = tt.id) "
	}
	query += "ORDER BY tt.isDefault DESC, tt.id ASC;"

	return queryRows(repo.DB, func(s rowScanner, g *models.TaskTypeGlobal) error {
		return s.Scan(&g.ID, &g.Name, &g.Description, &g.Icon, &g.Color, &g.IsDefault, &g.Category, &g.ProjectCount, &g.TaskCount)
	}, query)
}

func (repo *TaskTypeRepo) InUseForProject(projectId int) ([]models.TaskType, error) {
	query := `
		SELECT ` + taskTypeColumns + `
		FROM task_type tt
		WHERE EXISTS (
			SELECT 1 FROM task t
			INNER JOIN checklist c ON c.id = t.checklist
			WHERE t.type = tt.id AND c.project = ?
		)
		ORDER BY tt.isDefault DESC, tt.name ASC;
	`
	return queryRows(repo.DB, scanTaskType, query, projectId)
}

func (repo *TaskTypeRepo) FindOne(id int) (*models.TaskType, error) {
	return queryOne(repo.DB, scanTaskType, "SELECT "+taskTypeColumns+" FROM task_type WHERE id = ?;", id)
}

func (repo *TaskTypeRepo) DefaultTypeID() (int, error) {
	var id int
	err := repo.DB.QueryRow("SELECT id FROM task_type WHERE isDefault = 1 LIMIT 1;").Scan(&id)
	return id, err
}

func (repo *TaskTypeRepo) Create(tt *models.TaskType) (*models.TaskType, error) {
	var id int
	err := repo.DB.QueryRow(
		"INSERT INTO task_type (name, description, icon, color, category) VALUES (?, ?, ?, ?, ?) RETURNING id;",
		tt.Name, tt.Description, tt.Icon, tt.Color, tt.Category,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	return repo.FindOne(id)
}

func (repo *TaskTypeRepo) Update(tt *models.TaskType) (bool, error) {
	return execModified(
		repo.DB,
		"UPDATE task_type SET name = ?, description = ?, icon = ?, color = ?, category = ? WHERE id = ?;",
		tt.Name, tt.Description, tt.Icon, tt.Color, tt.Category, tt.ID,
	)
}

func (repo *TaskTypeRepo) CountTasks(id int) (int, error) {
	var count int
	err := repo.DB.QueryRow("SELECT COUNT(*) FROM task WHERE type = ?;", id).Scan(&count)
	return count, err
}

func (repo *TaskTypeRepo) TransferAndDelete(id int, transferToID int) error {
	mappings := map[int]int{}
	if transferToID != 0 {
		mappings[id] = transferToID
	}
	_, err := deleteManyWithTaskReassign(repo.DB, "task_type", "type", " AND isDefault = 0", []int{id}, mappings)
	return err
}

func (repo *TaskTypeRepo) UpdateManyFields(ids []int, fields map[string]any) (int, error) {
	return updateManyFields(repo.DB, "task_type", ids, fields)
}

func (repo *TaskTypeRepo) BulkTransferAndDelete(ids []int, mappings map[int]int) (int, error) {
	return deleteManyWithTaskReassign(repo.DB, "task_type", "type", " AND isDefault = 0", ids, mappings)
}
