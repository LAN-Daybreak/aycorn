import { useCallback, useEffect, useRef, useState } from "react";
import type {
  DocumentGraphEdge,
  DocumentGraphNode,
} from "@/features/documents/document-types";
import {
  GRAPH_SETTLE_ENERGY,
  initForceLayout,
  stepForceLayout,
  warmForceLayout,
  type GraphNodeLayout,
} from "@/features/documents/graph/force-layout";
import type { PointSnapshot } from "@/features/documents/graph/graph-geometry";

const WARM_TICKS = 120;
const MAX_ANIMATION_TICKS = 240;

const snapshotLayout = (
  layout: Map<number, GraphNodeLayout>,
): PointSnapshot => {
  const out: PointSnapshot = {};
  for (const node of layout.values()) {
    out[node.id] = { x: node.x, y: node.y, radius: node.radius };
  }
  return out;
};

/**
 * Runs the force-directed layout for the visible graph. The mutable layout
 * lives in a ref; `positions` is a per-frame snapshot for rendering.
 * `onLayoutReady` fires once each time the node/edge set is (re)laid out.
 */
export function useForceSimulation(
  nodes: DocumentGraphNode[],
  edges: DocumentGraphEdge[],
  onLayoutReady: (layout: Map<number, GraphNodeLayout>) => void,
) {
  const layoutRef = useRef<Map<number, GraphNodeLayout>>(new Map());
  const edgesRef = useRef(edges);
  const rafRef = useRef<number | null>(null);
  const pinnedNodeIdRef = useRef<number | null>(null);
  const onLayoutReadyRef = useRef(onLayoutReady);
  const [positions, setPositions] = useState<PointSnapshot>({});

  useEffect(() => {
    edgesRef.current = edges;
    onLayoutReadyRef.current = onLayoutReady;
  });

  const stop = useCallback(() => {
    if (rafRef.current !== null) {
      cancelAnimationFrame(rafRef.current);
      rafRef.current = null;
    }
  }, []);

  const kick = useCallback(() => {
    if (rafRef.current !== null) return;
    let remainingTicks = MAX_ANIMATION_TICKS;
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
      rafRef.current = keepRunning ? requestAnimationFrame(tick) : null;
    };
    rafRef.current = requestAnimationFrame(tick);
  }, []);

  const applyLayout = useCallback(
    (layout: Map<number, GraphNodeLayout>) => {
      stop();
      warmForceLayout(layout, edgesRef.current, WARM_TICKS);
      layoutRef.current = layout;
      rafRef.current = requestAnimationFrame(() => {
        rafRef.current = null;
        setPositions(snapshotLayout(layout));
        onLayoutReadyRef.current(layout);
        if (layout.size > 1) kick();
      });
    },
    [kick, stop],
  );

  // Re-lay out whenever the visible node or edge set changes, keeping the
  // positions of nodes that were already placed.
  useEffect(() => {
    edgesRef.current = edges;
    applyLayout(initForceLayout(nodes, layoutRef.current));
    return stop;
  }, [nodes, edges, applyLayout, stop]);

  /** Discards all positions and lays the graph out from scratch. */
  const resetLayout = useCallback(
    () => applyLayout(initForceLayout(nodes)),
    [applyLayout, nodes],
  );

  /** Pins a node while it is dragged (null releases it) and keeps simulating. */
  const pinNode = useCallback(
    (nodeId: number | null) => {
      pinnedNodeIdRef.current = nodeId;
      kick();
    },
    [kick],
  );

  const moveNode = useCallback((nodeId: number, x: number, y: number) => {
    const node = layoutRef.current.get(nodeId);
    if (!node) return;
    node.x = x;
    node.y = y;
    node.vx = 0;
    node.vy = 0;
    setPositions(snapshotLayout(layoutRef.current));
  }, []);

  return { positions, layoutRef, resetLayout, pinNode, moveNode };
}
