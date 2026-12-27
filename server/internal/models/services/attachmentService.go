package services

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/plate"
	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

const MaxAttachmentBytes = 10 << 20 // 10 MiB

var (
	ErrEmptyAttachment           = errors.New("attachment file is empty")
	ErrAttachmentTooLarge        = errors.New("attachment exceeds maximum size of 10 MiB")
	ErrUnsupportedAttachmentType = errors.New("unsupported image type; allowed types are PNG, JPEG, GIF, and WebP")
)

var allowedAttachmentMimes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
	"image/webp": true,
}

type AttachmentService struct {
	AttachmentRepo *repos.AttachmentRepo
	TaskRepo       *repos.TaskRepo
}

func validateImageAttachment(data []byte) (string, error) {
	if len(data) == 0 {
		return "", ErrEmptyAttachment
	}
	if len(data) > MaxAttachmentBytes {
		return "", ErrAttachmentTooLarge
	}

	mime := http.DetectContentType(data)
	if !allowedAttachmentMimes[mime] {
		return "", ErrUnsupportedAttachmentType
	}
	return mime, nil
}

func (s *AttachmentService) Create(taskID int, data []byte) (*models.Attachment, error) {
	mime, err := validateImageAttachment(data)
	if err != nil {
		return nil, err
	}

	if _, err := s.TaskRepo.FindOne(int64(taskID)); err != nil {
		return nil, err
	}

	nowTime := time.Now().UTC()
	now := timefmt.Format(&nowTime).(string)
	id, err := s.AttachmentRepo.Create(taskID, mime, data, now)
	if err != nil {
		return nil, err
	}

	return &models.Attachment{
		ID:          id,
		TaskID:      taskID,
		Mime:        mime,
		Size:        len(data),
		TimeCreated: now,
	}, nil
}

func (s *AttachmentService) Get(id int) (*models.Attachment, error) {
	return s.AttachmentRepo.GetByID(id)
}

// ListBodyImages intersects the saved description with this task's uploads.
// Uploads may precede the first save or outlive a removed image.
func (s *AttachmentService) ListBodyImages(taskID int, body plate.Body) ([]models.Attachment, error) {
	ids := body.TaskAttachmentIDs()
	if len(ids) == 0 {
		return []models.Attachment{}, nil
	}
	metadata, err := s.AttachmentRepo.ListTaskMetadata(taskID, MaxAttachmentBytes)
	if err != nil {
		return nil, err
	}
	byID := make(map[int]models.Attachment, len(metadata))
	for _, a := range metadata {
		if allowedAttachmentMimes[a.Mime] {
			byID[a.ID] = a
		}
	}
	images := []models.Attachment{}
	for _, id := range ids {
		if a, ok := byID[id]; ok {
			images = append(images, a)
		}
	}
	return images, nil
}

func (s *AttachmentService) GetBodyImage(taskID, id int) (*models.Attachment, error) {
	a, body, err := s.AttachmentRepo.GetWithTaskBody(taskID, id, MaxAttachmentBytes)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(plate.ParseBody(body).TaskAttachmentIDs(), id) {
		return nil, sql.ErrNoRows
	}
	mime, err := validateImageAttachment(a.Data)
	if err != nil || mime != a.Mime {
		return nil, sql.ErrNoRows
	}
	return a, nil
}
