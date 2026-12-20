import type {
  DocumentGraphEdge,
  DocumentGraphNode,
  DocumentLinkType,
} from "@/features/documents/document-types";

export type GraphNodeLayout = {
  id: number;
  x: number;
  y: number;
  vx: number;
  vy: number;
  radius: number;
};

export type GraphTransform = {
  tx: number;
  ty: number;
  scale: number;
};

const GOLDEN_ANGLE = Math.PI * (3 - Math.sqrt(5));
const REPULSION_STRENGTH = 13500;
const GRAVITY_STRENGTH = 0.01;
const DAMPING = 0.82;
const MAX_SPEED = 24;
const MIN_DIST = 6;
// Approximate bounding envelope for a node + its centered label below it so
// closely linked nodes don't stack labels on top of each other.
const LABEL_BOX_X = 156;
const LABEL_BOX_Y = 68;
export const GRAPH_SETTLE_ENERGY = 0.04;
export const GRAPH_MIN_SCALE = 0.25;
export const GRAPH_MAX_SCALE = 2.5;

const EDGE_SPRING: Record<
  DocumentLinkType,
  { length: number; stiffness: number }
> = {
  sequence: { length: 185, stiffness: 0.055 },
  parent_child: { length: 195, stiffness: 0.05 },
  relates_to: { length: 225, stiffness: 0.032 },
  references: { length: 235, stiffness: 0.028 },
};

export const computeNodeRadius = (
  inDegree: number,
  outDegree: number,
): number =>
  10 + Math.min(11, Math.sqrt(Math.max(0, inDegree + outDegree)) * 3.4);

export const initForceLayout = (
  nodes: DocumentGraphNode[],
  previous?: Map<number, GraphNodeLayout>,
): Map<number, GraphNodeLayout> => {
  const sorted = [...nodes].sort((a, b) => a.id - b.id);
  const next = new Map<number, GraphNodeLayout>();

  if (sorted.length === 0) {
    return next;
  }

  sorted.forEach((node, index) => {
    const radius = computeNodeRadius(node.inDegree, node.outDegree);
    const existing = previous?.get(node.id);
    if (
      existing &&
      Number.isFinite(existing.x) &&
      Number.isFinite(existing.y)
    ) {
      next.set(node.id, {
        id: node.id,
        x: existing.x,
        y: existing.y,
        vx: 0,
        vy: 0,
        radius,
      });
      return;
    }

    if (sorted.length === 1) {
      next.set(node.id, { id: node.id, x: 0, y: 0, vx: 0, vy: 0, radius });
      return;
    }

    const r = 96 * Math.sqrt(index + 1);
    const angle = index * GOLDEN_ANGLE;
    next.set(node.id, {
      id: node.id,
      x: Math.cos(angle) * r,
      y: Math.sin(angle) * r,
      vx: 0,
      vy: 0,
      radius,
    });
  });

  return next;
};

/**
 * Advances the simulation by one step in place and returns total kinetic energy.
 */
