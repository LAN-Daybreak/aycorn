package services

import (
	"errors"
	"net/http"
	"time"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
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
