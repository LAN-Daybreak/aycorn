import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type PointerEvent as ReactPointerEvent,
} from "react";
import { useNavigate } from "@tanstack/react-router";
import { NetworkIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import type {
  DocumentFilters,
  DocumentGraphEdge,
  DocumentGraphNode,
  DocumentLinkType,
} from "@/features/documents/document-types";
import { DocumentGraphInspector } from "@/features/documents/graph/document-graph-inspector";
import { DocumentGraphToolbar } from "@/features/documents/graph/document-graph-toolbar";
import {
  computeFitTransform,
  GRAPH_MAX_SCALE,
  GRAPH_MIN_SCALE,
  GRAPH_SETTLE_ENERGY,
  initForceLayout,
  stepForceLayout,
  warmForceLayout,
  type GraphNodeLayout,
  type GraphTransform,
} from "@/features/documents/graph/force-layout";
import { useProjectDocumentGraphQuery } from "@/features/documents/queries/useDocumentLinksQuery";
import { stageSvgFillClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

type PointSnapshot = Record<number, { x: number; y: number; radius: number }>;

const snapshotLayout = (layout: Map<number, GraphNodeLayout>): PointSnapshot => {
  const out: PointSnapshot = {};
  for (const node of layout.values()) {
    out[node.id] = { x: node.x, y: node.y, radius: node.radius };
  }
  return out;
};

const truncateNodeLabel = (title: string): string => {
  const clean = title.trim() || "Untitled Document";
  return clean.length > 26 ? `${clean.slice(0, 25)}…` : clean;
};

const edgeStrokeClass = (linkType: DocumentLinkType): string => {
  switch (linkType) {
    case "sequence":
      return "stroke-primary";
    case "parent_child":
      return "stroke-foreground/65";
    case "references":
      return "stroke-muted-foreground/70";
    case "relates_to":
      return "stroke-muted-foreground/50";
  }
};

const edgeMarkerId = (
  linkType: DocumentLinkType,
  prefix: string,
): string | undefined => {
  switch (linkType) {
    case "sequence":
      return `url(#${prefix}-arrow-seq)`;
    case "parent_child":
      return `url(#${prefix}-arrow-parent)`;
    case "references":
      return `url(#${prefix}-arrow-ref)`;
    case "relates_to":
      return undefined;
  }
};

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
  const [activeLinkTypes, setActiveLinkTypes] = useState<DocumentLinkType[]>(
    [],
  );
  const [selectedNodeId, setSelectedNodeId] = useState<number | null>(null);
  const [hoveredNodeId, setHoveredNodeId] = useState<number | null>(null);

  const graphFilters = useMemo(
    () => ({
      includeOutdated: filters.includeOutdated,
      tagIds: filters.tagIds,
      linkTypes: activeLinkTypes,
    }),
    [filters.includeOutdated, filters.tagIds, activeLinkTypes],
  );

  const { data: graph, isPending, isError, refetch } =
    useProjectDocumentGraphQuery(projectId, graphFilters, projectId > 0);

  // Respect list-level kind / linked filters client-side so List and Graph stay
  // completely consistent when switching views.
  const filteredGraph = useMemo(() => {
    const rawNodes = graph?.nodes ?? [];
    const rawEdges = graph?.edges ?? [];
    const nodes = rawNodes.filter((n) => {
      if (filters.kind !== "" && n.kind !== filters.kind) return false;
      if (filters.linked === "linked" && n.linkedTasks.length === 0)
        return false;
      if (filters.linked === "unlinked" && n.linkedTasks.length > 0)
        return false;
      return true;
    });
    const nodeIds = new Set(nodes.map((n) => n.id));
    const edges = rawEdges.filter(
      (e) => nodeIds.has(e.fromDocument) && nodeIds.has(e.toDocument),
    );
    return { nodes, edges };
  }, [graph, filters.kind, filters.linked]);

  const nodes = filteredGraph.nodes;
  const edges = filteredGraph.edges;

  const containerRef = useRef<HTMLDivElement>(null);
  const svgRef = useRef<SVGSVGElement>(null);
  const layoutRef = useRef<Map<number, GraphNodeLayout>>(new Map());
  const edgesRef = useRef<DocumentGraphEdge[]>(edges);
  const rafRef = useRef<number | null>(null);
  const pinnedNodeIdRef = useRef<number | null>(null);
  const hasAutoFittedRef = useRef(false);

  const [positions, setPositions] = useState<PointSnapshot>({});
  const [transform, setTransform] = useState<GraphTransform>({
    tx: 400,
    ty: 260,
    scale: 1,
  });

  // Keep refs synced for animation loop & drag handlers without recreating loops.
  useEffect(() => {
    edgesRef.current = edges;
  }, [edges]);

  const transformRef = useRef(transform);
  useEffect(() => {
    transformRef.current = transform;
  }, [transform]);

  const stopAnimation = useCallback(() => {
    if (rafRef.current !== null) {
      cancelAnimationFrame(rafRef.current);
      rafRef.current = null;
    }
  }, []);

  const startAnimation = useCallback(() => {
    if (rafRef.current !== null) return;
    let remainingTicks = 240;
    const tick = () => {
      const energy = stepForceLayout(
        layoutRef.current,
        edgesRef.current,
        pinnedNodeIdRef.current,
      );
      setPositions(snapshotLayout(layoutRef.current));
      remainingTicks -= 1;

      const keepRunning =
        pinnedNodeIdRef.current !== null ||
        (energy >= GRAPH_SETTLE_ENERGY && remainingTicks > 0);
      if (keepRunning) {
        rafRef.current = requestAnimationFrame(tick);
      } else {
        rafRef.current = null;
      }
    };
    rafRef.current = requestAnimationFrame(tick);
  }, []);

  const fitToScreen = useCallback(() => {
    const rect = containerRef.current?.getBoundingClientRect();
    const width = rect?.width ?? 800;
    const height = rect?.height ?? 520;
    setTransform(computeFitTransform(layoutRef.current, width, height));
  }, []);

  // Re-initialize layout whenever the set of nodes or edges changes.
  useEffect(() => {
    stopAnimation();
    const nextLayout = initForceLayout(nodes, layoutRef.current);
    warmForceLayout(nextLayout, edges, 120);
    layoutRef.current = nextLayout;

    rafRef.current = requestAnimationFrame(() => {
      rafRef.current = null;
      setPositions(snapshotLayout(layoutRef.current));
      if (!hasAutoFittedRef.current && layoutRef.current.size > 0) {
        hasAutoFittedRef.current = true;
        fitToScreen();
      }
      if (layoutRef.current.size > 1) {
        startAnimation();
      }
    });

    return () => stopAnimation();
  }, [nodes, edges, fitToScreen, startAnimation, stopAnimation]);

  // Clear selection if the selected node is filtered out.
  const selectedNode = useMemo<DocumentGraphNode | null>(
    () =>
      selectedNodeId !== null
        ? (nodes.find((n) => n.id === selectedNodeId) ?? null)
        : null,
    [nodes, selectedNodeId],
  );

  // Wheel zoom toward pointer cursor (non-passive so preventDefault works).
  useEffect(() => {
    const svg = svgRef.current;
    if (!svg) return;
    const handleWheel = (e: WheelEvent) => {
      e.preventDefault();
      const rect = svg.getBoundingClientRect();
      const pointerX = e.clientX - rect.left;
      const pointerY = e.clientY - rect.top;
      const zoomFactor = e.deltaY < 0 ? 1.12 : 1 / 1.12;

      setTransform((prev) => {
        const nextScale = Math.min(
          GRAPH_MAX_SCALE,
          Math.max(GRAPH_MIN_SCALE, prev.scale * zoomFactor),
        );
        const ratio = nextScale / prev.scale;
        return {
          scale: nextScale,
          tx: pointerX - (pointerX - prev.tx) * ratio,
          ty: pointerY - (pointerY - prev.ty) * ratio,
        };
      });
    };

    svg.addEventListener("wheel", handleWheel, { passive: false });
    return () => svg.removeEventListener("wheel", handleWheel);
  }, [nodes.length]);

  // Pointer drag state for panning canvas and dragging nodes.
  const dragStateRef = useRef<
    | {
        mode: "pan";
        pointerId: number;
        startClientX: number;
        startClientY: number;
        startTx: number;
        startTy: number;
        moved: boolean;
      }
    | {
        mode: "node";
        pointerId: number;
        nodeId: number;
        startClientX: number;
        startClientY: number;
        startNodeX: number;
        startNodeY: number;
        moved: boolean;
      }
    | null
  >(null);

  const handleBackgroundPointerDown = (e: ReactPointerEvent<SVGSVGElement>) => {
    if (e.button !== 0) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    dragStateRef.current = {
      mode: "pan",
      pointerId: e.pointerId,
      startClientX: e.clientX,
      startClientY: e.clientY,
      startTx: transformRef.current.tx,
      startTy: transformRef.current.ty,
      moved: false,
    };
  };

  const handleNodePointerDown = (
    e: ReactPointerEvent<SVGGElement>,
    nodeId: number,
  ) => {
    if (e.button !== 0) return;
    e.stopPropagation();
    const layoutNode = layoutRef.current.get(nodeId);
    if (!layoutNode) return;
    svgRef.current?.setPointerCapture(e.pointerId);
    pinnedNodeIdRef.current = nodeId;
    dragStateRef.current = {
      mode: "node",
      pointerId: e.pointerId,
      nodeId,
      startClientX: e.clientX,
      startClientY: e.clientY,
      startNodeX: layoutNode.x,
      startNodeY: layoutNode.y,
      moved: false,
    };
    startAnimation();
  };

  const handlePointerMove = (e: ReactPointerEvent<SVGSVGElement>) => {
    const drag = dragStateRef.current;
    if (!drag || drag.pointerId !== e.pointerId) return;
    const dx = e.clientX - drag.startClientX;
    const dy = e.clientY - drag.startClientY;
    if (!drag.moved && Math.hypot(dx, dy) > 4) {
      drag.moved = true;
    }

    if (drag.mode === "pan") {
      setTransform((prev) => ({
        ...prev,
        tx: drag.startTx + dx,
        ty: drag.startTy + dy,
      }));
      return;
    }

    const layoutNode = layoutRef.current.get(drag.nodeId);
    if (!layoutNode) return;
    const scale = transformRef.current.scale || 1;
    layoutNode.x = drag.startNodeX + dx / scale;
    layoutNode.y = drag.startNodeY + dy / scale;
    layoutNode.vx = 0;
    layoutNode.vy = 0;
    setPositions(snapshotLayout(layoutRef.current));
  };

  const handlePointerUpOrCancel = (e: ReactPointerEvent<SVGSVGElement>) => {
    const drag = dragStateRef.current;
    if (!drag || drag.pointerId !== e.pointerId) return;
    dragStateRef.current = null;
    if (svgRef.current?.hasPointerCapture(e.pointerId)) {
      svgRef.current.releasePointerCapture(e.pointerId);
    }

    if (drag.mode === "node") {
      pinnedNodeIdRef.current = null;
      if (!drag.moved) {
        setSelectedNodeId(drag.nodeId);
      } else {
        startAnimation();
      }
      return;
    }

    if (!drag.moved) {
      setSelectedNodeId(null);
    }
  };

  const handleFocusNode = useCallback((docId: number) => {
    setSelectedNodeId(docId);
    const pos = layoutRef.current.get(docId);
    const rect = containerRef.current?.getBoundingClientRect();
    if (!pos || !rect) return;
    setTransform((prev) => ({
      ...prev,
      tx: rect.width / 2 - pos.x * prev.scale,
      ty: rect.height / 2 - pos.y * prev.scale,
    }));
  }, []);

  const handleResetLayout = useCallback(() => {
    stopAnimation();
    const fresh = initForceLayout(nodes);
    warmForceLayout(fresh, edges, 120);
    layoutRef.current = fresh;
    setPositions(snapshotLayout(fresh));
    fitToScreen();
    if (fresh.size > 1) {
      startAnimation();
    }
  }, [nodes, edges, fitToScreen, startAnimation, stopAnimation]);

  const handleZoomStep = useCallback((factor: number) => {
    const rect = containerRef.current?.getBoundingClientRect();
    const cx = (rect?.width ?? 800) / 2;
    const cy = (rect?.height ?? 520) / 2;
    setTransform((prev) => {
      const nextScale = Math.min(
        GRAPH_MAX_SCALE,
        Math.max(GRAPH_MIN_SCALE, prev.scale * factor),
      );
      const ratio = nextScale / prev.scale;
      return {
        scale: nextScale,
        tx: cx - (cx - prev.tx) * ratio,
        ty: cy - (cy - prev.ty) * ratio,
      };
    });
  }, []);

  const handleToggleLinkType = (linkType: "all" | DocumentLinkType) => {
    if (linkType === "all") {
      setActiveLinkTypes([]);
      return;
    }
    setActiveLinkTypes((prev) =>
      prev.includes(linkType)
        ? prev.filter((lt) => lt !== linkType)
        : [...prev, linkType],
    );
  };

  // Hover/selection spotlight set (1-hop connected subgraph).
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
      return;
    }
    if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      handleFocusNode(nodeId);
    }
  };

  const markerPrefix = `doc-graph-${projectId}`;

  return (
    <div className="flex h-full min-h-[440px] flex-col overflow-hidden rounded-lg border bg-card">
      <DocumentGraphToolbar
        activeLinkTypes={activeLinkTypes}
        onToggleLinkType={handleToggleLinkType}
        nodes={nodes}
        selectedNodeId={selectedNode?.id ?? null}
        onSelectNode={handleFocusNode}
        onZoomIn={() => handleZoomStep(1.2)}
        onZoomOut={() => handleZoomStep(1 / 1.2)}
        onFit={fitToScreen}
        onResetLayout={handleResetLayout}
      />

      <div
        ref={containerRef}
        className="relative flex-1 min-h-[380px] overflow-hidden bg-muted/15"
      >
        {isPending ? (
          <div className="flex h-full flex-col items-center justify-center gap-3 p-8">
            <Skeleton className="size-24 rounded-full" />
            <Skeleton className="h-4 w-48" />
          </div>
        ) : isError ? (
          <div className="flex h-full items-center justify-center p-8">
            <Empty>
              <EmptyDescription>
                Failed to load knowledge graph.
              </EmptyDescription>
              <Button variant="outline" size="sm" onClick={() => void refetch()}>
                Retry
              </Button>
            </Empty>
          </div>
        ) : nodes.length === 0 ? (
          <div className="flex h-full items-center justify-center p-8">
            <Empty>
              <NetworkIcon className="size-8 text-muted-foreground/60" />
              <EmptyDescription>
                No documents to display in the knowledge graph.
              </EmptyDescription>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={onResetFilters}
              >
                Reset filters
              </Button>
            </Empty>
          </div>
        ) : (
          <svg
            ref={svgRef}
            role="region"
            aria-label="Document knowledge graph"
            className="size-full cursor-grab touch-none select-none active:cursor-grabbing"
            onPointerDown={handleBackgroundPointerDown}
            onPointerMove={handlePointerMove}
            onPointerUp={handlePointerUpOrCancel}
            onPointerCancel={handlePointerUpOrCancel}
          >
            <defs>
              <marker
                id={`${markerPrefix}-arrow-seq`}
                viewBox="0 0 10 10"
                refX="8"
                refY="5"
                markerWidth="6"
                markerHeight="6"
                orient="auto-start-reverse"
              >
                <path d="M 0 1 L 10 5 L 0 9 z" className="fill-primary" />
              </marker>
              <marker
                id={`${markerPrefix}-arrow-parent`}
                viewBox="0 0 10 10"
                refX="8"
                refY="5"
                markerWidth="5.5"
                markerHeight="5.5"
                orient="auto-start-reverse"
              >
                <path
                  d="M 0 1 L 10 5 L 0 9 z"
                  className="fill-foreground/65"
                />
              </marker>
              <marker
                id={`${markerPrefix}-arrow-ref`}
                viewBox="0 0 10 10"
                refX="8"
                refY="5"
                markerWidth="5"
                markerHeight="5"
                orient="auto-start-reverse"
              >
                <path
                  d="M 0 1 L 10 5 L 0 9 z"
                  className="fill-muted-foreground/70"
                />
              </marker>
            </defs>

            <g
              transform={`translate(${transform.tx}, ${transform.ty}) scale(${transform.scale})`}
            >
              {/* Edges */}
              <g>
                {edges.map((edge) => {
                  const fromPos = positions[edge.fromDocument];
                  const toPos = positions[edge.toDocument];
                  if (!fromPos || !toPos) return null;

                  const dx = toPos.x - fromPos.x;
                  const dy = toPos.y - fromPos.y;
                  const dist = Math.hypot(dx, dy);
                  if (dist < 1) return null;

                  const ux = dx / dist;
                  const uy = dy / dist;
                  const startX = fromPos.x + ux * (fromPos.radius + 2);
                  const startY = fromPos.y + uy * (fromPos.radius + 2);
                  const endX = toPos.x - ux * (toPos.radius + 5);
                  const endY = toPos.y - uy * (toPos.radius + 5);

                  const isIncident =
                    spotlightId === null ||
                    edge.fromDocument === spotlightId ||
                    edge.toDocument === spotlightId;

                  return (
                    <g
                      key={edge.id}
                      className={cn(
                        "transition-opacity duration-150",
                        !isIncident && "opacity-15",
                      )}
                    >
                      <line
                        x1={startX}
                        y1={startY}
                        x2={endX}
                        y2={endY}
                        strokeWidth={
                          edge.linkType === "sequence"
                            ? 2.2
                            : edge.linkType === "parent_child"
                              ? 1.75
                              : 1.3
                        }
                        strokeDasharray={
                          edge.linkType === "references" ? "4 3" : undefined
                        }
                        markerEnd={edgeMarkerId(edge.linkType, markerPrefix)}
                        className={edgeStrokeClass(edge.linkType)}
                      />
                      {edge.label && isIncident && (
                        <text
                          x={(startX + endX) / 2}
                          y={(startY + endY) / 2 - 5}
                          textAnchor="middle"
                          className="pointer-events-none fill-muted-foreground text-[9px]"
                        >
                          {edge.label}
                        </text>
                      )}
                    </g>
                  );
                })}
              </g>

              {/* Nodes */}
              <g>
                {nodes.map((node) => {
                  const pos = positions[node.id];
                  if (!pos) return null;

                  const isSelected = selectedNode?.id === node.id;
                  const isSearchMatch = highlightedNodeIds.has(node.id);
                  const isConnected =
                    connectedNodeIds === null || connectedNodeIds.has(node.id);
                  const primaryTagColor = node.tags[0]?.color;
                  const fillClass = primaryTagColor
                    ? stageSvgFillClass(primaryTagColor)
                    : "fill-foreground/75";

                  return (
                    <g
                      key={node.id}
                      transform={`translate(${pos.x}, ${pos.y})`}
                      role="button"
                      tabIndex={0}
                      aria-label={`${node.title} (${node.kind}, ${node.inDegree + node.outDegree} links)${node.isOutdated ? ", outdated" : ""}`}
                      className={cn(
                        "cursor-pointer transition-opacity duration-150 focus:outline-none",
                        !isConnected && !isSearchMatch && "opacity-20",
                        node.isOutdated && isConnected && "opacity-60",
                      )}
                      onPointerDown={(e) => handleNodePointerDown(e, node.id)}
                      onPointerEnter={() => setHoveredNodeId(node.id)}
                      onPointerLeave={() =>
                        setHoveredNodeId((prev) =>
                          prev === node.id ? null : prev,
                        )
                      }
                      onDoubleClick={(e) => {
                        e.stopPropagation();
                        void navigate({
                          to: "/document/$documentId",
                          params: { documentId: String(node.id) },
                        });
                      }}
                      onKeyDown={(e) => handleNodeKeyDown(e, node.id)}
                    >
                      {/* Search highlight halo */}
                      {isSearchMatch && (
                        <circle
                          r={pos.radius + 7}
                          className="fill-primary/15 stroke-primary"
                          strokeWidth={1.75}
                        />
                      )}

                      {/* Selected ring */}
                      {isSelected && (
                        <circle
                          r={pos.radius + 4}
                          className="fill-none stroke-primary"
                          strokeWidth={2}
                        />
                      )}

                      {/* Outdated dashed ring */}
                      {node.isOutdated && (
                        <circle
                          r={pos.radius + 3}
                          className="fill-none stroke-muted-foreground"
                          strokeWidth={1.25}
                          strokeDasharray="3 2"
                        />
                      )}

                      {/* Node body: rounded square for PDF, circle for Markdown */}
                      {node.kind === "pdf" ? (
                        <rect
                          x={-pos.radius}
                          y={-pos.radius}
                          width={pos.radius * 2}
                          height={pos.radius * 2}
                          rx={4}
                          className={cn(
                            fillClass,
                            "stroke-background",
                          )}
                          strokeWidth={2}
                        />
                      ) : (
                        <circle
                          r={pos.radius}
                          className={cn(
                            fillClass,
                            "stroke-background",
                          )}
                          strokeWidth={2}
                        />
                      )}

                      {node.kind === "pdf" && (
                        <text
                          y={3}
                          textAnchor="middle"
                          className="pointer-events-none fill-background text-[7px] font-bold tracking-tight"
                        >
                          PDF
                        </text>
                      )}

                      {/* Node title label */}
                      <text
                        y={pos.radius + 14}
                        textAnchor="middle"
                        className={cn(
                          "pointer-events-none text-[11px]",
                          isSelected || isSearchMatch
                            ? "fill-foreground font-semibold"
                            : "fill-foreground/85 font-medium",
                        )}
                      >
                        {truncateNodeLabel(node.title)}
                      </text>
                    </g>
                  );
                })}
              </g>
            </g>
          </svg>
        )}

        {selectedNode && (
          <DocumentGraphInspector
            projectId={projectId}
            node={selectedNode}
            onClose={() => setSelectedNodeId(null)}
            onFocusNode={handleFocusNode}
            onOpenEditor={onOpenEditor}
          />
        )}
      </div>
    </div>
  );
}
