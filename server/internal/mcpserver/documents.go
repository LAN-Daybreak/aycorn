package mcpserver

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	"github.com/waseem-polus/aycorn/server/internal/plate"
)

const (
	defaultListDocumentsLimit   = 50
	maxListDocumentsLimit       = 200
	defaultSearchDocumentsLimit = services.DefaultDocumentSearchLimit
	maxSearchDocumentsLimit     = services.MaxDocumentSearchLimit

	outdatedDocumentWarning = "WARNING: This document has been marked OUTDATED. Treat its contents as potentially stale and verify against current code or up-to-date documents before relying on it."
)

type documentTagDTO struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type projectDocumentTagDTO struct {
	ID        int    `json:"id"`
	ProjectID int    `json:"project_id"`
	Name      string `json:"name"`
	Color     string `json:"color"`
}

type documentLinkedTaskDTO struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type documentHeadingDTO struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	Slug  string `json:"slug"`
}

type documentSummaryDTO struct {
	ID              int                     `json:"id"`
	ProjectID       int                     `json:"project_id"`
	Title           string                  `json:"title"`
	Kind            string                  `json:"kind"`
	FileName        string                  `json:"file_name"`
	Mime            string                  `json:"mime"`
	FileSize        int                     `json:"file_size"`
	IsOutdated      bool                    `json:"is_outdated"`
	OutdatedWarning string                  `json:"outdated_warning,omitempty"`
	Tags            []documentTagDTO        `json:"tags"`
	LinkedTasks     []documentLinkedTaskDTO `json:"linked_tasks"`
	TimeCreated     string                  `json:"time_created"`
	TimeModified    string                  `json:"time_modified"`
}

type taskLinkedDocumentDTO struct {
	ID         int              `json:"id"`
	Title      string           `json:"title"`
	Kind       string           `json:"kind"`
	IsOutdated bool             `json:"is_outdated"`
	Tags       []documentTagDTO `json:"tags"`
}

func toDocumentTagDTOs(tags []models.DocumentTag) []documentTagDTO {
	out := make([]documentTagDTO, 0, len(tags))
	for _, t := range tags {
		out = append(out, documentTagDTO{
			ID:    t.ID,
			Name:  t.Name,
			Color: t.Color,
		})
	}
	return out
}

func toDocumentSummaryDTO(d models.DocumentSummary) documentSummaryDTO {
	linked := make([]documentLinkedTaskDTO, 0, len(d.LinkedTasks))
	for _, lt := range d.LinkedTasks {
		linked = append(linked, documentLinkedTaskDTO{
			ID:   lt.ID,
			Name: lt.Name,
		})
	}
	dto := documentSummaryDTO{
		ID:           d.ID,
		ProjectID:    d.Project,
		Title:        d.Title,
		Kind:         d.Kind,
		FileName:     d.FileName,
		Mime:         d.Mime,
		FileSize:     d.FileSize,
		IsOutdated:   d.IsOutdated,
		Tags:         toDocumentTagDTOs(d.Tags),
		LinkedTasks:  linked,
		TimeCreated:  d.TimeCreated,
		TimeModified: d.TimeModified,
	}
	if d.IsOutdated {
		dto.OutdatedWarning = outdatedDocumentWarning
	}
	return dto
}

func toHeadingDTOs(headings []plate.Heading) []documentHeadingDTO {
	out := make([]documentHeadingDTO, 0, len(headings))
	for _, h := range headings {
		out = append(out, documentHeadingDTO{
			Level: h.Level,
			Text:  h.Text,
			Slug:  h.Slug,
		})
	}
	return out
}

func toModelHeadingDTOs(headings []models.DocumentHeading) []documentHeadingDTO {
	out := make([]documentHeadingDTO, 0, len(headings))
	for _, h := range headings {
		out = append(out, documentHeadingDTO{
			Level: h.Level,
			Text:  h.Text,
			Slug:  h.Slug,
		})
	}
	return out
}

