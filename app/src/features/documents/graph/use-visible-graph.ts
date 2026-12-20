import { useCallback, useMemo, useState } from "react";
import type {
  DocumentFilters,
  DocumentLinkType,
} from "@/features/documents/document-types";
import { useProjectDocumentGraphQuery } from "@/features/documents/queries/useDocumentLinksQuery";

/**
 * Loads the project graph and applies the view's filters. Tag/outdated filters
 * go to the server; kind/linked filters and link-type pills apply client-side,
 * so List and Graph agree and toggling a pill never refetches. Degrees are
 * recounted from the visible edges so node sizes match what is drawn.
 */
export function useVisibleGraph(projectId: number, filters: DocumentFilters) {
  const [activeLinkTypes, setActiveLinkTypes] = useState<DocumentLinkType[]>(
    [],
  );

  const graphFilters = useMemo(
    () => ({
      includeOutdated: filters.includeOutdated,
      tagIds: filters.tagIds,
    }),
    [filters.includeOutdated, filters.tagIds],
  );
  const {
    data: graph,
    isPending,
    isError,
    refetch,
  } = useProjectDocumentGraphQuery(projectId, graphFilters, projectId > 0);

  const { nodes, edges } = useMemo(() => {
    const visibleNodes = (graph?.nodes ?? []).filter((n) => {
      if (filters.kind !== "" && n.kind !== filters.kind) return false;
      if (filters.linked === "linked") return n.linkedTasks.length > 0;
      if (filters.linked === "unlinked") return n.linkedTasks.length === 0;
      return true;
    });
    const ids = new Set(visibleNodes.map((n) => n.id));
    const visibleEdges = (graph?.edges ?? []).filter(
      (e) =>
        ids.has(e.fromDocument) &&
        ids.has(e.toDocument) &&
        (activeLinkTypes.length === 0 || activeLinkTypes.includes(e.linkType)),
    );
    const inDegree = new Map<number, number>();
    const outDegree = new Map<number, number>();
    for (const e of visibleEdges) {
      outDegree.set(e.fromDocument, (outDegree.get(e.fromDocument) ?? 0) + 1);
      inDegree.set(e.toDocument, (inDegree.get(e.toDocument) ?? 0) + 1);
    }
    return {
      nodes: visibleNodes.map((n) => ({
        ...n,
        inDegree: inDegree.get(n.id) ?? 0,
        outDegree: outDegree.get(n.id) ?? 0,
      })),
      edges: visibleEdges,
    };
  }, [graph, filters.kind, filters.linked, activeLinkTypes]);

  const toggleLinkType = useCallback((linkType: "all" | DocumentLinkType) => {
    if (linkType === "all") {
      setActiveLinkTypes([]);
      return;
    }
    setActiveLinkTypes((prev) =>
      prev.includes(linkType)
        ? prev.filter((lt) => lt !== linkType)
        : [...prev, linkType],
    );
  }, []);

  return {
    nodes,
    edges,
    isPending,
    isError,
    refetch,
    activeLinkTypes,
    toggleLinkType,
  };
}
