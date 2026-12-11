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
	MaxDocumentImportBytes     = 24 << 20 // 24 MiB file inside 25 MiB multipart limit
	maxDocumentTagNameLen      = 64
	maxDocumentTitleLen        = 255
	defaultDocumentTitle       = "Untitled Document"
	defaultDocumentListLimit   = 50
	maxDocumentListLimit       = 200
	defaultDocumentSearchLimit = 20
	maxDocumentSearchLimit     = 50
	maxSearchMatchedHeadings   = 5
	// Bounds relatedDocuments per search hit so hub documents can't inflate
	// REST and MCP payloads.
	maxSearchRelatedDocuments = 8
)

var (
	ErrInvalidDocumentKind         = errors.New("document kind must be 'markdown' or 'pdf'")
	ErrInvalidDocumentTitle        = errors.New("document title must be between 1 and 255 characters")
	ErrInvalidDocumentBody         = errors.New("document body must be a valid JSON array")
	ErrDocumentNotMarkdown         = errors.New("operation is only supported for markdown documents")
	ErrUnsupportedDocumentFile     = errors.New("unsupported file type; allowed types are .md, .markdown, and .pdf")
	ErrEmptyDocumentFile           = errors.New("uploaded document file is empty")
	ErrInvalidMarkdownEncoding     = errors.New("markdown file must be valid UTF-8 text")
	ErrDocumentFileTooLarge        = errors.New("document exceeds maximum size of 24 MiB")
	ErrInvalidTagName              = errors.New("tag name must be between 1 and 64 characters")
	ErrInvalidTagColor             = errors.New("tag color is not in the allowed palette")
	ErrInvalidTagIDs               = errors.New("one or more tag IDs do not belong to this project")
	ErrEmptyTagChanges             = errors.New("addTagIds or removeTagIds must not be empty")
	ErrDuplicateDocumentTag        = repos.ErrDuplicateDocumentTag
	ErrDocumentTaskProjectMismatch = repos.ErrDocumentTaskProjectMismatch
	ErrInvalidLinkedFilter         = errors.New("linked filter must be 'all', 'linked', or 'unlinked'")
	ErrInvalidDocumentID           = errors.New("documentId must be a positive integer")
	ErrConflictingMarkdownUpdate   = errors.New("specify either markdown or append_markdown, not both")
	ErrConflictingTagUpdate        = errors.New("specify either tags or add_tags/remove_tags, not both")
	ErrInvalidTaskID               = errors.New("task IDs must be positive integers")
)

type DocumentService struct {
	DocumentRepo     *repos.DocumentRepo
	DocumentLinkRepo *repos.DocumentLinkRepo
	ProjectRepo      *repos.ProjectRepo
	TaskRepo         *repos.TaskRepo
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

// normalizeDocumentTitle trims raw and falls back to fallback when it is empty.
// An empty fallback makes an empty title invalid.
func normalizeDocumentTitle(raw, fallback string) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" {
		title = fallback
	}
	if title == "" || utf8.RuneCountInString(title) > maxDocumentTitleLen {
		return "", ErrInvalidDocumentTitle
	}
	return title, nil
}

// markdownFileName keeps a markdown document's download name in step with its title.
func markdownFileName(title string) string {
	return slugifyDocumentFilename(title, ".md")
}

func titleFromFilename(fileName string) string {
	base := filepath.Base(strings.TrimSpace(fileName))
	ext := filepath.Ext(base)
	title := strings.TrimSpace(strings.TrimSuffix(base, ext))
	if title == "" {
		return defaultDocumentTitle
	}
	if runes := []rune(title); len(runes) > maxDocumentTitleLen {
		title = strings.TrimSpace(string(runes[:maxDocumentTitleLen]))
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

func validateDocumentFilters(filters models.DocumentFilters) error {
	if filters.Kind != "" && filters.Kind != "markdown" && filters.Kind != "pdf" {
		return ErrInvalidDocumentKind
	}
	switch filters.Linked {
	case "", "all", "linked", "unlinked":
	default:
		return ErrInvalidLinkedFilter
	}
	return nil
}

func normalizeFilterTagNames(names []string) []string {
	if len(names) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(names))
	out := make([]string, 0, len(names))
	for _, raw := range names {
		clean := strings.TrimSpace(raw)
		if clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
	}
	return out
}

func normalizeTagNames(names []string) ([]string, error) {
	if len(names) == 0 {
		return []string{}, nil
	}
	if err := checkBulkLimit(len(names)); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(names))
	out := make([]string, 0, len(names))
	for _, raw := range names {
		clean, err := normalizeTagName(raw)
		if err != nil {
			return nil, err
		}
		key := strings.ToLower(clean)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, clean)
	}
	return out, nil
}

