import { useQuery, type QueryClient } from "@tanstack/react-query";
import {
  normalizeWireDocument,
  type DocumentDetail,
  type DocumentFilters,
  type DocumentSummary,
  type DocumentTag,
  type WireDocument,
} from "@/features/documents/document-types";
import { apiArray, apiJson } from "@/utils/api";

const normalizeFilters = (filters: DocumentFilters) => ({
  search: filters.search.trim(),
  tagIds: [...filters.tagIds].sort((a, b) => a - b),
  kind: filters.kind,
  includeOutdated: filters.includeOutdated,
  linked: filters.linked,
});

export const documentKeys = {
  all: ["documents"] as const,
  allForProject: (projectId: number) => ["documents", projectId] as const,
  list: (projectId: number, filters: DocumentFilters) =>
    ["documents", projectId, normalizeFilters(filters)] as const,
  allDetails: ["document"] as const,
  detail: (documentId: number) => ["document", documentId] as const,
  tags: (projectId: number) => ["document-tags", projectId] as const,
  allTaskDocuments: ["taskDocuments"] as const,
  taskDocuments: (taskId: number) => ["taskDocuments", taskId] as const,
};

/**
 * Document lists, details and a task's linked documents all embed linked-task
 * names; task writes (rename, move, delete) call this to refresh them.
 */
export const invalidateTaskLinkedDocuments = (queryClient: QueryClient) => {
  void queryClient.invalidateQueries({ queryKey: documentKeys.all });
  void queryClient.invalidateQueries({ queryKey: documentKeys.allDetails });
  void queryClient.invalidateQueries({ queryKey: documentKeys.allTaskDocuments });
};

const buildDocumentsQueryString = (filters: DocumentFilters): string => {
  const norm = normalizeFilters(filters);
  const params = new URLSearchParams();
  if (norm.search) params.set("search", norm.search);
  if (norm.tagIds.length > 0) params.set("tagIds", norm.tagIds.join(","));
  if (norm.kind) params.set("kind", norm.kind);
  if (norm.includeOutdated) params.set("includeOutdated", "true");
  if (norm.linked !== "all") params.set("linked", norm.linked);
  const qs = params.toString();
  return qs ? `?${qs}` : "";
};

export function useProjectDocumentsQuery(
  projectId: number,
  filters: DocumentFilters,
  enabled = true,
) {
  return useQuery({
    queryKey: documentKeys.list(projectId, filters),
    queryFn: ({ signal }) =>
      apiArray<DocumentSummary>(
        `/api/project/${projectId}/documents${buildDocumentsQueryString(filters)}`,
        { signal, errorMessage: "Failed to load documents" },
      ),
    enabled: enabled && projectId > 0,
  });
}

export function useTaskDocumentsQuery(taskId: number, enabled = true) {
  return useQuery({
    queryKey: documentKeys.taskDocuments(taskId),
    queryFn: ({ signal }) =>
      apiArray<DocumentSummary>(`/api/task/${taskId}/documents`, {
        signal,
        errorMessage: "Failed to load linked documents",
      }),
    enabled: enabled && taskId > 0,
  });
}

export function useDocumentQuery(documentId: number, enabled = true) {
  return useQuery({
    queryKey: documentKeys.detail(documentId),
    queryFn: async ({ signal }): Promise<DocumentDetail> => {
      const wire = await apiJson<WireDocument>(`/api/document/${documentId}`, {
        signal,
        errorMessage: "Failed to load document",
      });
      return normalizeWireDocument(wire);
    },
    enabled: enabled && documentId > 0,
  });
}

export function useProjectDocumentTagsQuery(projectId: number, enabled = true) {
  return useQuery({
    queryKey: documentKeys.tags(projectId),
    queryFn: ({ signal }) =>
      apiArray<DocumentTag>(`/api/project/${projectId}/document-tags`, {
        signal,
        errorMessage: "Failed to load document tags",
      }),
    enabled: enabled && projectId > 0,
  });
}
