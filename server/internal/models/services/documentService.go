package services

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/plate"
	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

const (
	MaxDocumentImportBytes = 24 << 20 // 24 MiB file inside 25 MiB multipart limit
	maxDocumentTagNameLen  = 64
	defaultDocumentTitle   = "Untitled Document"
)

var (
	ErrInvalidDocumentKind     = errors.New("document kind must be 'markdown' or 'pdf'")
	ErrInvalidDocumentTitle    = errors.New("document title cannot be empty")
	ErrInvalidDocumentBody     = errors.New("document body must be a valid JSON array")
	ErrDocumentNotMarkdown     = errors.New("operation is only supported for markdown documents")
	ErrUnsupportedDocumentFile = errors.New("unsupported file type; allowed types are .md, .markdown, and .pdf")
	ErrEmptyDocumentFile       = errors.New("uploaded document file is empty")
	ErrDocumentFileTooLarge    = errors.New("document exceeds maximum size of 24 MiB")
	ErrInvalidTagName          = errors.New("tag name must be between 1 and 64 characters")
	ErrInvalidTagIDs           = errors.New("one or more tag IDs do not belong to this project")
	ErrDuplicateDocumentTag    = repos.ErrDuplicateDocumentTag
)

type DocumentService struct {
	DocumentRepo *repos.DocumentRepo
	ProjectRepo  *repos.ProjectRepo
}

func validateDocumentBodyJSON(body string) error {
	trimmed := strings.TrimSpace(body)
	if !strings.HasPrefix(trimmed, "[") || !json.Valid([]byte(trimmed)) {
		return ErrInvalidDocumentBody
	}
	return nil
}

func slugifyDocumentFilename(title, ext string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "untitled-document"
	}
	if len(slug) > 80 {
		slug = strings.TrimRight(slug[:80], "-")
	}
	return slug + ext
}

func sanitizeDownloadFilename(name, fallbackTitle, ext string) string {
	clean := filepath.Base(strings.TrimSpace(name))
	clean = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' || r == '/' {
			return -1
		}
		return r
	}, clean)
	clean = strings.TrimSpace(clean)
	if clean == "" || clean == "." || clean == ".." {
		return slugifyDocumentFilename(fallbackTitle, ext)
	}
	if !strings.HasSuffix(strings.ToLower(clean), ext) {
		clean += ext
	}
	return clean
}

func titleFromFilename(fileName string) string {
	base := filepath.Base(strings.TrimSpace(fileName))
	ext := filepath.Ext(base)
	title := strings.TrimSpace(strings.TrimSuffix(base, ext))
	if title == "" {
		return defaultDocumentTitle
	}
	return title
}

func (s *DocumentService) verifyProjectExists(projectID int) error {
	_, err := s.ProjectRepo.FindOne(projectID)
	return err
}

func (s *DocumentService) validateProjectTagIDs(projectID int, tagIDs []int) ([]int, error) {
	deduped := dedupeInts(tagIDs)
	if len(deduped) == 0 {
		return nil, nil
	}
	if err := checkBulkLimit(len(deduped)); err != nil {
		return nil, err
	}
	count, err := s.DocumentRepo.CountTagsInProject(projectID, deduped)
	if err != nil {
		return nil, err
	}
	if count != len(deduped) {
		return nil, ErrInvalidTagIDs
	}
	return deduped, nil
}

func (s *DocumentService) ListByProject(projectID int, filters models.DocumentFilters) ([]models.DocumentSummary, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	if filters.Kind != "" && filters.Kind != "markdown" && filters.Kind != "pdf" {
		return nil, ErrInvalidDocumentKind
	}
	filters.TagIDs = dedupeInts(filters.TagIDs)
	return s.DocumentRepo.ListByProject(projectID, filters)
}

func (s *DocumentService) GetByID(id int) (*models.Document, error) {
	return s.DocumentRepo.GetByID(id)
}

func (s *DocumentService) Create(projectID int, title, body, markdown string, tagIDs []int) (*models.Document, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" {
		cleanTitle = defaultDocumentTitle
	}

	cleanBody := strings.TrimSpace(body)
	if cleanBody == "" {
		if strings.TrimSpace(markdown) != "" {
			cleanBody = plate.FromMarkdown(markdown)
		} else {
			cleanBody = "[]"
		}
	} else {
		if err := validateDocumentBodyJSON(cleanBody); err != nil {
			return nil, err
		}
		if markdown == "" && cleanBody != "[]" {
			markdown = plate.ToMarkdown(cleanBody)
		}
	}

	validTags, err := s.validateProjectTagIDs(projectID, tagIDs)
	if err != nil {
		return nil, err
	}

	nowTime := time.Now().UTC()
	now := timefmt.Format(&nowTime).(string)
	doc := models.Document{
		DocumentSummary: models.DocumentSummary{
			Project:      projectID,
			Title:        cleanTitle,
			Kind:         "markdown",
			FileName:     slugifyDocumentFilename(cleanTitle, ".md"),
			Mime:         "text/markdown",
			FileSize:     len([]byte(markdown)),
			IsOutdated:   false,
			TimeCreated:  now,
			TimeModified: now,
		},
		Body:     cleanBody,
		Markdown: markdown,
	}

	id, err := s.DocumentRepo.Create(doc, nil, validTags)
	if err != nil {
		return nil, err
	}
	return s.DocumentRepo.GetByID(id)
}