export const stepForceLayout = (
  layout: Map<number, GraphNodeLayout>,
  edges: DocumentGraphEdge[],
  pinnedId: number | null,
): number => {
  const list = Array.from(layout.values());
  const count = list.length;
  if (count <= 1) {
    if (count === 1) {
      list[0].vx = 0;
      list[0].vy = 0;
    }
    return 0;
  }

  const fx = new Float64Array(count);
  const fy = new Float64Array(count);
  const idxById = new Map<number, number>();
  for (let i = 0; i < count; i++) {
    idxById.set(list[i].id, i);
  }

  // Pairwise repulsion.
  for (let i = 0; i < count; i++) {
    const a = list[i];
    for (let j = i + 1; j < count; j++) {
      const b = list[j];
      let dx = b.x - a.x;
      let dy = b.y - a.y;
      let distSq = dx * dx + dy * dy;
      if (distSq < 1e-4) {
        const angle = ((a.id * 31 + b.id * 17) % 360) * (Math.PI / 180);
        dx = Math.cos(angle) * MIN_DIST;
        dy = Math.sin(angle) * MIN_DIST;
        distSq = MIN_DIST * MIN_DIST;
      }
      const dist = Math.max(Math.sqrt(distSq), MIN_DIST);
      const minSpacing = a.radius + b.radius + 64;
      const force =
        REPULSION_STRENGTH / (dist * dist) +
        (dist < minSpacing ? (minSpacing - dist) * 0.28 : 0);
      const nx = dx / dist;
      const ny = dy / dist;
      fx[i] -= nx * force;
      fy[i] -= ny * force;
      fx[j] += nx * force;
      fy[j] += ny * force;

      // Extra anisotropic separation when node label envelopes overlap.
      const overlapX = LABEL_BOX_X - Math.abs(dx);
      const overlapY = LABEL_BOX_Y - Math.abs(dy);
      if (overlapX > 0 && overlapY > 0) {
        if (overlapX < overlapY) {
          const pushX = (dx >= 0 ? 1 : -1) * overlapX * 0.14;
          fx[i] -= pushX;
          fx[j] += pushX;
        } else {
          const pushY = (dy >= 0 ? 1 : -1) * overlapY * 0.18;
          fy[i] -= pushY;
          fy[j] += pushY;
        }
      }
    }
  }

  // Spring attraction along edges.
  for (const edge of edges) {
    const ai = idxById.get(edge.fromDocument);
    const bi = idxById.get(edge.toDocument);
    if (ai === undefined || bi === undefined || ai === bi) continue;
    const a = list[ai];
    const b = list[bi];
    const dx = b.x - a.x;
    const dy = b.y - a.y;
    const dist = Math.max(Math.sqrt(dx * dx + dy * dy), 1);
    const spring = EDGE_SPRING[edge.linkType] ?? EDGE_SPRING.relates_to;
    const force = (dist - spring.length) * spring.stiffness;
    const nx = dx / dist;
    const ny = dy / dist;
    fx[ai] += nx * force;
    fy[ai] += ny * force;
    fx[bi] -= nx * force;
    fy[bi] -= ny * force;
  }

  // Gentle gravity toward origin + velocity integration.
  let energy = 0;
  for (let i = 0; i < count; i++) {
    const node = list[i];
    if (node.id === pinnedId) {
      node.vx = 0;
      node.vy = 0;
      continue;
    }

    fx[i] -= node.x * GRAVITY_STRENGTH;
    fy[i] -= node.y * GRAVITY_STRENGTH;

    let vx = (node.vx + fx[i]) * DAMPING;
    let vy = (node.vy + fy[i]) * DAMPING;
    const speed = Math.hypot(vx, vy);
    if (speed > MAX_SPEED) {
      const ratio = MAX_SPEED / speed;
      vx *= ratio;
      vy *= ratio;
    }

    const nextX = node.x + vx;
    const nextY = node.y + vy;
    if (Number.isFinite(nextX) && Number.isFinite(nextY)) {
      node.vx = vx;
      node.vy = vy;
      node.x = nextX;
      node.y = nextY;
      energy += vx * vx + vy * vy;
    } else {
      node.vx = 0;
      node.vy = 0;
    }
  }

  return energy;
};

export const warmForceLayout = (
  layout: Map<number, GraphNodeLayout>,
  edges: DocumentGraphEdge[],
  maxTicks = 120,
): number => {
  let energy = 0;
  for (let tick = 0; tick < maxTicks; tick++) {
    energy = stepForceLayout(layout, edges, null);
    if (energy < GRAPH_SETTLE_ENERGY) {
      break;
    }
  }
  return energy;
};

export const computeFitTransform = (
  layout: Map<number, GraphNodeLayout>,
  width: number,
  height: number,
  padding = 72,
): GraphTransform => {
  const safeW = width > 0 ? width : 800;
  const safeH = height > 0 ? height : 520;
  if (layout.size === 0) {
    return { tx: safeW / 2, ty: safeH / 2, scale: 1 };
  }

  let minX = Infinity;
  let maxX = -Infinity;
  let minY = Infinity;
  let maxY = -Infinity;

  for (const node of layout.values()) {
    if (!Number.isFinite(node.x) || !Number.isFinite(node.y)) continue;
    minX = Math.min(minX, node.x - node.radius - 92);
    maxX = Math.max(maxX, node.x + node.radius + 92);
    minY = Math.min(minY, node.y - node.radius - 28);
    maxY = Math.max(maxY, node.y + node.radius + 44);
  }

  if (!Number.isFinite(minX) || !Number.isFinite(maxX)) {
    return { tx: safeW / 2, ty: safeH / 2, scale: 1 };
  }

  const spanX = Math.max(maxX - minX, 120);
  const spanY = Math.max(maxY - minY, 120);
  const availW = Math.max(safeW - padding * 2, 120);
  const availH = Math.max(safeH - padding * 2, 120);
  const scale = Math.min(
    1.35,
    Math.max(GRAPH_MIN_SCALE, Math.min(availW / spanX, availH / spanY)),
  );
  const cx = (minX + maxX) / 2;
  const cy = (minY + maxY) / 2;

  return {
    tx: safeW / 2 - cx * scale,
    ty: safeH / 2 - cy * scale,
    scale,
  };
};
