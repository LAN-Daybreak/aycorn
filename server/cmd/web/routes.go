package main

import "net/http"

func (app *app) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("OPTIONS /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, POST, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.WriteHeader(http.StatusNoContent)
	})
	// Liveness probe for container health checks (Docker HEALTHCHECK).
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("POST /api/auth/login", app.postAuthLogin)
	mux.HandleFunc("POST /api/auth/logout", app.postAuthLogout)
	mux.HandleFunc("GET /api/auth/me", app.getAuthMe)
	mux.HandleFunc("POST /api/auth/password", app.postAuthPassword)
	mux.HandleFunc("PUT /api/auth/theme", app.putAuthTheme)

	// MCP Personal Access Tokens & OAuth 2.1 consent/grant management (cookie-authenticated).
	mux.HandleFunc("GET /api/tokens", app.getTokens)
	mux.HandleFunc("POST /api/tokens", app.postToken)
	mux.HandleFunc("DELETE /api/tokens/{id}", app.deleteToken)
	mux.HandleFunc("GET /api/oauth/authorize", app.getAPIOAuthAuthorize)
	mux.HandleFunc("POST /api/oauth/authorize", app.postAPIOAuthAuthorize)
	mux.HandleFunc("DELETE /api/oauth/grants/{clientId}", app.deleteOAuthClientGrant)

	// OAuth 2.1 discovery, dynamic client registration, token exchange, and revocation.
	noopOptions := withMCPCORS(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	mux.Handle("GET /.well-known/oauth-protected-resource", withMCPCORS(http.HandlerFunc(app.getProtectedResourceMetadata)))
	mux.Handle("OPTIONS /.well-known/oauth-protected-resource", noopOptions)
	mux.Handle("GET /.well-known/oauth-protected-resource/mcp", withMCPCORS(http.HandlerFunc(app.getProtectedResourceMetadata)))
	mux.Handle("OPTIONS /.well-known/oauth-protected-resource/mcp", noopOptions)
	mux.Handle("GET /.well-known/oauth-authorization-server", withMCPCORS(http.HandlerFunc(app.getAuthorizationServerMetadata)))
	mux.Handle("OPTIONS /.well-known/oauth-authorization-server", noopOptions)
	mux.Handle("POST /oauth/register", withMCPCORS(http.HandlerFunc(app.postOAuthRegister)))
	mux.Handle("OPTIONS /oauth/register", noopOptions)
	mux.Handle("POST /oauth/token", withMCPCORS(http.HandlerFunc(app.postOAuthToken)))
	mux.Handle("OPTIONS /oauth/token", noopOptions)
	mux.Handle("POST /oauth/revoke", withMCPCORS(http.HandlerFunc(app.postOAuthRevoke)))
	mux.Handle("OPTIONS /oauth/revoke", noopOptions)

	// Authenticated Streamable HTTP MCP server (accepts PATs and OAuth 2.1 tokens).
	mcpHandler := app.mcpHTTPHandler()
	mux.Handle("GET /mcp", mcpHandler)
	mux.Handle("POST /mcp", mcpHandler)
	mux.Handle("DELETE /mcp", mcpHandler)
	mux.Handle("OPTIONS /mcp", mcpHandler)

	mux.HandleFunc("GET /api/{$}", app.getDashboard)
	mux.HandleFunc("GET /api/backup", app.getBackup)

	mux.HandleFunc("GET /api/project", app.getAllProjects)
	mux.HandleFunc("GET /api/project/pinned", app.getPinnedProjects)
	// Dispatch 4-segment GET /api/project/{a}/{b} routes together because Go's
	// ServeMux considers "/checklist/{projectId}" and "/{projectId}/documents"
	// (or "/{projectId}/document-tags") overlapping patterns.
	mux.HandleFunc("GET /api/project/{first}/{second}", func(w http.ResponseWriter, r *http.Request) {
		first := r.PathValue("first")
		second := r.PathValue("second")
		switch {
		case first == "checklist":
			r.SetPathValue("projectId", second)
			app.getProjectChecklists(w, r)
		case second == "deletion-summary":
			r.SetPathValue("projectId", first)
			app.getProjectDeletionSummary(w, r)
		case second == "documents":
			r.SetPathValue("projectId", first)
			app.getProjectDocuments(w, r)
		case second == "document-tags":
			r.SetPathValue("projectId", first)
			app.getProjectDocumentTags(w, r)
		default:
			http.NotFound(w, r)
		}
	})

	mux.HandleFunc("GET /api/project/{projectId}/documents/search", app.getProjectDocumentsSearch)
	mux.HandleFunc("GET /api/project/{projectId}/documents/graph", app.getProjectDocumentsGraph)
	mux.HandleFunc("POST /api/project/{projectId}/documents", app.postProjectDocument)
	mux.HandleFunc("POST /api/project/{projectId}/documents/import", app.postProjectDocumentImport)
	mux.HandleFunc("POST /api/project/{projectId}/document-tags", app.postProjectDocumentTag)

	// Dispatch 4-segment GET /api/document/{a}/{b} routes together because
	// "/attachment/{id}", "/{documentId}/download", and "/{documentId}/links"
	// overlap in ServeMux.
	mux.HandleFunc("GET /api/document/{first}/{second}", func(w http.ResponseWriter, r *http.Request) {
		first := r.PathValue("first")
		second := r.PathValue("second")
		switch {
		case first == "attachment":
			r.SetPathValue("id", second)
			app.getDocumentAttachment(w, r)
		case second == "download":
			r.SetPathValue("documentId", first)
			app.getDocumentDownload(w, r)
		case second == "links":
			r.SetPathValue("documentId", first)
			app.getDocumentLinks(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("POST /api/document/bulk/delete", app.bulkDeleteDocuments)
	mux.HandleFunc("PUT /api/document/bulk/outdated", app.bulkSetDocumentsOutdated)
	mux.HandleFunc("PUT /api/document/bulk/tags", app.bulkUpdateDocumentsTags)
	mux.HandleFunc("GET /api/document/{documentId}", app.getDocument)
	mux.HandleFunc("PUT /api/document/{documentId}", app.putDocument)
	mux.HandleFunc("PUT /api/document/{documentId}/body", app.putDocumentBody)
	mux.HandleFunc("DELETE /api/document/{documentId}", app.deleteDocument)
	mux.HandleFunc("POST /api/document/{documentId}/attachment", app.postDocumentAttachment)
	mux.HandleFunc("POST /api/document/{documentId}/links", app.postDocumentLink)
	mux.HandleFunc("DELETE /api/document/link/{linkId}", app.deleteDocumentLink)
	mux.HandleFunc("POST /api/document/{documentId}/sub-document", app.postDocumentSubDocument)
	mux.HandleFunc("POST /api/document/{documentId}/next-document", app.postDocumentNextDocument)

	mux.HandleFunc("PUT /api/document-tag/{tagId}", app.putDocumentTag)
	mux.HandleFunc("DELETE /api/document-tag/{tagId}", app.deleteDocumentTag)

	mux.HandleFunc("PUT /api/project/bulk", app.bulkUpdateProjects)
	mux.HandleFunc("PUT /api/project/bulk/pinned", app.bulkSetProjectsPinned)
	mux.HandleFunc("PUT /api/project/bulk/archived", app.bulkSetProjectsArchived)
	mux.HandleFunc("PUT /api/project/bulk/folder", app.bulkSetProjectsFolder)
	mux.HandleFunc("POST /api/project/bulk/delete", app.bulkDeleteProjects)
	mux.HandleFunc("PUT /api/project/pinned/order", app.putPinnedProjectsOrder)

	mux.HandleFunc("GET /api/project/{projectId}/settings/workflow", app.getProjectWorkflowSettings)
	mux.HandleFunc("PUT /api/project/{projectId}/settings/workflow", app.switchProjectWorkflow)
	mux.HandleFunc("PUT /api/project/{projectId}/tasks/order", app.putProjectTasksOrder)
	// Not "/{projectId}/task-types" — that collides with the literal
	// "GET /api/project/checklist/{projectId}" pattern above.
	mux.HandleFunc("GET /api/project/{projectId}/task-types/in-use", app.getProjectTaskTypes)
	mux.HandleFunc("POST /api/project/{projectId}/duplicate", app.postDuplicateProjectConfig)
	mux.HandleFunc("GET /api/project/{projectId}", app.getProject)
	mux.HandleFunc("PUT /api/project/{projectId}", app.putProject)
	mux.HandleFunc("DELETE /api/project/{projectId}", app.deleteProject)
	mux.HandleFunc("POST /api/project", app.postProject)

	registerOrderedGroupRoutes(mux, "/api/project-folder", app.projectFolderService, "transferFolderId")

	mux.HandleFunc("GET /api/assignees", app.getAssignees)
	mux.HandleFunc("GET /api/tasks", app.getUpcomingTasks)
	mux.HandleFunc("GET /api/tasks/facets", app.getTaskFacets)
	mux.HandleFunc("GET /api/tasks/my-work", app.getMyWork)
	mux.HandleFunc("GET /api/task/{taskId}", app.getTask)
	// Dispatch 4-segment GET /api/task/{a}/{b} routes together because Go's
	// ServeMux considers "/body/{taskId}", "/relationships/{taskId}", and
	// "/{taskId}/documents" overlapping patterns.
	mux.HandleFunc("GET /api/task/{first}/{second}", func(w http.ResponseWriter, r *http.Request) {
		first := r.PathValue("first")
		second := r.PathValue("second")
		switch {
		case first == "body":
			r.SetPathValue("taskId", second)
			app.getTaskBody(w, r)
		case first == "relationships":
			r.SetPathValue("taskId", second)
			app.getTaskRelationships(w, r)
		case second == "documents":
			r.SetPathValue("taskId", first)
			app.getTaskDocuments(w, r)
		default:
			http.NotFound(w, r)
		}
	})
	mux.HandleFunc("PUT /api/task/body/{taskId}", app.putTaskBody)
	mux.HandleFunc("POST /api/task", app.postTask)
	mux.HandleFunc("PUT /api/task", app.putTask)
	mux.HandleFunc("PUT /api/task/bulk", app.bulkUpdateTasks)
	mux.HandleFunc("POST /api/task/bulk/delete", app.bulkDeleteTasks)
	mux.HandleFunc("POST /api/task/bulk/move", app.bulkMoveTasks)
	mux.HandleFunc("POST /api/task/bulk/copy", app.bulkCopyTasks)
	mux.HandleFunc("DELETE /api/task/{taskId}", app.deleteTask)
	mux.HandleFunc("POST /api/task/{taskId}/attachment", app.postTaskAttachment)
	mux.HandleFunc("POST /api/task/{taskId}/documents", app.postTaskDocument)
	mux.HandleFunc("POST /api/task/{taskId}/documents/import", app.postTaskDocumentImport)
	mux.HandleFunc("DELETE /api/task/{taskId}/documents/{documentId}", app.deleteTaskDocument)
	mux.HandleFunc("GET /api/attachment/{id}", app.getAttachment)

	mux.HandleFunc("GET /api/task-relationship-type", app.getAllTaskRelationshipTypes)
	mux.HandleFunc("POST /api/task-relationship-type", app.postTaskRelationshipType)
	mux.HandleFunc("PUT /api/task-relationship-type/bulk/behavior", app.bulkUpdateRelationshipTypeBehavior)
	mux.HandleFunc("POST /api/task-relationship-type/bulk/delete", app.bulkDeleteRelationshipTypes)
	mux.HandleFunc("PUT /api/task-relationship-type/{id}", app.putTaskRelationshipType)
	mux.HandleFunc("PATCH /api/task-relationship-type/{id}/icon", app.patchTaskRelationshipTypeIcon)
	mux.HandleFunc("PATCH /api/task-relationship-type/{id}/names", app.patchTaskRelationshipTypeNames)
	mux.HandleFunc("DELETE /api/task-relationship-type/{id}", app.deleteTaskRelationshipType)
	mux.HandleFunc("POST /api/task-relationship", app.createTaskRelationship)
	mux.HandleFunc("POST /api/task-relationship/bulk", app.bulkCreateTaskRelationships)
	mux.HandleFunc("DELETE /api/task-relationship/{id}", app.deleteTaskRelationship)

	mux.HandleFunc("POST /api/checklist/{projectId}", app.postChecklist)
	mux.HandleFunc("PUT /api/checklist", app.putChecklist)
	mux.HandleFunc("DELETE /api/checklist/{checklistId}", app.deleteChecklist)

	mux.HandleFunc("GET /api/task-type", app.getAllTaskTypes)
	mux.HandleFunc("POST /api/task-type", app.postTaskType)
	mux.HandleFunc("PUT /api/task-type/bulk", app.bulkUpdateTaskTypes)
	mux.HandleFunc("POST /api/task-type/bulk/delete", app.bulkDeleteTaskTypes)
	mux.HandleFunc("PUT /api/task-type/{id}", app.putTaskType)
	mux.HandleFunc("DELETE /api/task-type/{id}", app.deleteTaskType)

	registerOrderedGroupRoutes(mux, "/api/task-type-category", app.taskTypeCategoryService, "transferCategoryId")

	mux.HandleFunc("GET /api/workflow", app.getAllWorkflows)
	mux.HandleFunc("POST /api/workflow/bulk/delete", app.bulkDeleteWorkflows)
	mux.HandleFunc("POST /api/workflow/bulk/duplicate", app.bulkDuplicateWorkflows)
	mux.HandleFunc("GET /api/workflow/{workflowId}", app.getWorkflow)
	mux.HandleFunc("POST /api/workflow", app.postWorkflow)
	mux.HandleFunc("PUT /api/workflow/{workflowId}", app.putWorkflow)
	mux.HandleFunc("DELETE /api/workflow/{workflowId}", app.deleteWorkflow)
	mux.HandleFunc("PUT /api/workflow/{workflowId}/stages/order", app.putWorkflowStagesOrder)
	mux.HandleFunc("PUT /api/workflow/{workflowId}/stages/move", app.bulkMoveStages)
	mux.HandleFunc("POST /api/workflow/{workflowId}/stage", app.postStage)

	mux.HandleFunc("GET /api/stage", app.getAllStages)
	mux.HandleFunc("PUT /api/stage/bulk/type", app.bulkSetStageType)
	mux.HandleFunc("PUT /api/stage/bulk/color", app.bulkSetStageColor)
	mux.HandleFunc("PUT /api/stage/bulk/icon", app.bulkSetStageIcon)
	mux.HandleFunc("POST /api/stage/bulk/delete", app.bulkDeleteStages)
	mux.HandleFunc("PUT /api/stage/{stageId}", app.putStage)
	mux.HandleFunc("DELETE /api/stage/{stageId}", app.deleteStage)

	if spa := spaHandler(); spa != nil {
		mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isAPIPath(r.URL.Path) {
				http.NotFound(w, r)
				return
			}
			spa.ServeHTTP(w, r)
		}))
	}

	return app.withCommon(app.withCSRF(app.withAuth(withBodyLimit(mux))))
}
