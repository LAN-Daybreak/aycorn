import type {
  KeyboardEvent as ReactKeyboardEvent,
  PointerEvent as ReactPointerEvent,
} from "react";
import type { DocumentGraphNode } from "@/features/documents/document-types";
import type { PointSnapshot } from "@/features/documents/graph/graph-geometry";
import { stageSvgFillClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

const truncateNodeLabel = (title: string): string => {
  const clean = title.trim() || "Untitled Document";
  return clean.length > 26 ? `${clean.slice(0, 25)}…` : clean;
};

/**
 * Focusable node glyphs: circle for Markdown, rounded square for PDF, with
 * rings for keyboard focus, selection, search matches, and outdated docs.
 */
export function GraphNodes({
  nodes,
  positions,
  selectedNodeId,
  highlightedNodeIds,
  connectedNodeIds,
  onNodePointerDown,
  onHoverChange,
  onNodeKeyDown,
}: {
  nodes: DocumentGraphNode[];
  positions: PointSnapshot;
  selectedNodeId: number | null;
  highlightedNodeIds: Set<number>;
  connectedNodeIds: Set<number> | null;
  onNodePointerDown: (
    e: ReactPointerEvent<SVGGElement>,
    nodeId: number,
  ) => void;
  onHoverChange: (nodeId: number | null) => void;
  onNodeKeyDown: (e: ReactKeyboardEvent<SVGGElement>, nodeId: number) => void;
}) {
  return (
    <g>
      {nodes.map((node) => {
        const pos = positions[node.id];
        if (!pos) return null;

        const isSelected = selectedNodeId === node.id;
        const isSearchMatch = highlightedNodeIds.has(node.id);
        const isConnected =
          connectedNodeIds === null || connectedNodeIds.has(node.id);
        const primaryTagColor = node.tags[0]?.color;
        const fillClass = primaryTagColor
          ? stageSvgFillClass(primaryTagColor)
          : "fill-foreground/75";
        const bodyClass = cn(fillClass, "stroke-background");

        return (
          <g
            key={node.id}
            transform={`translate(${pos.x}, ${pos.y})`}
            role="button"
            tabIndex={0}
            aria-label={`${node.title || "Untitled Document"} (${node.kind}, ${node.inDegree + node.outDegree} links)${node.isOutdated ? ", outdated" : ""}`}
            aria-pressed={isSelected}
            className={cn(
              "group cursor-pointer outline-none transition-opacity duration-150",
              !isConnected && !isSearchMatch && "opacity-20",
              node.isOutdated && isConnected && "opacity-60",
            )}
            onPointerDown={(e) => onNodePointerDown(e, node.id)}
            onPointerEnter={() => onHoverChange(node.id)}
            onPointerLeave={() => onHoverChange(null)}
            onKeyDown={(e) => onNodeKeyDown(e, node.id)}
          >
            {/* Keyboard focus ring (outline doesn't render on svg <g>) */}
            <circle
              r={pos.radius + 9}
              className="fill-none stroke-ring opacity-0 group-focus-visible:opacity-100"
              strokeWidth={2.5}
            />

            {isSearchMatch && (
              <circle
                r={pos.radius + 7}
                className="fill-primary/15 stroke-primary"
                strokeWidth={1.75}
              />
            )}

            {isSelected && (
              <circle
                r={pos.radius + 4}
                className="fill-none stroke-primary"
                strokeWidth={2}
              />
            )}

            {node.isOutdated && (
              <circle
                r={pos.radius + 3}
                className="fill-none stroke-muted-foreground"
                strokeWidth={1.25}
                strokeDasharray="3 2"
              />
            )}

            {node.kind === "pdf" ? (
              <>
                <rect
                  x={-pos.radius}
                  y={-pos.radius}
                  width={pos.radius * 2}
                  height={pos.radius * 2}
                  rx={4}
                  className={bodyClass}
                  strokeWidth={2}
                />
                <text
                  y={3}
                  textAnchor="middle"
                  className="pointer-events-none fill-background text-[7px] font-bold tracking-tight"
                >
                  PDF
                </text>
              </>
            ) : (
              <circle r={pos.radius} className={bodyClass} strokeWidth={2} />
            )}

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
  );
}