func (s *DocumentService) ImportFile(projectID int, fileName string, data []byte, titleOverride, bodyOverride string, tagIDs []int) (*models.Document, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, ErrEmptyDocumentFile
	}
	if len(data) > MaxDocumentImportBytes {
		return nil, ErrDocumentFileTooLarge
	}

	validTags, err := s.validateProjectTagIDs(projectID, tagIDs)
	if err != nil {
		return nil, err
	}

	baseName := filepath.Base(strings.TrimSpace(fileName))
	ext := strings.ToLower(filepath.Ext(baseName))
	title := strings.TrimSpace(titleOverride)
	if title == "" {
		title = titleFromFilename(baseName)
	}

	nowTime := time.Now().UTC()
	now := timefmt.Format(&nowTime).(string)

	var doc models.Document
	var blob []byte

	switch ext {
	case ".md", ".markdown":
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return nil, ErrUnsupportedDocumentFile
		}
		// Strip UTF-8 BOM if present.
		rawText := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
		cleanBody := strings.TrimSpace(bodyOverride)
		if cleanBody != "" {
			if err := validateDocumentBodyJSON(cleanBody); err != nil {
				return nil, err
			}
		} else {
			cleanBody = plate.FromMarkdown(rawText)
		}
		doc = models.Document{
			DocumentSummary: models.DocumentSummary{
				Project:      projectID,
				Title:        title,
				Kind:         "markdown",
				FileName:     sanitizeDownloadFilename(baseName, title, ".md"),
				Mime:         "text/markdown",
				FileSize:     len(data),
				IsOutdated:   false,
				TimeCreated:  now,
				TimeModified: now,
			},
			Body:     cleanBody,
			Markdown: rawText,
		}
	case ".pdf":
		if !bytes.HasPrefix(data, []byte("%PDF-")) || http.DetectContentType(data) != "application/pdf" {
			return nil, ErrUnsupportedDocumentFile
		}
		doc = models.Document{
			DocumentSummary: models.DocumentSummary{
				Project:      projectID,
				Title:        title,
				Kind:         "pdf",
				FileName:     sanitizeDownloadFilename(baseName, title, ".pdf"),
				Mime:         "application/pdf",
				FileSize:     len(data),
				IsOutdated:   false,
				TimeCreated:  now,
				TimeModified: now,
			},
			Body:     "[]",
			Markdown: "",
		}
		blob = data
	default:
		return nil, ErrUnsupportedDocumentFile
	}

	id, err := s.DocumentRepo.Create(doc, blob, validTags)
	if err != nil {
		return nil, err
	}
	return s.DocumentRepo.GetByID(id)
}

func (s *DocumentService) UpdateMetadata(id int, title *string, isOutdated *bool, tagIDs *[]int) (*models.Document, error) {
	meta, err := s.DocumentRepo.GetMetaByID(id)
	if err != nil {
		return nil, err
	}

	var cleanTitle *string
	if title != nil {
		t := strings.TrimSpace(*title)
		if t == "" {
			return nil, ErrInvalidDocumentTitle
		}
		cleanTitle = &t
	}

	var validTags *[]int
	if tagIDs != nil {
		checked, err := s.validateProjectTagIDs(meta.Project, *tagIDs)
		if err != nil {
			return nil, err
		}
		if checked == nil {
			checked = []int{}
		}
		validTags = &checked
	}

	if err := s.DocumentRepo.UpdateMetadata(id, meta.Project, cleanTitle, isOutdated, validTags); err != nil {
		return nil, err
	}
	return s.DocumentRepo.GetByID(id)
}

