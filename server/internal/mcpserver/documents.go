package mcpserver

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/waseem-polus/aycorn/server/internal/models"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
	"github.com/waseem-polus/aycorn/server/internal/plate"
)

const outdatedDocumentWarning = "WARNING: This document has been marked OUTDATED. Treat its contents as potentially stale and verify against current code or up-to-date documents before relying on it."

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

type documentCompactLinkRefDTO struct {
	DocumentID int    `json:"document_id"`
	Title      string `json:"title"`
	IsOutdated bool   `json:"is_outdated"`
}

type documentLinksCompactDTO struct {
	Previous       []documentCompactLinkRefDTO `json:"previous"`
	Next           []documentCompactLinkRefDTO `json:"next"`
	Parents        []documentCompactLinkRefDTO `json:"parents"`
	SubDocuments   []documentCompactLinkRefDTO `json:"sub_documents"`
	BacklinksCount int                         `json:"backlinks_count"`
}

type documentLinkDTO struct {
	ID             int    `json:"id"`
	FromDocumentID int    `json:"from_document_id"`
	ToDocumentID   int    `json:"to_document_id"`
	LinkType       string `json:"link_type"`
	Label          string `json:"label"`
	TimeCreated    string `json:"time_created"`
}

type documentLinkNeighborDTO struct {
	LinkID     int              `json:"link_id"`
	DocumentID int              `json:"document_id"`
	Title      string           `json:"title"`
	Kind       string           `json:"kind"`
	IsOutdated bool             `json:"is_outdated"`
	LinkType   string           `json:"link_type"`
	Label      string           `json:"label"`
	Tags       []documentTagDTO `json:"tags"`
}

type documentGraphNodeDTO struct {
	ID          int                     `json:"id"`
	Title       string                  `json:"title"`
	Kind        string                  `json:"kind"`
	IsOutdated  bool                    `json:"is_outdated"`
	Tags        []documentTagDTO        `json:"tags"`
	LinkedTasks []documentLinkedTaskDTO `json:"linked_tasks"`
	InDegree    int                     `json:"in_degree"`
	OutDegree   int                     `json:"out_degree"`
}

type documentGraphEdgeDTO struct {
	ID             int    `json:"id"`
	FromDocumentID int    `json:"from_document_id"`
	ToDocumentID   int    `json:"to_document_id"`
	LinkType       string `json:"link_type"`
	Label          string `json:"label"`
}

type documentNeighborRefDTO struct {
	DocumentID int    `json:"document_id"`
	Title      string `json:"title"`
	Kind       string `json:"kind"`
	IsOutdated bool   `json:"is_outdated"`
	LinkType   string `json:"link_type"`
	Direction  string `json:"direction"`
	Label      string `json:"label"`
}

func toCompactLinkRefs(neighbors []models.DocumentLinkNeighbor) []documentCompactLinkRefDTO {
	out := make([]documentCompactLinkRefDTO, 0, len(neighbors))
	for _, n := range neighbors {
		out = append(out, documentCompactLinkRefDTO{
			DocumentID: n.DocumentID,
			Title:      n.Title,
			IsOutdated: n.IsOutdated,
		})
	}
	return out
}

func toDocumentLinkNeighborDTOs(neighbors []models.DocumentLinkNeighbor) []documentLinkNeighborDTO {
	out := make([]documentLinkNeighborDTO, 0, len(neighbors))
	for _, n := range neighbors {
		out = append(out, documentLinkNeighborDTO{
			LinkID:     n.LinkID,
			DocumentID: n.DocumentID,
			Title:      n.Title,
			Kind:       n.Kind,
			IsOutdated: n.IsOutdated,
			LinkType:   n.LinkType,
			Label:      n.Label,
			Tags:       toDocumentTagDTOs(n.Tags),
		})
	}
	return out
}

