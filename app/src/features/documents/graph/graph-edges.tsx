import { useMemo } from "react";
import type {
  DocumentGraphEdge,
  DocumentLinkType,
} from "@/features/documents/document-types";
import {
  computeEdgeOffsets,
  edgeGeometry,
  type PointSnapshot,
} from "@/features/documents/graph/graph-geometry";
import { cn } from "@/lib/utils";

const EDGE_STYLE: Record<
  DocumentLinkType,
  { stroke: string; fill: string; width: number; dash?: string; arrow: boolean }
> = {
  sequence: {
    stroke: "stroke-primary",
    fill: "fill-primary",
    width: 2.2,
    arrow: true,
  },
  parent_child: {
    stroke: "stroke-foreground/65",
    fill: "fill-foreground/65",
    width: 1.75,
    arrow: true,
  },
  references: {
    stroke: "stroke-muted-foreground/70",
    fill: "fill-muted-foreground/70",
    width: 1.3,
    dash: "4 3",
    arrow: true,
  },
  relates_to: {
    stroke: "stroke-muted-foreground/50",
    fill: "fill-muted-foreground/50",
    width: 1.3,
    arrow: false,
  },
};

const LINK_TYPES = Object.keys(EDGE_STYLE) as DocumentLinkType[];

/** Arrowhead markers plus one (possibly curved) path per edge. */
export function GraphEdges({
  edges,
  positions,
  spotlightId,
  markerPrefix,
}: {
  edges: DocumentGraphEdge[];
  positions: PointSnapshot;
  spotlightId: number | null;
  markerPrefix: string;
}) {
  const offsets = useMemo(() => computeEdgeOffsets(edges), [edges]);

  return (
    <>
      <defs>
        {LINK_TYPES.filter((lt) => EDGE_STYLE[lt].arrow).map((lt) => (
          <marker
            key={lt}
            id={`${markerPrefix}-arrow-${lt}`}
            viewBox="0 0 10 10"
            refX="8"
            refY="5"
            markerWidth="6"
            markerHeight="6"
            orient="auto-start-reverse"
          >
            <path d="M 0 1 L 10 5 L 0 9 z" className={EDGE_STYLE[lt].fill} />
          </marker>
        ))}
      </defs>

      <g>
        {edges.map((edge) => {
          const from = positions[edge.fromDocument];
          const to = positions[edge.toDocument];
          if (!from || !to) return null;
          const geometry = edgeGeometry(from, to, offsets.get(edge.id) ?? 0);
          if (!geometry) return null;

          const style = EDGE_STYLE[edge.linkType];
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
              <path
                d={geometry.d}
                fill="none"
                strokeWidth={style.width}
                strokeDasharray={style.dash}
                markerEnd={
                  style.arrow
                    ? `url(#${markerPrefix}-arrow-${edge.linkType})`
                    : undefined
                }
                className={style.stroke}
              />
              {edge.label && isIncident && (
                <text
                  x={geometry.labelX}
                  y={geometry.labelY}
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
    </>
  );
}
