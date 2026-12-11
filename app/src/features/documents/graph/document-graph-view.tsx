import {
  useCallback,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
} from "react";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import type {
  DocumentFilters,
  DocumentGraphNode,
} from "@/features/documents/document-types";
import { DocumentGraphInspector } from "@/features/documents/graph/document-graph-inspector";
import { DocumentGraphToolbar } from "@/features/documents/graph/document-graph-toolbar";
import type { GraphNodeLayout } from "@/features/documents/graph/force-layout";
import { GraphCanvasStatus } from "@/features/documents/graph/graph-canvas-status";
import { GraphEdges } from "@/features/documents/graph/graph-edges";
import { GraphNodes } from "@/features/documents/graph/graph-nodes";
import { useForceSimulation } from "@/features/documents/graph/use-force-simulation";
import { useGraphPointer } from "@/features/documents/graph/use-graph-pointer";
import { useGraphViewport } from "@/features/documents/graph/use-graph-viewport";
import { useVisibleGraph } from "@/features/documents/graph/use-visible-graph";

export function DocumentGraphView({
  projectId,
  filters,
  highlightedNodeIds,
  onOpenEditor,
  onResetFilters,
}: {
  projectId: number;
  filters: DocumentFilters;
  highlightedNodeIds: Set<number>;
  onOpenEditor: (docId: number, isNew?: boolean) => void;
  onResetFilters: () => void;
}) {
  const navigate = useNavigate();
  const [selectedNodeId, setSelectedNodeId] = useState<number | null>(null);
  const [hoveredNodeId, setHoveredNodeId] = useState<number | null>(null);

  const {
    nodes,
    edges,
    isPending,
    isError,
    refetch,
    activeLinkTypes,
    toggleLinkType,
  } = useVisibleGraph(projectId, filters);

  const {
    transform,
    transformRef,
    containerRef,
    svgRef,
    zoomBy,
    panTo,
    centerOn,
    fit,
  } = useGraphViewport();

  // A node to select and centre once it appears (e.g. a just-created document
  // that arrives with the next graph refetch).
  const pendingFocusIdRef = useRef<number | null>(null);
  const hasFittedRef = useRef(false);

  const handleLayoutReady = useCallback(
    (layout: Map<number, GraphNodeLayout>) => {
      if (!hasFittedRef.current && layout.size > 0) {
        hasFittedRef.current = true;
        fit(layout);
      }
      const pendingId = pendingFocusIdRef.current;
      const pending = pendingId !== null ? layout.get(pendingId) : undefined;
      if (pendingId !== null && pending) {
        pendingFocusIdRef.current = null;
        setSelectedNodeId(pendingId);
        centerOn(pending.x, pending.y);
      }
    },
    [fit, centerOn],
  );

  const simulation = useForceSimulation(nodes, edges, handleLayoutReady);
  const { layoutRef, resetLayout } = simulation;

  const openFullPage = useCallback(
    (docId: number) =>
      void navigate({
        to: "/document/$documentId",
        params: { documentId: String(docId) },
      }),
    [navigate],
  );

  const pointer = useGraphPointer({
    layoutRef,
    transformRef,
    panTo,
    pinNode: simulation.pinNode,
    moveNode: simulation.moveNode,
    onSelect: setSelectedNodeId,
    onOpen: openFullPage,
  });

  /** Selects and centres a visible node, or focuses it once it appears. */
  const focusNode = useCallback(
    (docId: number) => {
      const pos = layoutRef.current.get(docId);
      if (!pos) {
        pendingFocusIdRef.current = docId;
        return;
      }
      pendingFocusIdRef.current = null;
      setSelectedNodeId(docId);
      centerOn(pos.x, pos.y);
    },
    [layoutRef, centerOn],
  );

  /** Inspector neighbours may be hidden by filters; open those in the editor. */
  const handleNeighborSelect = useCallback(
    (docId: number) => {
      if (layoutRef.current.has(docId)) {
        focusNode(docId);
        return;
      }
      toast("That document is hidden by the current graph filters", {
        description: "Opened it in the editor instead.",
      });
      onOpenEditor(docId);
    },
    [layoutRef, focusNode, onOpenEditor],
  );

  const handleResetLayout = useCallback(() => {
    hasFittedRef.current = false;
    resetLayout();
  }, [resetLayout]);

  const handleFit = useCallback(() => fit(layoutRef.current), [fit, layoutRef]);
  const handleZoomIn = useCallback(() => zoomBy(1.2), [zoomBy]);
  const handleZoomOut = useCallback(() => zoomBy(1 / 1.2), [zoomBy]);
  const handleCloseInspector = useCallback(() => setSelectedNodeId(null), []);

  // The inspector closes when the selected node is filtered out.
  const selectedNode = useMemo<DocumentGraphNode | null>(
    () => nodes.find((n) => n.id === selectedNodeId) ?? null,
    [nodes, selectedNodeId],
  );

  // Hover/selection spotlight: the 1-hop neighbourhood stays fully opaque.
  const spotlightId = hoveredNodeId ?? selectedNode?.id ?? null;
  const connectedNodeIds = useMemo(() => {
    if (spotlightId === null) return null;
    const set = new Set<number>([spotlightId]);
    for (const e of edges) {
      if (e.fromDocument === spotlightId) set.add(e.toDocument);
      if (e.toDocument === spotlightId) set.add(e.fromDocument);
    }
    return set;
  }, [spotlightId, edges]);

  const handleNodeKeyDown = (
    e: ReactKeyboardEvent<SVGGElement>,
    nodeId: number,
  ) => {
    if (e.key === "Enter" && e.shiftKey) {
      e.preventDefault();
      onOpenEditor(nodeId);
    } else if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      focusNode(nodeId);
    }
  };

  // Escape deselects. Open popovers/menus handle (and preventDefault) their
  // own Escape first, so this only fires for the canvas and inspector.
  const handleCanvasKeyDown = (e: ReactKeyboardEvent<HTMLDivElement>) => {
    if (e.key === "Escape" && !e.defaultPrevented && selectedNodeId !== null) {
      e.preventDefault();
      setSelectedNodeId(null);
    }
  };

  const markerPrefix = `doc-graph-${projectId}`;

  return (
    <div className="flex h-full min-h-[440px] flex-col overflow-hidden rounded-lg border bg-card">
      <DocumentGraphToolbar
        activeLinkTypes={activeLinkTypes}
        onToggleLinkType={toggleLinkType}
        nodes={nodes}
        selectedNodeId={selectedNode?.id ?? null}
        onSelectNode={focusNode}
        onZoomIn={handleZoomIn}
        onZoomOut={handleZoomOut}
        onFit={handleFit}
        onResetLayout={handleResetLayout}
      />

      <div
        ref={containerRef}
        className="relative flex-1 min-h-[380px] overflow-hidden bg-muted/15"
        onKeyDown={handleCanvasKeyDown}
      >
        {isPending || isError || nodes.length === 0 ? (
          <GraphCanvasStatus
            status={isPending ? "pending" : isError ? "error" : "empty"}
            onRetry={() => void refetch()}
            onResetFilters={onResetFilters}
          />
        ) : (
          <svg
            ref={svgRef}
            role="region"
            aria-label="Document knowledge graph"
            className="size-full cursor-grab touch-none select-none active:cursor-grabbing"
            onPointerDown={pointer.onBackgroundPointerDown}
            onPointerMove={pointer.onPointerMove}
            onPointerUp={pointer.onPointerUp}
            onPointerCancel={pointer.onPointerCancel}
          >
            <g
              transform={`translate(${transform.tx}, ${transform.ty}) scale(${transform.scale})`}
            >
              <GraphEdges
                edges={edges}
                positions={simulation.positions}
                spotlightId={spotlightId}
                markerPrefix={markerPrefix}
              />
              <GraphNodes
                nodes={nodes}
                positions={simulation.positions}
                selectedNodeId={selectedNode?.id ?? null}
                highlightedNodeIds={highlightedNodeIds}
                connectedNodeIds={connectedNodeIds}
                onNodePointerDown={pointer.onNodePointerDown}
                onHoverChange={setHoveredNodeId}
                onNodeKeyDown={handleNodeKeyDown}
              />
            </g>
          </svg>
        )}

        {selectedNode && (
          <DocumentGraphInspector
            projectId={projectId}
            node={selectedNode}
            onClose={handleCloseInspector}
            onSelectNeighbor={handleNeighborSelect}
            onCreated={focusNode}
            onOpenEditor={onOpenEditor}
          />
        )}
      </div>
    </div>
  );
}