// discoverSequenceChains lists each 'sequence' chain from head to tail.
// Chains are linear: the DB allows at most one next and one previous per
// document, and CreateLink rejects cycles.
func discoverSequenceChains(nodes []models.DocumentGraphNode, edges []models.DocumentGraphEdge) [][]documentCompactLinkRefDTO {
	const maxChains = 64
	nodeByID := make(map[int]models.DocumentGraphNode, len(nodes))
	for _, n := range nodes {
		nodeByID[n.ID] = n
	}

	next := make(map[int]int)
	hasPrev := make(map[int]bool)
	for _, e := range edges {
		if e.LinkType != models.DocumentLinkSequence {
			continue
		}
		next[e.FromDocument] = e.ToDocument
		hasPrev[e.ToDocument] = true
	}

	heads := make([]int, 0)
	for fromID := range next {
		if !hasPrev[fromID] {
			heads = append(heads, fromID)
		}
	}
	sort.Ints(heads)
	if len(heads) > maxChains {
		heads = heads[:maxChains]
	}

	chains := make([][]documentCompactLinkRefDTO, 0, len(heads))
	for _, head := range heads {
		chain := []documentCompactLinkRefDTO{}
		visited := map[int]bool{}
		for id, ok := head, true; ok && !visited[id]; id, ok = next[id] {
			visited[id] = true
			n := nodeByID[id]
			chain = append(chain, documentCompactLinkRefDTO{DocumentID: n.ID, Title: n.Title, IsOutdated: n.IsOutdated})
		}
		chains = append(chains, chain)
	}
	return chains
}

