import { useQuery } from "@tanstack/react-query";
import type {
  DocumentGraph,
  DocumentGraphQueryFilters,
  DocumentLinksView,
} from "@/features/documents/document-types";
import { documentKeys } from "@/features/documents/queries/useDocumentsQuery";
import { apiJson } from "@/utils/api";

const buildGraphQueryString = (filters: DocumentGraphQueryFilters): string => {
  const params = new URLSearchParams();
  if (filters.includeOutdated) params.set("includeOutdated", "true");
  if (filters.tagIds.length > 0) {
    params.set(
      "tagIds",
      [...filters.tagIds].sort((a, b) => a - b).join(","),
    );
  }
  if (filters.taskId && filters.taskId > 0) {
    params.set("taskId", String(filters.taskId));
  }
  const qs = params.toString();
  return qs ? `?${qs}` : "";
};

export function useProjectDocumentGraphQuery(
  projectId: number,
  filters: DocumentGraphQueryFilters,
  enabled = true,
) {
  return useQuery({
    queryKey: documentKeys.graph(projectId, filters),
    queryFn: ({ signal }) =>
      apiJson<DocumentGraph>(
        `/api/project/${projectId}/documents/graph${buildGraphQueryString(filters)}`,
        { signal, errorMessage: "Failed to load document graph" },
      ),
    enabled: enabled && projectId > 0,
    // Keep the current graph on screen while a tag/outdated filter refetches,
    // but never show another project's graph.
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === projectId ? previous : undefined,
  });
}

export function useDocumentLinksQuery(documentId: number, enabled = true) {
  return useQuery({
    queryKey: documentKeys.links(documentId),
    queryFn: ({ signal }) =>
      apiJson<DocumentLinksView>(`/api/document/${documentId}/links`, {
        signal,
        errorMessage: "Failed to load document links",
      }),
    enabled: enabled && documentId > 0,
  });
}