func registerDocumentTools(s *mcp.Server, deps Deps) {
	if deps.DocumentService == nil {
		return
	}

	type listDocumentsIn struct {
		ProjectID       int      `json:"project_id,omitempty" jsonschema:"Optional project ID filter"`
		Search          string   `json:"search,omitempty" jsonschema:"Optional substring search on title, file name, or markdown"`
		Tags            []string `json:"tags,omitempty" jsonschema:"Optional tag names (case-insensitive) to filter by"`
		Kind            string   `json:"kind,omitempty" jsonschema:"Optional document kind filter: 'markdown' or 'pdf'"`
		LinkedTaskID    int      `json:"linked_task_id,omitempty" jsonschema:"Optional task ID to list only documents linked to that task"`
		Linked          string   `json:"linked,omitempty" jsonschema:"Optional link filter: 'all', 'linked', or 'unlinked'"`
		IncludeOutdated bool     `json:"include_outdated,omitempty" jsonschema:"Include documents marked outdated (default false)"`
		Limit           int      `json:"limit,omitempty" jsonschema:"Max documents to return (default 50, max 200)"`
	}
	type listDocumentsOut struct {
		Total     int                  `json:"total"`
		Documents []documentSummaryDTO `json:"documents"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_documents",
		Description: "List project documents with optional filters. Outdated documents are excluded by default unless include_outdated=true.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in listDocumentsIn) (*mcp.CallToolResult, listDocumentsOut, error) {
		if in.ProjectID < 0 {
			return nil, listDocumentsOut{}, errors.New("project_id must be a positive integer")
		}
		if in.LinkedTaskID < 0 {
			return nil, listDocumentsOut{}, errors.New("linked_task_id must be a positive integer")
		}
		if in.Limit < 0 {
			return nil, listDocumentsOut{}, errors.New("limit must be a positive integer")
		}
		limit := in.Limit
		if limit == 0 {
			limit = defaultListDocumentsLimit
		}
		if limit > maxListDocumentsLimit {
			limit = maxListDocumentsLimit
		}

		docs, err := deps.DocumentService.ListAll(models.DocumentFilters{
			ProjectID:       in.ProjectID,
			Search:          strings.TrimSpace(in.Search),
			TagNames:        in.Tags,
			Kind:            strings.TrimSpace(in.Kind),
			IncludeOutdated: in.IncludeOutdated,
			Linked:          strings.TrimSpace(in.Linked),
			TaskID:          in.LinkedTaskID,
		}, limit)
		if errors.Is(err, sql.ErrNoRows) && in.ProjectID > 0 {
			return nil, listDocumentsOut{}, fmt.Errorf("project %d not found", in.ProjectID)
		}
		if err != nil {
			return nil, listDocumentsOut{}, friendlyToolError(err)
		}

		out := make([]documentSummaryDTO, 0, len(docs))
		for _, d := range docs {
			out = append(out, toDocumentSummaryDTO(d))
		}
		return nil, listDocumentsOut{Total: len(out), Documents: out}, nil
	})

	type getDocumentIn struct {
		DocumentID  int    `json:"document_id" jsonschema:"Document ID to retrieve"`
		SectionSlug string `json:"section_slug,omitempty" jsonschema:"Optional heading slug (from headings TOC) to return only that section's Markdown"`
	}
	type getDocumentOut struct {
		documentSummaryDTO
		Markdown    string               `json:"markdown"`
		SectionSlug string               `json:"section_slug,omitempty"`
		Notice      string               `json:"notice,omitempty"`
		Headings    []documentHeadingDTO `json:"headings"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_document",
		Description: "Get full metadata, headings table of contents, and Markdown content (or a single section by section_slug) for a document. Includes a prominent outdated_warning and system notice if the document is marked outdated.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in getDocumentIn) (*mcp.CallToolResult, getDocumentOut, error) {
		if in.DocumentID <= 0 {
			return nil, getDocumentOut{}, errors.New("document_id must be a positive integer")
		}
		doc, err := deps.DocumentService.GetByID(in.DocumentID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, getDocumentOut{}, fmt.Errorf("document %d not found", in.DocumentID)
		}
		if err != nil {
			return nil, getDocumentOut{}, friendlyToolError(err)
		}

		out := getDocumentOut{
			documentSummaryDTO: toDocumentSummaryDTO(doc.DocumentSummary),
			Headings:           []documentHeadingDTO{},
		}

		reqSlug := strings.TrimPrefix(strings.TrimSpace(in.SectionSlug), "#")
		if doc.Kind == "pdf" {
			if reqSlug != "" {
				return nil, getDocumentOut{}, errors.New("section_slug is only supported for markdown documents")
			}
			out.Notice = fmt.Sprintf(
				"This document is a binary PDF file (%s, %s, %d bytes) and cannot be read as Markdown.",
				doc.FileName, doc.Mime, doc.FileSize,
			)
		} else {
			headings := plate.ExtractHeadings(doc.Markdown)
			out.Headings = toHeadingDTOs(headings)
			if reqSlug != "" {
				sec, ok := plate.ExtractSection(doc.Markdown, reqSlug)
				if !ok {
					available := make([]string, 0, len(headings))
					for _, h := range headings {
						available = append(available, h.Slug)
					}
					if len(available) == 0 {
						return nil, getDocumentOut{}, fmt.Errorf("section_slug %q not found: document has no headings", reqSlug)
					}
					return nil, getDocumentOut{}, fmt.Errorf("section_slug %q not found; available slugs: %s", reqSlug, strings.Join(available, ", "))
				}
				out.Markdown = sec
				out.SectionSlug = strings.ToLower(reqSlug)
			} else {
				out.Markdown = doc.Markdown
			}
		}

		if doc.IsOutdated {
			rawJSON, err := json.Marshal(out)
			if err == nil {
				return &mcp.CallToolResult{
					Content: []mcp.Content{
						&mcp.TextContent{Text: "[SYSTEM NOTICE] " + outdatedDocumentWarning},
						&mcp.TextContent{Text: string(rawJSON)},
					},
				}, out, nil
			}
		}
		return nil, out, nil
	})

	type searchDocumentsIn struct {
		Query           string   `json:"query" jsonschema:"Full-text search query (ranked by BM25 across title, file name, and Markdown content)"`
		ProjectID       int      `json:"project_id,omitempty" jsonschema:"Optional project ID filter"`
		Tags            []string `json:"tags,omitempty" jsonschema:"Optional tag names (case-insensitive) to filter by"`
		Kind            string   `json:"kind,omitempty" jsonschema:"Optional document kind filter: 'markdown' or 'pdf'"`
		IncludeOutdated bool     `json:"include_outdated,omitempty" jsonschema:"Include documents marked outdated (default false)"`
		Limit           int      `json:"limit,omitempty" jsonschema:"Max results to return (default 20, max 50)"`
	}
	type documentSearchResultDTO struct {
		Document        documentSummaryDTO   `json:"document"`
		Score           float64              `json:"score"`
		Snippet         string               `json:"snippet"`
		MatchedHeadings []documentHeadingDTO `json:"matched_headings"`
		OutdatedWarning string               `json:"outdated_warning,omitempty"`
	}
	type searchDocumentsOut struct {
		Total   int                       `json:"total"`
		Results []documentSearchResultDTO `json:"results"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_documents",
		Description: "Full-text BM25 search across project documents returning ranked snippets and matched heading slugs. Excludes outdated documents by default unless include_outdated=true.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in searchDocumentsIn) (*mcp.CallToolResult, searchDocumentsOut, error) {
		query := strings.TrimSpace(in.Query)
		if query == "" {
			return nil, searchDocumentsOut{}, errors.New("query is required")
		}
		if in.ProjectID < 0 {
			return nil, searchDocumentsOut{}, errors.New("project_id must be a positive integer")
		}
		if in.Limit < 0 {
			return nil, searchDocumentsOut{}, errors.New("limit must be a positive integer")
		}
		limit := in.Limit
		if limit == 0 {
			limit = defaultSearchDocumentsLimit
		}
		if limit > maxSearchDocumentsLimit {
			limit = maxSearchDocumentsLimit
		}

		results, err := deps.DocumentService.Search(models.DocumentSearchOptions{
			Query:           query,
			ProjectID:       in.ProjectID,
			TagNames:        in.Tags,
			Kind:            strings.TrimSpace(in.Kind),
			IncludeOutdated: in.IncludeOutdated,
			Limit:           limit,
		})
		if errors.Is(err, sql.ErrNoRows) && in.ProjectID > 0 {
			return nil, searchDocumentsOut{}, fmt.Errorf("project %d not found", in.ProjectID)
		}
		if err != nil {
			return nil, searchDocumentsOut{}, friendlyToolError(err)
		}

		out := make([]documentSearchResultDTO, 0, len(results))
		for _, r := range results {
			summary := toDocumentSummaryDTO(r.Document)
			item := documentSearchResultDTO{
				Document:        summary,
				Score:           r.Score,
				Snippet:         r.Snippet,
				MatchedHeadings: toModelHeadingDTOs(r.MatchedHeadings),
			}
			if r.Document.IsOutdated {
				item.OutdatedWarning = outdatedDocumentWarning
			}
			out = append(out, item)
		}
		return nil, searchDocumentsOut{Total: len(out), Results: out}, nil
	})

	type documentWithHeadingsOut struct {
		documentSummaryDTO
		Headings []documentHeadingDTO `json:"headings"`
	}

	type createDocumentIn struct {
		ProjectID  int      `json:"project_id" jsonschema:"Project ID where the document will be created"`
		Title      string   `json:"title" jsonschema:"Document title"`
		Markdown   string   `json:"markdown,omitempty" jsonschema:"Optional Markdown content (converted to Plate.js format automatically)"`
		FileName   string   `json:"file_name,omitempty" jsonschema:"Optional download file name (defaults to slugified title .md)"`
		Tags       []string `json:"tags,omitempty" jsonschema:"Optional tag names; missing project tags are created automatically"`
		IsOutdated bool     `json:"is_outdated,omitempty" jsonschema:"Optional flag marking the document as outdated (default false)"`
		TaskIDs    []int    `json:"task_ids,omitempty" jsonschema:"Optional task IDs in the same project to link immediately"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_document",
		Description: "Create a new Markdown document in a project, auto-creating any missing tags by name and optionally linking tasks in the same project atomically.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in createDocumentIn) (*mcp.CallToolResult, documentWithHeadingsOut, error) {
		if in.ProjectID <= 0 {
			return nil, documentWithHeadingsOut{}, errors.New("project_id must be a positive integer")
		}
		if strings.TrimSpace(in.Title) == "" {
			return nil, documentWithHeadingsOut{}, errors.New("title is required")
		}

		doc, err := deps.DocumentService.CreateFromMarkdown(
			in.ProjectID,
			in.Title,
			in.Markdown,
			in.FileName,
			in.Tags,
			in.IsOutdated,
			in.TaskIDs,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, documentWithHeadingsOut{}, errors.New("project or one of the referenced task_ids was not found")
		}
		if err != nil {
			return nil, documentWithHeadingsOut{}, friendlyToolError(err)
		}

		return nil, documentWithHeadingsOut{
			documentSummaryDTO: toDocumentSummaryDTO(doc.DocumentSummary),
			Headings:           toHeadingDTOs(plate.ExtractHeadings(doc.Markdown)),
		}, nil
	})

	type updateDocumentIn struct {
		DocumentID     int       `json:"document_id" jsonschema:"Document ID to update"`
		Title          *string   `json:"title,omitempty" jsonschema:"Optional new document title"`
		Markdown       *string   `json:"markdown,omitempty" jsonschema:"Replace full Markdown content (mutually exclusive with append_markdown; markdown documents only)"`
		AppendMarkdown *string   `json:"append_markdown,omitempty" jsonschema:"Append Markdown to the end of the document (mutually exclusive with markdown; markdown documents only)"`
		Tags           *[]string `json:"tags,omitempty" jsonschema:"Replace all document tags with these tag names (pass [] to clear; mutually exclusive with add_tags/remove_tags)"`
		AddTags        []string  `json:"add_tags,omitempty" jsonschema:"Add tag names to the document (auto-creates missing project tags)"`
		RemoveTags     []string  `json:"remove_tags,omitempty" jsonschema:"Remove tag names from the document"`
		IsOutdated     *bool     `json:"is_outdated,omitempty" jsonschema:"Set or clear the document's outdated status"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_document",
		Description: "Atomically update a document's title, Markdown content (replace or append), tags, or outdated flag. Markdown edits are rejected on PDF documents.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in updateDocumentIn) (*mcp.CallToolResult, documentWithHeadingsOut, error) {
		if in.DocumentID <= 0 {
			return nil, documentWithHeadingsOut{}, errors.New("document_id must be a positive integer")
		}
		doc, err := deps.DocumentService.UpdateFromMCP(in.DocumentID, services.MCPDocumentUpdate{
			Title:          in.Title,
			Markdown:       in.Markdown,
			AppendMarkdown: in.AppendMarkdown,
			Tags:           in.Tags,
			AddTags:        in.AddTags,
			RemoveTags:     in.RemoveTags,
			IsOutdated:     in.IsOutdated,
		})
		if errors.Is(err, sql.ErrNoRows) {
			return nil, documentWithHeadingsOut{}, fmt.Errorf("document %d not found", in.DocumentID)
		}
		if err != nil {
			return nil, documentWithHeadingsOut{}, friendlyToolError(err)
		}

		headings := []documentHeadingDTO{}
		if doc.Kind == "markdown" {
			headings = toHeadingDTOs(plate.ExtractHeadings(doc.Markdown))
		}
		return nil, documentWithHeadingsOut{
			documentSummaryDTO: toDocumentSummaryDTO(doc.DocumentSummary),
			Headings:           headings,
		}, nil
	})

	type deleteDocumentIn struct {
		DocumentID int `json:"document_id" jsonschema:"Document ID to permanently delete"`
	}
	type deleteDocumentOut struct {
		Deleted    bool `json:"deleted"`
		DocumentID int  `json:"document_id"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_document",
		Description: "Permanently delete a document by ID.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in deleteDocumentIn) (*mcp.CallToolResult, deleteDocumentOut, error) {
		if in.DocumentID <= 0 {
			return nil, deleteDocumentOut{}, errors.New("document_id must be a positive integer")
		}
		if err := deps.DocumentService.Delete(in.DocumentID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, deleteDocumentOut{}, fmt.Errorf("document %d not found", in.DocumentID)
			}
			return nil, deleteDocumentOut{}, friendlyToolError(err)
		}
		return nil, deleteDocumentOut{Deleted: true, DocumentID: in.DocumentID}, nil
	})

	type linkDocumentIn struct {
		DocumentID int `json:"document_id" jsonschema:"Document ID to link"`
		TaskID     int `json:"task_id" jsonschema:"Task ID in the same project"`
	}
	type linkDocumentOut struct {
		Linked     bool               `json:"linked"`
		Created    bool               `json:"created"`
		DocumentID int                `json:"document_id"`
		TaskID     int                `json:"task_id"`
		Document   documentSummaryDTO `json:"document"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "link_document_to_task",
		Description: "Link an existing document to a task in the same project (idempotent).",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in linkDocumentIn) (*mcp.CallToolResult, linkDocumentOut, error) {
		if in.DocumentID <= 0 || in.TaskID <= 0 {
			return nil, linkDocumentOut{}, errors.New("document_id and task_id must be positive integers")
		}
		summary, created, err := deps.DocumentService.LinkTask(in.TaskID, in.DocumentID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, linkDocumentOut{}, fmt.Errorf("document %d or task %d not found", in.DocumentID, in.TaskID)
		}
		if err != nil {
			return nil, linkDocumentOut{}, friendlyToolError(err)
		}
		return nil, linkDocumentOut{
			Linked:     true,
			Created:    created,
			DocumentID: in.DocumentID,
			TaskID:     in.TaskID,
			Document:   toDocumentSummaryDTO(*summary),
		}, nil
	})

	type unlinkDocumentIn struct {
		DocumentID int `json:"document_id" jsonschema:"Document ID to unlink"`
		TaskID     int `json:"task_id" jsonschema:"Task ID to unlink from"`
	}
	type unlinkDocumentOut struct {
		Unlinked   bool `json:"unlinked"`
		DocumentID int  `json:"document_id"`
		TaskID     int  `json:"task_id"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "unlink_document_from_task",
		Description: "Remove an existing link between a document and a task.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in unlinkDocumentIn) (*mcp.CallToolResult, unlinkDocumentOut, error) {
		if in.DocumentID <= 0 || in.TaskID <= 0 {
			return nil, unlinkDocumentOut{}, errors.New("document_id and task_id must be positive integers")
		}
		if err := deps.DocumentService.UnlinkTask(in.TaskID, in.DocumentID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, unlinkDocumentOut{}, fmt.Errorf("link between document %d and task %d not found", in.DocumentID, in.TaskID)
			}
			return nil, unlinkDocumentOut{}, friendlyToolError(err)
		}
		return nil, unlinkDocumentOut{
			Unlinked:   true,
			DocumentID: in.DocumentID,
			TaskID:     in.TaskID,
		}, nil
	})

	type listDocumentTagsIn struct {
		ProjectID int `json:"project_id,omitempty" jsonschema:"Optional project ID filter; omit to list tags across all projects"`
	}
	type listDocumentTagsOut struct {
		Tags []projectDocumentTagDTO `json:"tags"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_document_tags",
		Description: "List document tags for a specific project or across all projects.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in listDocumentTagsIn) (*mcp.CallToolResult, listDocumentTagsOut, error) {
		if in.ProjectID < 0 {
			return nil, listDocumentTagsOut{}, errors.New("project_id must be a positive integer")
		}
		tags, err := deps.DocumentService.ListAllTags(in.ProjectID)
		if errors.Is(err, sql.ErrNoRows) && in.ProjectID > 0 {
			return nil, listDocumentTagsOut{}, fmt.Errorf("project %d not found", in.ProjectID)
		}
		if err != nil {
			return nil, listDocumentTagsOut{}, friendlyToolError(err)
		}
		out := make([]projectDocumentTagDTO, 0, len(tags))
		for _, t := range tags {
			out = append(out, projectDocumentTagDTO{
				ID:        t.ID,
				ProjectID: t.Project,
				Name:      t.Name,
				Color:     t.Color,
			})
		}
		return nil, listDocumentTagsOut{Tags: out}, nil
	})
}