// clampLimit maps limit <= 0 to def and caps it at maxLimit.
func clampLimit(limit, def, maxLimit int) int {
	if limit <= 0 {
		return def
	}
	return min(limit, maxLimit)
}

// prepareDocumentFilters verifies the optional project, validates enums, and
// normalizes tag filters shared by listing and search.
func (s *DocumentService) prepareDocumentFilters(filters *models.DocumentFilters) error {
	if filters.ProjectID > 0 {
		if err := s.verifyProjectExists(filters.ProjectID); err != nil {
			return err
		}
	}
	if err := validateDocumentFilters(*filters); err != nil {
		return err
	}
	filters.TagIDs = dedupeInts(filters.TagIDs)
	filters.TagNames = normalizeFilterTagNames(filters.TagNames)
	return nil
}

// ListByProject returns every matching document in a project (no limit).
func (s *DocumentService) ListByProject(projectID int, filters models.DocumentFilters) ([]models.DocumentSummary, error) {
	filters.ProjectID = projectID
	if err := s.prepareDocumentFilters(&filters); err != nil {
		return nil, err
	}
	docs, _, err := s.DocumentRepo.ListAll(filters, 0)
	return docs, err
}

// ListAll returns up to limit matching documents (limit <= 0 means the
// default; capped at the max) plus the total number of matches.
func (s *DocumentService) ListAll(filters models.DocumentFilters, limit int) ([]models.DocumentSummary, int, error) {
	if err := s.prepareDocumentFilters(&filters); err != nil {
		return nil, 0, err
	}
	return s.DocumentRepo.ListAll(filters, clampLimit(limit, defaultDocumentListLimit, maxDocumentListLimit))
}

func (s *DocumentService) Search(opts models.DocumentSearchOptions) ([]models.DocumentSearchResult, error) {
	if err := s.prepareDocumentFilters(&opts.Filters); err != nil {
		return nil, err
	}
	opts.Limit = clampLimit(opts.Limit, defaultDocumentSearchLimit, maxDocumentSearchLimit)
	if strings.TrimSpace(opts.Query) == "" {
		return []models.DocumentSearchResult{}, nil
	}

	rows, terms, err := s.DocumentRepo.Search(opts)
	if err != nil {
		return nil, err
	}
	if len(terms) == 0 {
		terms = []string{strings.TrimSpace(opts.Query)}
	}

	var neighborsByDoc map[int][]models.DocumentGraphNeighborRef
	if len(rows) > 0 && s.DocumentLinkRepo != nil {
		hitIDs := make([]int, len(rows))
		for i, row := range rows {
			hitIDs[i] = row.Document.ID
		}
		// One extra row per hit reveals whether the list was truncated.
		neighborsByDoc, err = s.DocumentLinkRepo.LoadNeighborsForDocuments(hitIDs, opts.Filters.IncludeOutdated, maxSearchRelatedDocuments+1)
		if err != nil {
			return nil, err
		}
	}

	results := make([]models.DocumentSearchResult, len(rows))
	for i, row := range rows {
		matched := []plate.Heading{}
		if row.Document.Kind == "markdown" {
			matched = plate.MatchHeadings(row.Markdown, terms, maxSearchMatchedHeadings)
		}
		related := neighborsByDoc[row.Document.ID]
		if related == nil {
			related = []models.DocumentGraphNeighborRef{}
		}
		truncated := len(related) > maxSearchRelatedDocuments
		if truncated {
			related = related[:maxSearchRelatedDocuments]
		}
		results[i] = models.DocumentSearchResult{
			Document:         row.Document,
			Score:            row.Score,
			Snippet:          row.Snippet,
			MatchedHeadings:  matched,
			RelatedDocuments: related,
			RelatedTruncated: truncated,
		}
	}
	return results, nil
}

