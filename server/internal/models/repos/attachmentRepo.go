package repos

import (
	"database/sql"

	"github.com/waseem-polus/aycorn/server/internal/models"
)

type AttachmentRepo struct {
	DB *sql.DB
}

func scanAttachment(s rowScanner, a *models.Attachment) error {
	return s.Scan(&a.ID, &a.TaskID, &a.Mime, &a.Size, &a.Data, &a.TimeCreated)
}

func (repo *AttachmentRepo) Create(taskID int, mime string, data []byte, timeCreated string) (int, error) {
	id, err := execInsertID(
		repo.DB,
		`INSERT INTO attachment (task, mime, size, data, timeCreated) VALUES (?, ?, ?, ?, ?);`,
		taskID, mime, len(data), data, timeCreated,
	)
	if err != nil {
		return 0, err
	}
	return int(id), nil
}

func (repo *AttachmentRepo) GetByID(id int) (*models.Attachment, error) {
	return queryOne(
		repo.DB,
		scanAttachment,
		`SELECT id, task, mime, size, data, timeCreated FROM attachment WHERE id = ?;`,
		id,
	)
}