func (s *DocumentService) UpdateBody(id int, body, markdown string) (*models.Document, error) {
	meta, err := s.DocumentRepo.GetMetaByID(id)
	if err != nil {
		return nil, err
	}
	if meta.Kind != "markdown" {
		return nil, ErrDocumentNotMarkdown
	}

	cleanBody := strings.TrimSpace(body)
	if cleanBody == "" {
		if strings.TrimSpace(markdown) != "" {
			cleanBody = plate.FromMarkdown(markdown)
		} else {
			cleanBody = "[]"
		}
	} else {
		if err := validateDocumentBodyJSON(cleanBody); err != nil {
			return nil, err
		}
		if markdown == "" && cleanBody != "[]" {
			markdown = plate.ToMarkdown(cleanBody)
		}
	}

	if err := s.DocumentRepo.UpdateBody(id, cleanBody, markdown, len([]byte(markdown))); err != nil {
		return nil, err
	}
	return s.DocumentRepo.GetByID(id)
}

func (s *DocumentService) GetDownload(id int) (*models.DocumentDownload, error) {
	meta, err := s.DocumentRepo.GetMetaByID(id)
	if err != nil {
		return nil, err
	}
	dl, err := s.DocumentRepo.GetDownloadByID(id)
	if err != nil {
		return nil, err
	}
	ext := ".md"
	if meta.Kind == "pdf" {
		ext = ".pdf"
	}
	dl.FileName = sanitizeDownloadFilename(dl.FileName, meta.Title, ext)
	return dl, nil
}

func (s *DocumentService) Delete(id int) error {
	return s.DocumentRepo.Delete(id)
}

func (s *DocumentService) BulkDelete(ids []int) (models.BulkResult, error) {
	return runBulk(ids, s.DocumentRepo.BulkDelete)
}

func (s *DocumentService) BulkSetOutdated(ids []int, isOutdated bool) (models.BulkResult, error) {
	return runBulk(ids, func(deduped []int) (int, error) {
		return s.DocumentRepo.BulkSetOutdated(deduped, isOutdated)
	})
}

func (s *DocumentService) BulkUpdateTags(ids, addTagIDs, removeTagIDs []int) (models.BulkResult, error) {
	if err := checkBulkLimit(len(addTagIDs)); err != nil {
		return models.BulkResult{}, err
	}
	if err := checkBulkLimit(len(removeTagIDs)); err != nil {
		return models.BulkResult{}, err
	}
	cleanAdd := dedupeInts(addTagIDs)
	cleanRemove := dedupeInts(removeTagIDs)
	return runBulk(ids, func(deduped []int) (int, error) {
		return s.DocumentRepo.BulkUpdateTags(deduped, cleanAdd, cleanRemove)
	})
}

func (s *DocumentService) ListTagsByProject(projectID int) ([]models.DocumentTag, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	return s.DocumentRepo.ListTagsByProject(projectID)
}

func normalizeTagNameAndColor(name, color string) (string, string, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" || utf8.RuneCountInString(cleanName) > maxDocumentTagNameLen {
		return "", "", ErrInvalidTagName
	}
	cleanColor := strings.TrimSpace(color)
	if cleanColor == "" {
		cleanColor = "gray"
	}
	if !models.IsValidStageColor(cleanColor) {
		return "", "", ErrInvalidStageColor
	}
	return cleanName, cleanColor, nil
}

func (s *DocumentService) CreateTag(projectID int, name, color string) (*models.DocumentTag, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	cleanName, cleanColor, err := normalizeTagNameAndColor(name, color)
	if err != nil {
		return nil, err
	}
	return s.DocumentRepo.CreateTag(projectID, cleanName, cleanColor)
}

func (s *DocumentService) UpdateTag(tagID int, name, color string) (*models.DocumentTag, error) {
	cleanName, cleanColor, err := normalizeTagNameAndColor(name, color)
	if err != nil {
		return nil, err
	}
	return s.DocumentRepo.UpdateTag(tagID, cleanName, cleanColor)
}

func (s *DocumentService) DeleteTag(tagID int) error {
	return s.DocumentRepo.DeleteTag(tagID)
}

func (s *DocumentService) CreateAttachment(docID int, data []byte) (*models.DocumentAttachment, error) {
	mime, err := validateImageAttachment(data)
	if err != nil {
		return nil, err
	}

	meta, err := s.DocumentRepo.GetMetaByID(docID)
	if err != nil {
		return nil, err
	}
	if meta.Kind != "markdown" {
		return nil, ErrDocumentNotMarkdown
	}

	nowTime := time.Now().UTC()
	now := timefmt.Format(&nowTime).(string)
	id, err := s.DocumentRepo.CreateAttachment(docID, mime, data, now)
	if err != nil {
		return nil, err
	}
	return &models.DocumentAttachment{
		ID:          id,
		DocumentID:  docID,
		Mime:        mime,
		Size:        len(data),
		TimeCreated: now,
	}, nil
}

func (s *DocumentService) GetAttachment(id int) (*models.DocumentAttachment, error) {
	return s.DocumentRepo.GetAttachmentByID(id)
}
