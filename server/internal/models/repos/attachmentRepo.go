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

// SQLite can check a BLOB's length without loading its contents.
const boundedAttachment = `a.size BETWEEN 1 AND ? AND typeof(a.data) = 'blob' AND length(a.data) = a.size`

func (repo *AttachmentRepo) ListTaskMetadata(taskID, maxBytes int) ([]models.Attachment, error) {
	return queryRows(repo.DB, func(s rowScanner, a *models.Attachment) error {
		return s.Scan(&a.ID, &a.Mime, &a.Size)
	}, `SELECT a.id, a.mime, a.size FROM attachment a
		WHERE a.task = ? AND `+boundedAttachment, taskID, maxBytes)
}

// GetWithTaskBody reads the image and the description authorizing its use
// from the same snapshot, even if another request is editing the task.
func (repo *AttachmentRepo) GetWithTaskBody(taskID, id, maxBytes int) (*models.Attachment, string, error) {
	var a models.Attachment
	var body string
	err := repo.DB.QueryRow(`
		SELECT a.id, a.task, a.mime, a.size, a.data, a.timeCreated, COALESCE(t.body, '[]')
		FROM attachment a JOIN task t ON t.id = a.task
		WHERE a.task = ? AND a.id = ? AND `+boundedAttachment, taskID, id, maxBytes).
		Scan(&a.ID, &a.TaskID, &a.Mime, &a.Size, &a.Data, &a.TimeCreated, &body)
	return &a, body, err
}