func (s *DocumentService) ListByTask(taskID int) ([]models.DocumentSummary, error) {
	if _, err := s.TaskRepo.ProjectIDForTask(taskID); err != nil {
		return nil, err
	}
	return s.DocumentRepo.ListByTask(taskID)
}

// LinkTask links an existing document to a task in the same project.
// Returns the hydrated DocumentSummary and whether a new link row was inserted.
func (s *DocumentService) LinkTask(taskID, docID int) (*models.DocumentSummary, bool, error) {
	if docID <= 0 {
		return nil, false, ErrInvalidDocumentID
	}
	nowTime := time.Now().UTC()
	now := timefmt.Format(&nowTime).(string)
	created, err := s.DocumentRepo.LinkTask(taskID, docID, now)
	if err != nil {
		return nil, false, err
	}
	summary, err := s.DocumentRepo.GetSummaryByID(docID)
	if err != nil {
		return nil, false, err
	}
	return summary, created, nil
}

func (s *DocumentService) UnlinkTask(taskID, docID int) error {
	if docID <= 0 {
		return ErrInvalidDocumentID
	}
	return s.DocumentRepo.UnlinkTask(taskID, docID)
}

func (s *DocumentService) GetByID(id int) (*models.Document, error) {
	return s.DocumentRepo.GetByID(id)
}

// normalizeDocumentContent fills whichever of body (Plate JSON) and markdown
// the caller left empty from the other one.
func normalizeDocumentContent(body, markdown string) (string, string, error) {
	cleanBody := strings.TrimSpace(body)
	if cleanBody == "" {
		if strings.TrimSpace(markdown) == "" {
			return "[]", markdown, nil
		}
		return plate.FromMarkdown(markdown), markdown, nil
	}
	if err := validateDocumentBodyJSON(cleanBody); err != nil {
		return "", "", err
	}
	if markdown == "" && cleanBody != "[]" {
		markdown = plate.ToMarkdown(cleanBody)
	}
	return cleanBody, markdown, nil
}