func filterGraphByRoot(graph *models.DocumentGraph, rootID, depth int) (*models.DocumentGraph, bool) {
	hasRoot := false
	for _, n := range graph.Nodes {
		if n.ID == rootID {
			hasRoot = true
			break
		}
	}
	if !hasRoot {
		return nil, false
	}

	adj := make(map[int][]int, len(graph.Nodes))
	for _, e := range graph.Edges {
		adj[e.FromDocument] = append(adj[e.FromDocument], e.ToDocument)
		adj[e.ToDocument] = append(adj[e.ToDocument], e.FromDocument)
	}

	dist := map[int]int{rootID: 0}
	queue := []int{rootID}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if dist[curr] >= depth {
			continue
		}
		for _, nb := range adj[curr] {
			if _, ok := dist[nb]; ok {
				continue
			}
			dist[nb] = dist[curr] + 1
			queue = append(queue, nb)
		}
	}

	nodes := make([]models.DocumentGraphNode, 0, len(dist))
	nodeIdx := make(map[int]int, len(dist))
	for _, n := range graph.Nodes {
		if _, ok := dist[n.ID]; !ok {
			continue
		}
		n.InDegree = 0
		n.OutDegree = 0
		nodeIdx[n.ID] = len(nodes)
		nodes = append(nodes, n)
	}

	edges := make([]models.DocumentGraphEdge, 0)
	for _, e := range graph.Edges {
		fromIdx, okFrom := nodeIdx[e.FromDocument]
		toIdx, okTo := nodeIdx[e.ToDocument]
		if !okFrom || !okTo {
			continue
		}
		edges = append(edges, e)
		nodes[fromIdx].OutDegree++
		nodes[toIdx].InDegree++
	}

	return &models.DocumentGraph{Nodes: nodes, Edges: edges}, true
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
		Limit           int      `json:"limit,omitempty" jsonschema:"Max documents to return (default 50, max 200; values <= 0 use the default)"`
	}
	type listDocumentsOut struct {
		Total     int                  `json:"total" jsonschema:"Number of documents matching the filters; may exceed len(documents) when limit truncates"`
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
		docs, total, err := deps.DocumentService.ListAll(models.DocumentFilters{
			ProjectID:       in.ProjectID,
			Search:          strings.TrimSpace(in.Search),
			TagNames:        in.Tags,
			Kind:            strings.TrimSpace(in.Kind),
			IncludeOutdated: in.IncludeOutdated,
			Linked:          strings.TrimSpace(in.Linked),
			TaskID:          in.LinkedTaskID,
		}, in.Limit)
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
		return nil, listDocumentsOut{Total: total, Documents: out}, nil
	})

	type getDocumentIn struct {
		DocumentID  int    `json:"document_id" jsonschema:"Document ID to retrieve"`
		SectionSlug string `json:"section_slug,omitempty" jsonschema:"Optional heading slug (from headings TOC) to return only that section's Markdown"`
	}
	type getDocumentOut struct {
		documentSummaryDTO
		Markdown    string                   `json:"markdown"`
		SectionSlug string                   `json:"section_slug,omitempty"`
		Notice      string                   `json:"notice,omitempty"`
		Headings    []plate.Heading          `json:"headings"`
		Links       *documentLinksCompactDTO `json:"links,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_document",
		Description: "Get full metadata, headings table of contents, Markdown content (or a single section by section_slug), and a compact knowledge-graph links summary (previous/next chain, parents, sub-documents, backlinks count) for a document. Includes a prominent outdated_warning and system notice if the document is marked outdated.",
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
			Headings:           []plate.Heading{},
		}
		if deps.DocumentLinkService != nil {
			linksView, err := deps.DocumentLinkService.GetLinks(doc.ID)
			if err != nil {
				return nil, getDocumentOut{}, friendlyToolError(err)
			}
			out.Links = &documentLinksCompactDTO{
				Previous:       toCompactLinkRefs(linksView.Previous),
				Next:           toCompactLinkRefs(linksView.Next),
				Parents:        toCompactLinkRefs(linksView.Parents),
				SubDocuments:   toCompactLinkRefs(linksView.SubDocuments),
				BacklinksCount: len(linksView.Backlinks),
			}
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
			out.Headings = headings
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
		Query            string   `json:"query" jsonschema:"Full-text search query (ranked by BM25 across title, file name, and Markdown content)"`
		ProjectID        int      `json:"project_id,omitempty" jsonschema:"Optional project ID filter"`
		Tags             []string `json:"tags,omitempty" jsonschema:"Optional tag names (case-insensitive) to filter by"`
		Kind             string   `json:"kind,omitempty" jsonschema:"Optional document kind filter: 'markdown' or 'pdf'"`
		IncludeOutdated  bool     `json:"include_outdated,omitempty" jsonschema:"Include documents marked outdated (default false)"`
		IncludeNeighbors *bool    `json:"include_neighbors,omitempty" jsonschema:"Include 1-hop knowledge-graph related_documents on each hit (default true)"`
		Limit            int      `json:"limit,omitempty" jsonschema:"Max results to return (default 20, max 50; values <= 0 use the default)"`
	}
	type documentSearchResultDTO struct {
		OutdatedWarning  string                   `json:"outdated_warning,omitempty"`
		Document         documentSummaryDTO       `json:"document"`
		Score            float64                  `json:"score"`
		Snippet          string                   `json:"snippet"`
		MatchedHeadings  []plate.Heading          `json:"matched_headings"`
		RelatedDocuments []documentNeighborRefDTO `json:"related_documents"`
		RelatedTruncated bool                     `json:"related_truncated,omitempty"`
	}
	type searchDocumentsOut struct {
		Count   int                       `json:"count" jsonschema:"Number of results returned (at most limit)"`
		Results []documentSearchResultDTO `json:"results"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_documents",
		Description: "Full-text BM25 search across project documents returning ranked snippets, matched heading slugs, and up to 8 distinct 1-hop knowledge-graph neighbors per hit (related_documents; related_truncated=true when more exist, use get_document_links for all). Excludes outdated documents by default unless include_outdated=true.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in searchDocumentsIn) (*mcp.CallToolResult, searchDocumentsOut, error) {
		query := strings.TrimSpace(in.Query)
		if query == "" {
			return nil, searchDocumentsOut{}, errors.New("query is required")
		}
		if in.ProjectID < 0 {
			return nil, searchDocumentsOut{}, errors.New("project_id must be a positive integer")
		}
		results, err := deps.DocumentService.Search(models.DocumentSearchOptions{
			Query: query,
			Limit: in.Limit,
			Filters: models.DocumentFilters{
				ProjectID:       in.ProjectID,
				TagNames:        in.Tags,
				Kind:            strings.TrimSpace(in.Kind),
				IncludeOutdated: in.IncludeOutdated,
			},
		})
		if errors.Is(err, sql.ErrNoRows) && in.ProjectID > 0 {
			return nil, searchDocumentsOut{}, fmt.Errorf("project %d not found", in.ProjectID)
		}
		if err != nil {
			return nil, searchDocumentsOut{}, friendlyToolError(err)
		}

		includeNeighbors := in.IncludeNeighbors == nil || *in.IncludeNeighbors
		out := make([]documentSearchResultDTO, 0, len(results))
		for _, r := range results {
			summary := toDocumentSummaryDTO(r.Document)
			// Hoist the warning to the result level so it is stated once per hit.
			warning := summary.OutdatedWarning
			summary.OutdatedWarning = ""
			related := make([]documentNeighborRefDTO, 0)
			relatedTruncated := false
			if includeNeighbors {
				relatedTruncated = r.RelatedTruncated
				for _, rel := range r.RelatedDocuments {
					related = append(related, documentNeighborRefDTO{
						DocumentID: rel.DocumentID,
						Title:      rel.Title,
						Kind:       rel.Kind,
						IsOutdated: rel.IsOutdated,
						LinkType:   rel.LinkType,
						Direction:  rel.Direction,
						Label:      rel.Label,
					})
				}
			}
			out = append(out, documentSearchResultDTO{
				OutdatedWarning:  warning,
				Document:         summary,
				Score:            r.Score,
				Snippet:          r.Snippet,
				MatchedHeadings:  r.MatchedHeadings,
				RelatedDocuments: related,
				RelatedTruncated: relatedTruncated,
			})
		}
		return nil, searchDocumentsOut{Count: len(out), Results: out}, nil
	})

	type documentWithHeadingsOut struct {
		documentSummaryDTO
		Headings []plate.Heading `json:"headings"`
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
			Headings:           plate.ExtractHeadings(doc.Markdown),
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
		Description: "Atomically update a document's title, Markdown content (replace or append), tags, or outdated flag. Markdown edits are rejected on PDF documents. Changing the title of a Markdown document also resets its download file_name to the slugified title (.md), replacing any custom file name.",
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

		headings := []plate.Heading{}
		if doc.Kind == "markdown" {
			headings = plate.ExtractHeadings(doc.Markdown)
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

	if deps.DocumentLinkService == nil {
		return
	}

	type linkDocumentsIn struct {
		FromDocumentID int    `json:"from_document_id" jsonschema:"Source document ID"`
		ToDocumentID   int    `json:"to_document_id" jsonschema:"Target document ID in the same project"`
		LinkType       string `json:"link_type" jsonschema:"Relationship type: 'sequence' (prev->next chain; at most one next and one previous per document), 'parent_child' (parent->sub-document), or 'relates_to'. 'references' links are managed automatically from document content and cannot be created here."`
		Label          string `json:"label,omitempty" jsonschema:"Optional short edge label (max 120 chars)"`
	}
	type linkDocumentsOut struct {
		Linked  bool            `json:"linked"`
		Created bool            `json:"created"`
		Link    documentLinkDTO `json:"link"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "link_documents",
		Description: "Create a directed knowledge-graph link between two documents in the same project. Idempotent: repeating an existing link returns it with created=false and updates its label. Rejects self-links, cross-project links, manual 'references' links (derived from /document/{id} links and [[Title]] wiki-links in content), forks or merges in 'sequence' chains, and cycles in 'sequence' or 'parent_child' links.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(false), IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in linkDocumentsIn) (*mcp.CallToolResult, linkDocumentsOut, error) {
		if in.FromDocumentID <= 0 || in.ToDocumentID <= 0 {
			return nil, linkDocumentsOut{}, errors.New("from_document_id and to_document_id must be positive integers")
		}
		link, created, err := deps.DocumentLinkService.CreateLink(in.FromDocumentID, in.ToDocumentID, in.LinkType, in.Label)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, linkDocumentsOut{}, fmt.Errorf("document %d or %d not found", in.FromDocumentID, in.ToDocumentID)
		}
		if err != nil {
			return nil, linkDocumentsOut{}, friendlyToolError(err)
		}
		return nil, linkDocumentsOut{
			Linked:  true,
			Created: created,
			Link: documentLinkDTO{
				ID:             link.ID,
				FromDocumentID: link.FromDocument,
				ToDocumentID:   link.ToDocument,
				LinkType:       link.LinkType,
				Label:          link.Label,
				TimeCreated:    link.TimeCreated,
			},
		}, nil
	})

	type unlinkDocumentsIn struct {
		LinkID int `json:"link_id" jsonschema:"Document link ID to remove (from get_document_links or get_document_graph)"`
	}
	type unlinkDocumentsOut struct {
		Unlinked bool `json:"unlinked"`
		LinkID   int  `json:"link_id"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "unlink_documents",
		Description: "Remove an existing document-to-document knowledge-graph link by link ID.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in unlinkDocumentsIn) (*mcp.CallToolResult, unlinkDocumentsOut, error) {
		if in.LinkID <= 0 {
			return nil, unlinkDocumentsOut{}, errors.New("link_id must be a positive integer")
		}
		if err := deps.DocumentLinkService.DeleteLink(in.LinkID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, unlinkDocumentsOut{}, fmt.Errorf("document link %d not found", in.LinkID)
			}
			return nil, unlinkDocumentsOut{}, friendlyToolError(err)
		}
		return nil, unlinkDocumentsOut{Unlinked: true, LinkID: in.LinkID}, nil
	})

	type getDocumentLinksIn struct {
		DocumentID int `json:"document_id" jsonschema:"Document ID whose knowledge-graph neighbors should be returned"`
	}
	type getDocumentLinksOut struct {
		DocumentID   int                       `json:"document_id"`
		Previous     []documentLinkNeighborDTO `json:"previous"`
		Next         []documentLinkNeighborDTO `json:"next"`
		Parents      []documentLinkNeighborDTO `json:"parents"`
		SubDocuments []documentLinkNeighborDTO `json:"sub_documents"`
		Outgoing     []documentLinkNeighborDTO `json:"outgoing"`
		Backlinks    []documentLinkNeighborDTO `json:"backlinks"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_document_links",
		Description: "Get all knowledge-graph neighbors for a document grouped by previous/next sequence chain, parent/sub-document hierarchy, outgoing links, and backlinks (including is_outdated flags).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in getDocumentLinksIn) (*mcp.CallToolResult, getDocumentLinksOut, error) {
		if in.DocumentID <= 0 {
			return nil, getDocumentLinksOut{}, errors.New("document_id must be a positive integer")
		}
		view, err := deps.DocumentLinkService.GetLinks(in.DocumentID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, getDocumentLinksOut{}, fmt.Errorf("document %d not found", in.DocumentID)
		}
		if err != nil {
			return nil, getDocumentLinksOut{}, friendlyToolError(err)
		}
		return nil, getDocumentLinksOut{
			DocumentID:   in.DocumentID,
			Previous:     toDocumentLinkNeighborDTOs(view.Previous),
			Next:         toDocumentLinkNeighborDTOs(view.Next),
			Parents:      toDocumentLinkNeighborDTOs(view.Parents),
			SubDocuments: toDocumentLinkNeighborDTOs(view.SubDocuments),
			Outgoing:     toDocumentLinkNeighborDTOs(view.Outgoing),
			Backlinks:    toDocumentLinkNeighborDTOs(view.Backlinks),
		}, nil
	})

	type getDocumentGraphIn struct {
		ProjectID       int      `json:"project_id" jsonschema:"Project ID whose document knowledge graph should be returned"`
		RootDocumentID  int      `json:"root_document_id,omitempty" jsonschema:"Optional document ID to return only the local neighborhood subgraph around it"`
		Depth           int      `json:"depth,omitempty" jsonschema:"Optional BFS hop depth when root_document_id is set (default 2, max 4)"`
		IncludeOutdated bool     `json:"include_outdated,omitempty" jsonschema:"Include outdated documents in the graph (default false)"`
		LinkTypes       []string `json:"link_types,omitempty" jsonschema:"Optional subset of link types: 'sequence', 'parent_child', 'references', 'relates_to'"`
	}
	type getDocumentGraphOut struct {
		ProjectID      int                           `json:"project_id"`
		RootDocumentID int                           `json:"root_document_id,omitempty"`
		Depth          int                           `json:"depth,omitempty"`
		Nodes          []documentGraphNodeDTO        `json:"nodes"`
		Edges          []documentGraphEdgeDTO        `json:"edges"`
		Chains         [][]documentCompactLinkRefDTO `json:"chains"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_document_graph",
		Description: "Inspect a project's document knowledge graph (nodes, edges, and discovered doubly-linked sequence chains). Optionally scope to a root_document_id and hop depth (default 2, max 4). Excludes outdated documents by default.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: boolPtr(false)},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in getDocumentGraphIn) (*mcp.CallToolResult, getDocumentGraphOut, error) {
		if in.ProjectID <= 0 {
			return nil, getDocumentGraphOut{}, errors.New("project_id must be a positive integer")
		}
		if in.RootDocumentID < 0 {
			return nil, getDocumentGraphOut{}, errors.New("root_document_id must be a positive integer")
		}
		if in.Depth < 0 {
			return nil, getDocumentGraphOut{}, errors.New("depth must be a positive integer")
		}
		graph, err := deps.DocumentLinkService.GetGraph(models.DocumentGraphFilters{
			ProjectID:       in.ProjectID,
			IncludeOutdated: in.IncludeOutdated,
			LinkTypes:       in.LinkTypes,
		})
		if errors.Is(err, sql.ErrNoRows) {
			return nil, getDocumentGraphOut{}, fmt.Errorf("project %d not found", in.ProjectID)
		}
		if err != nil {
			return nil, getDocumentGraphOut{}, friendlyToolError(err)
		}

		resolvedDepth := 0
		if in.RootDocumentID > 0 {
			resolvedDepth = in.Depth
			if resolvedDepth == 0 {
				resolvedDepth = 2
			} else if resolvedDepth > 4 {
				resolvedDepth = 4
			}
			filtered, ok := filterGraphByRoot(graph, in.RootDocumentID, resolvedDepth)
			if !ok {
				return nil, getDocumentGraphOut{}, fmt.Errorf("root_document_id %d not found in project %d graph (it may not exist, belong to another project, or be excluded as outdated)", in.RootDocumentID, in.ProjectID)
			}
			graph = filtered
		}

		nodeDTOs := make([]documentGraphNodeDTO, 0, len(graph.Nodes))
		for _, n := range graph.Nodes {
			linked := make([]documentLinkedTaskDTO, 0, len(n.LinkedTasks))
			for _, lt := range n.LinkedTasks {
				linked = append(linked, documentLinkedTaskDTO{ID: lt.ID, Name: lt.Name})
			}
			nodeDTOs = append(nodeDTOs, documentGraphNodeDTO{
				ID:          n.ID,
				Title:       n.Title,
				Kind:        n.Kind,
				IsOutdated:  n.IsOutdated,
				Tags:        toDocumentTagDTOs(n.Tags),
				LinkedTasks: linked,
				InDegree:    n.InDegree,
				OutDegree:   n.OutDegree,
			})
		}
		edgeDTOs := make([]documentGraphEdgeDTO, 0, len(graph.Edges))
		for _, e := range graph.Edges {
			edgeDTOs = append(edgeDTOs, documentGraphEdgeDTO{
				ID:             e.ID,
				FromDocumentID: e.FromDocument,
				ToDocumentID:   e.ToDocument,
				LinkType:       e.LinkType,
				Label:          e.Label,
			})
		}

		return nil, getDocumentGraphOut{
			ProjectID:      in.ProjectID,
			RootDocumentID: in.RootDocumentID,
			Depth:          resolvedDepth,
			Nodes:          nodeDTOs,
			Edges:          edgeDTOs,
			Chains:         discoverSequenceChains(graph.Nodes, graph.Edges),
		}, nil
	})
}
