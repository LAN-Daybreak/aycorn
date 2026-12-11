import type { DocumentGraphEdge } from "@/features/documents/document-types";

export type NodePoint = { x: number; y: number; radius: number };
export type PointSnapshot = Record<number, NodePoint>;

/** Distance between neighbouring curves when several edges join one pair. */
const PARALLEL_EDGE_SPACING = 22;

/**
 * Perpendicular offset per edge id so several edges between the same pair of
 * documents (either direction) fan out as distinct curves instead of stacking.
 * Offsets are measured against the edge's own direction, so opposite edges get
 * mirrored signs and still land on different sides.
 */
export const computeEdgeOffsets = (
  edges: DocumentGraphEdge[],
): Map<number, number> => {
  const groups = new Map<string, DocumentGraphEdge[]>();
  for (const edge of edges) {
    const lo = Math.min(edge.fromDocument, edge.toDocument);
    const hi = Math.max(edge.fromDocument, edge.toDocument);
    const key = `${lo}-${hi}`;
    const group = groups.get(key);
    if (group) group.push(edge);
    else groups.set(key, [edge]);
  }

  const offsets = new Map<number, number>();
  for (const group of groups.values()) {
    const center = (group.length - 1) / 2;
    group
      .sort((a, b) => a.id - b.id)
      .forEach((edge, index) => {
        const offset = (index - center) * PARALLEL_EDGE_SPACING;
        const canonical = edge.fromDocument < edge.toDocument;
        offsets.set(edge.id, canonical ? offset : -offset);
      });
  }
  return offsets;
};

export type EdgeGeometry = { d: string; labelX: number; labelY: number };

/**
 * SVG path from `from` to `to`, trimmed to the node rims so arrowheads stay
 * visible. A non-zero offset bends it into a quadratic curve whose apex sits
 * `offset` px from the straight line.
 */
export const edgeGeometry = (
  from: NodePoint,
  to: NodePoint,
  offset: number,
): EdgeGeometry | null => {
  const dx = to.x - from.x;
  const dy = to.y - from.y;
  const dist = Math.hypot(dx, dy);
  if (dist < 1) return null;

  // Control point: apex of a quadratic curve is halfway to its control point.
  const cx = (from.x + to.x) / 2 + (-dy / dist) * offset * 2;
  const cy = (from.y + to.y) / 2 + (dx / dist) * offset * 2;

  const towards = (p: NodePoint, gap: number) => {
    const vx = cx - p.x;
    const vy = cy - p.y;
    const len = Math.hypot(vx, vy) || 1;
    return {
      x: p.x + (vx / len) * (p.radius + gap),
      y: p.y + (vy / len) * (p.radius + gap),
    };
  };
  const start = towards(from, 2);
  const end = towards(to, 5);

  return {
    d:
      offset === 0
        ? `M ${start.x} ${start.y} L ${end.x} ${end.y}`
        : `M ${start.x} ${start.y} Q ${cx} ${cy} ${end.x} ${end.y}`,
    labelX: 0.25 * start.x + 0.5 * cx + 0.25 * end.x,
    labelY: 0.25 * start.y + 0.5 * cy + 0.25 * end.y - 5,
  };
};