func (s *DocumentService) Create(projectID int, title, body, markdown string, tagIDs []int) (*models.Document, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	cleanTitle, err := normalizeDocumentTitle(title, defaultDocumentTitle)
	if err != nil {
		return nil, err
	}
	cleanBody, markdown, err := normalizeDocumentContent(body, markdown)
	if err != nil {
		return nil, err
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
			FileName:     markdownFileName(cleanTitle),
			Mime:         "text/markdown",
			FileSize:     len(markdown),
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

func (s *DocumentService) prepareImportedDocument(projectID int, fileName string, data []byte, titleOverride, bodyOverride string, tagIDs []int) (models.Document, []byte, []int, error) {
	if len(data) == 0 {
		return models.Document{}, nil, nil, ErrEmptyDocumentFile
	}
	if len(data) > MaxDocumentImportBytes {
		return models.Document{}, nil, nil, ErrDocumentFileTooLarge
	}

	validTags, err := s.validateProjectTagIDs(projectID, tagIDs)
	if err != nil {
		return models.Document{}, nil, nil, err
	}

	baseName := filepath.Base(strings.TrimSpace(fileName))
	ext := strings.ToLower(filepath.Ext(baseName))
	title, err := normalizeDocumentTitle(titleOverride, titleFromFilename(baseName))
	if err != nil {
		return models.Document{}, nil, nil, err
	}

	nowTime := time.Now().UTC()
	now := timefmt.Format(&nowTime).(string)

	var doc models.Document
	var blob []byte

	switch ext {
	case ".md", ".markdown":
		if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
			return models.Document{}, nil, nil, ErrInvalidMarkdownEncoding
		}
		// Strip UTF-8 BOM if present.
		rawText := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
		cleanBody := strings.TrimSpace(bodyOverride)
		if cleanBody != "" {
			if err := validateDocumentBodyJSON(cleanBody); err != nil {
				return models.Document{}, nil, nil, err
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
				FileSize:     len(rawText),
				IsOutdated:   false,
				TimeCreated:  now,
				TimeModified: now,
			},
			Body:     cleanBody,
			Markdown: rawText,
		}
	case ".pdf":
		if !bytes.HasPrefix(data, []byte("%PDF-")) || http.DetectContentType(data) != "application/pdf" {
			return models.Document{}, nil, nil, ErrUnsupportedDocumentFile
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
		return models.Document{}, nil, nil, ErrUnsupportedDocumentFile
	}

	return doc, blob, validTags, nil
}

func (s *DocumentService) ImportFile(projectID int, fileName string, data []byte, titleOverride, bodyOverride string, tagIDs []int) (*models.Document, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	doc, blob, validTags, err := s.prepareImportedDocument(projectID, fileName, data, titleOverride, bodyOverride, tagIDs)
	if err != nil {
		return nil, err
	}
	id, err := s.DocumentRepo.Create(doc, blob, validTags)
	if err != nil {
		return nil, err
	}
	return s.DocumentRepo.GetByID(id)
}

func (s *DocumentService) ImportFileForTask(taskID int, fileName string, data []byte, titleOverride, bodyOverride string, tagIDs []int) (*models.Document, error) {
	projectID, err := s.TaskRepo.ProjectIDForTask(taskID)
	if err != nil {
		return nil, err
	}
	doc, blob, validTags, err := s.prepareImportedDocument(projectID, fileName, data, titleOverride, bodyOverride, tagIDs)
	if err != nil {
		return nil, err
	}
	id, err := s.DocumentRepo.CreateAndLinkToTask(doc, blob, validTags, taskID)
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

	var cleanTitle, fileName *string
	if title != nil {
		t, err := normalizeDocumentTitle(*title, "")
		if err != nil {
			return nil, err
		}
		cleanTitle = &t
		if meta.Kind == "markdown" {
			name := markdownFileName(t)
			fileName = &name
		}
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

	if err := s.DocumentRepo.UpdateMetadata(id, meta.Project, cleanTitle, fileName, isOutdated, validTags); err != nil {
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

	cleanBody, markdown, err := normalizeDocumentContent(body, markdown)
	if err != nil {
		return nil, err
	}
	if err := s.DocumentRepo.UpdateBody(id, cleanBody, markdown); err != nil {
		return nil, err
	}
	return s.DocumentRepo.GetByID(id)
}

func (s *DocumentService) GetDownload(id int) (*models.DocumentDownload, error) {
	dl, err := s.DocumentRepo.GetDownloadByID(id)
	if err != nil {
		return nil, err
	}
	if dl.Kind == "pdf" {
		dl.Mime = "application/pdf"
		dl.FileName = sanitizeDownloadFilename(dl.FileName, dl.Title, ".pdf")
	} else {
		dl.Mime = "text/markdown; charset=utf-8"
		dl.FileName = sanitizeDownloadFilename(dl.FileName, dl.Title, ".md")
	}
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
	if len(cleanAdd) == 0 && len(cleanRemove) == 0 {
		return models.BulkResult{}, ErrEmptyTagChanges
	}
	return runBulk(ids, func(deduped []int) (int, error) {
		if len(cleanAdd) > 0 {
			if err := s.validateBulkAddTags(deduped, cleanAdd); err != nil {
				return 0, err
			}
		}
		return s.DocumentRepo.BulkUpdateTags(deduped, cleanAdd, cleanRemove)
	})
}

// validateBulkAddTags requires every added tag to belong to the project of
// every existing target document. Tags are project-scoped, so documents
// spanning several projects can never share an added tag.
func (s *DocumentService) validateBulkAddTags(docIDs, tagIDs []int) error {
	projects, err := s.DocumentRepo.ProjectsForDocuments(docIDs)
	if err != nil {
		return err
	}
	switch len(projects) {
	case 0:
		return nil
	case 1:
		_, err := s.validateProjectTagIDs(projects[0], tagIDs)
		return err
	default:
		return ErrInvalidTagIDs
	}
}

// MCPDocumentUpdate captures optional fields for an atomic MCP document update.
type MCPDocumentUpdate struct {
	Title          *string
	Markdown       *string
	AppendMarkdown *string
	Tags           *[]string
	AddTags        []string
	RemoveTags     []string
	IsOutdated     *bool
}

func validateMarkdownText(md string) error {
	if !utf8.ValidString(md) || strings.IndexByte(md, 0) >= 0 {
		return ErrInvalidMarkdownEncoding
	}
	return nil
}

func appendMarkdownText(existing, extra string) string {
	if extra == "" {
		return existing
	}
	if strings.TrimSpace(existing) == "" {
		return extra
	}
	return strings.TrimRight(existing, "\r\n") + "\n\n" + strings.TrimLeft(extra, "\r\n")
}

func (s *DocumentService) ResolveOrCreateTagsByName(projectID int, names []string) ([]int, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	cleanNames, err := normalizeTagNames(names)
	if err != nil {
		return nil, err
	}
	if len(cleanNames) == 0 {
		return []int{}, nil
	}
	return s.DocumentRepo.ResolveOrCreateTagsByName(projectID, cleanNames)
}

func (s *DocumentService) CreateFromMarkdown(projectID int, title, markdown, fileName string, tagNames []string, isOutdated bool, taskIDs []int) (*models.Document, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	cleanTitle, err := normalizeDocumentTitle(title, "")
	if err != nil {
		return nil, err
	}
	if err := validateMarkdownText(markdown); err != nil {
		return nil, err
	}
	cleanTags, err := normalizeTagNames(tagNames)
	if err != nil {
		return nil, err
	}
	if err := checkBulkLimit(len(taskIDs)); err != nil {
		return nil, err
	}
	cleanTaskIDs := dedupeInts(taskIDs)
	for _, tid := range cleanTaskIDs {
		if tid <= 0 {
			return nil, ErrInvalidTaskID
		}
	}

	resolvedFileName := markdownFileName(cleanTitle)
	if strings.TrimSpace(fileName) != "" {
		resolvedFileName = sanitizeDownloadFilename(fileName, cleanTitle, ".md")
	}

	nowTime := time.Now().UTC()
	now := timefmt.Format(&nowTime).(string)
	doc := models.Document{
		DocumentSummary: models.DocumentSummary{
			Project:      projectID,
			Title:        cleanTitle,
			Kind:         "markdown",
			FileName:     resolvedFileName,
			Mime:         "text/markdown",
			FileSize:     len(markdown),
			IsOutdated:   isOutdated,
			TimeCreated:  now,
			TimeModified: now,
		},
		Body:     plate.FromMarkdown(markdown),
		Markdown: markdown,
	}

	id, err := s.DocumentRepo.CreateFromMarkdown(doc, cleanTags, cleanTaskIDs)
	if err != nil {
		return nil, err
	}
	return s.DocumentRepo.GetByID(id)
}

func (s *DocumentService) UpdateFromMCP(docID int, input MCPDocumentUpdate) (*models.Document, error) {
	if docID <= 0 {
		return nil, ErrInvalidDocumentID
	}
	if input.Markdown != nil && input.AppendMarkdown != nil {
		return nil, ErrConflictingMarkdownUpdate
	}
	if input.Tags != nil && (len(input.AddTags) > 0 || len(input.RemoveTags) > 0) {
		return nil, ErrConflictingTagUpdate
	}

	var update repos.DocumentAtomicUpdate
	update.IsOutdated = input.IsOutdated

	if input.Title != nil {
		cleanTitle, err := normalizeDocumentTitle(*input.Title, "")
		if err != nil {
			return nil, err
		}
		update.Title = &cleanTitle
		update.FileNameFn = func(kind string) *string {
			if kind != "markdown" {
				return nil
			}
			fn := markdownFileName(cleanTitle)
			return &fn
		}
	}

	if input.Markdown != nil {
		if err := validateMarkdownText(*input.Markdown); err != nil {
			return nil, err
		}
		md := *input.Markdown
		update.ContentFn = func(kind, existingBody, existingMarkdown string) (string, string, bool, error) {
			if kind != "markdown" {
				return "", "", false, ErrDocumentNotMarkdown
			}
			newBody := plate.FromMarkdown(md)
			if newBody == existingBody && md == existingMarkdown {
				return existingBody, existingMarkdown, false, nil
			}
			return newBody, md, true, nil
		}
	} else if input.AppendMarkdown != nil {
		if err := validateMarkdownText(*input.AppendMarkdown); err != nil {
			return nil, err
		}
		extra := *input.AppendMarkdown
		update.ContentFn = func(kind, existingBody, existingMarkdown string) (string, string, bool, error) {
			if kind != "markdown" {
				return "", "", false, ErrDocumentNotMarkdown
			}
			if extra == "" {
				return existingBody, existingMarkdown, false, nil
			}
			newMD := appendMarkdownText(existingMarkdown, extra)
			newBody := plate.AppendMarkdown(plate.BodyOrMarkdown(existingBody, existingMarkdown), extra)
			return newBody, newMD, true, nil
		}
	}

	if input.Tags != nil {
		cleanTags, err := normalizeTagNames(*input.Tags)
		if err != nil {
			return nil, err
		}
		update.ReplaceTags = &cleanTags
	} else {
		if len(input.AddTags) > 0 {
			cleanAdd, err := normalizeTagNames(input.AddTags)
			if err != nil {
				return nil, err
			}
			update.AddTags = cleanAdd
		}
		if len(input.RemoveTags) > 0 {
			cleanRemove, err := normalizeTagNames(input.RemoveTags)
			if err != nil {
				return nil, err
			}
			update.RemoveTags = cleanRemove
		}
	}

	if err := s.DocumentRepo.UpdateAtomic(docID, update); err != nil {
		return nil, err
	}
	return s.DocumentRepo.GetByID(docID)
}

func (s *DocumentService) ListTagsByProject(projectID int) ([]models.DocumentTag, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	return s.DocumentRepo.ListTagsByProject(projectID)
}

func (s *DocumentService) ListAllTags(projectID int) ([]models.DocumentTag, error) {
	if projectID > 0 {
		return s.ListTagsByProject(projectID)
	}
	return s.DocumentRepo.ListAllTags()
}

func normalizeTagName(name string) (string, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" || utf8.RuneCountInString(cleanName) > maxDocumentTagNameLen {
		return "", ErrInvalidTagName
	}
	return cleanName, nil
}

func normalizeTagColor(color string) (string, error) {
	cleanColor := strings.TrimSpace(color)
	if cleanColor == "" {
		cleanColor = "gray"
	}
	if !models.IsValidStageColor(cleanColor) {
		return "", ErrInvalidTagColor
	}
	return cleanColor, nil
}

func (s *DocumentService) CreateTag(projectID int, name, color string) (*models.DocumentTag, error) {
	if err := s.verifyProjectExists(projectID); err != nil {
		return nil, err
	}
	cleanName, err := normalizeTagName(name)
	if err != nil {
		return nil, err
	}
	cleanColor, err := normalizeTagColor(color)
	if err != nil {
		return nil, err
	}
	return s.DocumentRepo.CreateTag(projectID, cleanName, cleanColor)
}

// UpdateTag changes whichever of name and color is non-nil.
func (s *DocumentService) UpdateTag(tagID int, name, color *string) (*models.DocumentTag, error) {
	if name != nil {
		cleanName, err := normalizeTagName(*name)
		if err != nil {
			return nil, err
		}
		name = &cleanName
	}
	if color != nil {
		cleanColor, err := normalizeTagColor(*color)
		if err != nil {
			return nil, err
		}
		color = &cleanColor
	}
	return s.DocumentRepo.UpdateTag(tagID, name, color)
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
