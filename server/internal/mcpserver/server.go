package mcpserver

import (
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/waseem-polus/aycorn/server/internal/models/services"
)

// Deps bundles the Aycorn domain services exposed through MCP tools.
type Deps struct {
	Version                 string
	DefaultLocation         *time.Location
	ProjectService          *services.ProjectService
	ProjectFolderService    *services.OrderedGroupService
	ChecklistService        *services.ChecklistService
	TaskService             *services.TaskService
	AttachmentService       *services.AttachmentService
	WorkflowService         *services.WorkflowService
	StageService            *services.StageService
	TaskTypeService         *services.TaskTypeService
	TaskRelationshipService *services.TaskRelationshipService
	DocumentService         *services.DocumentService
	DocumentLinkService     *services.DocumentLinkService
}

// NewServer builds an MCP server instance registered with all Aycorn tools.
func NewServer(deps Deps) *mcp.Server {
	version := deps.Version
	if version == "" {
		version = "dev"
	}
	if deps.DefaultLocation == nil {
		deps.DefaultLocation = time.Local
	}
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "aycorn",
		Title:   "Aycorn Task Manager",
		Version: version,
	}, &mcp.ServerOptions{
		Instructions: "Aycorn is a personal task manager organized as project -> checklist -> task, with project-scoped Markdown/PDF documents that can be tagged, linked to tasks, and connected into a knowledge graph (sequence chains, parent_child sub-documents, auto-synced references, and relates_to links). Call list_projects or get_project first to discover project IDs, checklist IDs, and stage IDs. Use search_documents, list_documents, get_document (with optional section_slug), get_document_links, and get_document_graph to navigate project documentation; outdated documents are excluded from listing/search/graph by default and carry explicit warnings when accessed.",
	})

	registerTools(server, deps)
	return server
}

// NewHTTPHandler creates a stateless Streamable HTTP handler for the Aycorn
// MCP server. Stateless mode keeps tool calls resilient across server restarts
// and container deploys.
func NewHTTPHandler(deps Deps, disableLocalhostProtection bool) http.Handler {
	server := NewServer(deps)
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		MaxRequestBodyBytes:        1 << 20, // 1 MiB
		DisableLocalhostProtection: disableLocalhostProtection,
	})
}
