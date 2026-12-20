package services

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/repos"
	"github.com/waseem-polus/aycorn/server/internal/timefmt"
)

const maxDocumentLinkLabelLen = 120

var (
	ErrInvalidDocumentLinkType       = errors.New("linkType must be one of 'sequence', 'parent_child', 'references', or 'relates_to'")
	ErrManualReferenceLinkNotAllowed = errors.New("'references' links are managed automatically from document content (/document/{id} links and [[Title]] wiki-links); use 'sequence', 'parent_child', or 'relates_to'")
	ErrSelfDocumentLink              = errors.New("cannot link a document to itself")
	ErrDocumentLinkProjectMismatch   = repos.ErrDocumentLinkProjectMismatch
	ErrDocumentLinkCycle             = repos.ErrDocumentLinkCycle
	ErrSequenceLinkAlreadyExists     = repos.ErrSequenceLinkAlreadyExists
	ErrInvalidDocumentLinkLabel      = errors.New("link label must be at most 120 characters")
	ErrInvalidDocumentLinkID         = errors.New("linkId must be a positive integer")
	ErrInvalidLinkTargetID           = errors.New("toDocumentId must be a positive integer")
)

type DocumentLinkService struct {
	DocumentLinkRepo *repos.DocumentLinkRepo
	DocumentRepo     *repos.DocumentRepo
	ProjectRepo      *repos.ProjectRepo
}

func IsValidDocumentLinkType(linkType string) bool {
	switch linkType {
	case models.DocumentLinkSequence,
		models.DocumentLinkParentChild,
		models.DocumentLinkReferences,
		models.DocumentLinkRelatesTo:
		return true
	default:
		return false
	}
}

func normalizeDocumentLinkTypes(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		lt := strings.TrimSpace(entry)
		if lt == "" {
			continue
		}
		if !IsValidDocumentLinkType(lt) {
			return nil, ErrInvalidDocumentLinkType
		}
		if _, ok := seen[lt]; ok {
			continue
		}
		seen[lt] = struct{}{}
		out = append(out, lt)
	}
	return out, nil
}

// CreateLink creates a manual link, or updates the label of an identical
// existing one (created=false). 'references' links are derived from content
// and can't be created by hand.
func (s *DocumentLinkService) CreateLink(fromDocID, toDocID int, linkType, label string) (*models.DocumentLink, bool, error) {
	if fromDocID <= 0 {
		return nil, false, ErrInvalidDocumentID
	}
	if toDocID <= 0 {
		return nil, false, ErrInvalidLinkTargetID
	}
	if fromDocID == toDocID {
		return nil, false, ErrSelfDocumentLink
	}
	cleanType := strings.TrimSpace(linkType)
	if !IsValidDocumentLinkType(cleanType) {
		return nil, false, ErrInvalidDocumentLinkType
	}
	if cleanType == models.DocumentLinkReferences {
		return nil, false, ErrManualReferenceLinkNotAllowed
	}
	cleanLabel := strings.TrimSpace(label)
	if utf8.RuneCountInString(cleanLabel) > maxDocumentLinkLabelLen {
		return nil, false, ErrInvalidDocumentLinkLabel
	}

	nowTime := time.Now().UTC()
	now := timefmt.Format(&nowTime).(string)
	return s.DocumentLinkRepo.CreateLink(fromDocID, toDocID, cleanType, cleanLabel, now)
}

func (s *DocumentLinkService) DeleteLink(linkID int) error {
	if linkID <= 0 {
		return ErrInvalidDocumentLinkID
	}
	return s.DocumentLinkRepo.DeleteLink(linkID)
}

func (s *DocumentLinkService) GetLinks(docID int) (*models.DocumentLinksView, error) {
	if docID <= 0 {
		return nil, ErrInvalidDocumentID
	}
	return s.DocumentLinkRepo.GetLinks(docID)
}

func (s *DocumentLinkService) GetGraph(filters models.DocumentGraphFilters) (*models.DocumentGraph, error) {
	if _, err := s.ProjectRepo.FindOne(filters.ProjectID); err != nil {
		return nil, err
	}
	cleanLinkTypes, err := normalizeDocumentLinkTypes(filters.LinkTypes)
	if err != nil {
		return nil, err
	}
	filters.LinkTypes = cleanLinkTypes
	filters.TagIDs = dedupeInts(filters.TagIDs)
	return s.DocumentLinkRepo.GetGraph(filters)
}

func newBlankMarkdownDocument(title string) (models.Document, error) {
	cleanTitle, err := normalizeDocumentTitle(title, defaultDocumentTitle)
	if err != nil {
		return models.Document{}, err
	}
	nowTime := time.Now().UTC()
	now := timefmt.Format(&nowTime).(string)
	return models.Document{
		DocumentSummary: models.DocumentSummary{
			Title:        cleanTitle,
			Kind:         "markdown",
			FileName:     markdownFileName(cleanTitle),
			Mime:         "text/markdown",
			FileSize:     0,
			IsOutdated:   false,
			TimeCreated:  now,
			TimeModified: now,
		},
		Body:     "[]",
		Markdown: "",
	}, nil
}

func (s *DocumentLinkService) CreateSubDocument(parentDocID int, title string, insertReference bool) (*models.Document, error) {
	if parentDocID <= 0 {
		return nil, ErrInvalidDocumentID
	}
	childDoc, err := newBlankMarkdownDocument(title)
	if err != nil {
		return nil, err
	}
	id, err := s.DocumentLinkRepo.CreateSubDocument(parentDocID, childDoc, insertReference)
	if err != nil {
		return nil, err
	}
	return s.DocumentRepo.GetByID(id)
}

func (s *DocumentLinkService) CreateNextDocument(docID int, title string, insertBetween bool) (*models.Document, error) {
	if docID <= 0 {
		return nil, ErrInvalidDocumentID
	}
	nextDoc, err := newBlankMarkdownDocument(title)
	if err != nil {
		return nil, err
	}
	id, err := s.DocumentLinkRepo.CreateNextDocument(docID, nextDoc, insertBetween)
	if err != nil {
		return nil, err
	}
	return s.DocumentRepo.GetByID(id)
}
