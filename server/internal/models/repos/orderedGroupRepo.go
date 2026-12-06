package repos

import (
	"database/sql"

	models "github.com/waseem-polus/aycorn/server/internal/models"
)

// OrderedGroupRepo backs ordered, default-protected grouping tables
// (project_folder and task_type_category). Table/column names are unexported
// and set only by the package constructors below.
type OrderedGroupRepo struct {
	DB         *sql.DB
	table      string
	childTable string
	childFKCol string
}

func NewProjectFolderRepo(db *sql.DB) *OrderedGroupRepo {
	return &OrderedGroupRepo{DB: db, table: "project_folder", childTable: "project", childFKCol: "folder"}
}

func NewTaskTypeCategoryRepo(db *sql.DB) *OrderedGroupRepo {
	return &OrderedGroupRepo{DB: db, table: "task_type_category", childTable: "task_type", childFKCol: "category"}
}

func scanOrderedGroup(s rowScanner, g *models.OrderedGroup) error {
	return s.Scan(&g.ID, &g.Name, &g.IsDefault, &g.SortOrder)
}

func (r *OrderedGroupRepo) All() ([]models.OrderedGroup, error) {
	return queryRows(r.DB, scanOrderedGroup, "SELECT id, name, isDefault, sortOrder FROM "+r.table+" ORDER BY sortOrder ASC;")
}

func (r *OrderedGroupRepo) FindOne(id int) (*models.OrderedGroup, error) {
	return queryOne(r.DB, scanOrderedGroup, "SELECT id, name, isDefault, sortOrder FROM "+r.table+" WHERE id = ?;", id)
}

func (r *OrderedGroupRepo) DefaultID() (int, error) {
	var id int
	err := r.DB.QueryRow("SELECT id FROM " + r.table + " WHERE isDefault = 1 LIMIT 1;").Scan(&id)
	return id, err
}

func (r *OrderedGroupRepo) MaxSortOrder() (int, error) {
	var max int
	err := r.DB.QueryRow("SELECT COALESCE(MAX(sortOrder), -1) FROM " + r.table + ";").Scan(&max)
	return max, err
}

func (r *OrderedGroupRepo) Create(g *models.OrderedGroup) (*models.OrderedGroup, error) {
	var id int
	if err := r.DB.QueryRow("INSERT INTO "+r.table+" (name, sortOrder) VALUES (?, ?) RETURNING id;", g.Name, g.SortOrder).Scan(&id); err != nil {
		return nil, err
	}
	return r.FindOne(id)
}

func (r *OrderedGroupRepo) Update(g *models.OrderedGroup) (bool, error) {
	return execModified(r.DB, "UPDATE "+r.table+" SET name = ?, sortOrder = ? WHERE id = ?;", g.Name, g.SortOrder, g.ID)
}

func (r *OrderedGroupRepo) CountChildren(id int) (int, error) {
	var count int
	err := r.DB.QueryRow("SELECT COUNT(*) FROM "+r.childTable+" WHERE "+r.childFKCol+" = ?;", id).Scan(&count)
	return count, err
}

func (r *OrderedGroupRepo) DeleteAndReassign(id int, transferID int) error {
	return withTx(r.DB, func(tx *sql.Tx) error {
		if transferID != 0 {
			if _, err := tx.Exec("UPDATE "+r.childTable+" SET "+r.childFKCol+" = ? WHERE "+r.childFKCol+" = ?;", transferID, id); err != nil {
				return err
			}
		}
		_, err := tx.Exec("DELETE FROM "+r.table+" WHERE id = ?;", id)
		return err
	})
}

func (r *OrderedGroupRepo) Reorder(ids []int) error {
	return reorderSortOrder(r.DB, r.table, ids)
}
