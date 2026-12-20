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
	WorkflowService         *services.WorkflowService
	StageService            *services.StageService
	TaskTypeService         *services.TaskTypeService
	TaskRelationshipService *services.TaskRelationshipService
	DocumentService         *services.DocumentService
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
		Instructions: "Aycorn is a personal task manager organized as project -> checklist -> task, with project-scoped Markdown/PDF documents that can be tagged and linked to tasks. Call list_projects or get_project first to discover project IDs, checklist IDs, and stage IDs. Use search_documents, list_documents, and get_document (with optional section_slug) to inspect project documentation; outdated documents are excluded from listing/search by default and carry explicit warnings when accessed.",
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
