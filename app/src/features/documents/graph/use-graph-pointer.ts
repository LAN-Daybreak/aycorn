import {
  useRef,
  type PointerEvent as ReactPointerEvent,
  type RefObject,
} from "react";
import type {
  GraphNodeLayout,
  GraphTransform,
} from "@/features/documents/graph/force-layout";

/** Movement (px) before a press becomes a drag rather than a click. */
const DRAG_THRESHOLD = 4;
/** Max gap (ms) between two taps on the same node to count as a double-tap. */
const DOUBLE_TAP_MS = 350;

type DragState =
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
    };

/**
 * Pointer interactions for the graph canvas: background drag pans, node drag
 * moves (and pins) the node, a click selects, and a double-tap opens.
 *
 * Pointer capture is taken only once a press passes the drag threshold, so
 * plain clicks keep their real target and double-taps are detected here
 * (dblclick is unreliable once capture retargets events to the svg).
 */
export function useGraphPointer({
  layoutRef,
  transformRef,
  panTo,
  pinNode,
  moveNode,
  onSelect,
  onOpen,
}: {
  layoutRef: RefObject<Map<number, GraphNodeLayout>>;
  transformRef: RefObject<GraphTransform>;
  panTo: (tx: number, ty: number) => void;
  pinNode: (nodeId: number | null) => void;
  moveNode: (nodeId: number, x: number, y: number) => void;
  onSelect: (nodeId: number | null) => void;
  onOpen: (nodeId: number) => void;
}) {
  const dragRef = useRef<DragState | null>(null);
  const lastTapRef = useRef<{ nodeId: number; time: number } | null>(null);

  const onBackgroundPointerDown = (e: ReactPointerEvent<SVGSVGElement>) => {
    if (e.button !== 0) return;
    dragRef.current = {
      mode: "pan",
      pointerId: e.pointerId,
      startClientX: e.clientX,
      startClientY: e.clientY,
      startTx: transformRef.current.tx,
      startTy: transformRef.current.ty,
      moved: false,
    };
  };

  const onNodePointerDown = (
    e: ReactPointerEvent<SVGGElement>,
    nodeId: number,
  ) => {
    if (e.button !== 0) return;
    e.stopPropagation();
    const node = layoutRef.current.get(nodeId);
    if (!node) return;
    dragRef.current = {
      mode: "node",
      pointerId: e.pointerId,
      nodeId,
      startClientX: e.clientX,
      startClientY: e.clientY,
      startNodeX: node.x,
      startNodeY: node.y,
      moved: false,
    };
  };

  const onPointerMove = (e: ReactPointerEvent<SVGSVGElement>) => {
    const drag = dragRef.current;
    if (!drag || drag.pointerId !== e.pointerId) return;
    const dx = e.clientX - drag.startClientX;
    const dy = e.clientY - drag.startClientY;
    if (!drag.moved) {
      if (Math.hypot(dx, dy) <= DRAG_THRESHOLD) return;
      drag.moved = true;
      e.currentTarget.setPointerCapture(e.pointerId);
      if (drag.mode === "node") pinNode(drag.nodeId);
    }

    if (drag.mode === "pan") {
      panTo(drag.startTx + dx, drag.startTy + dy);
      return;
    }
    const scale = transformRef.current.scale || 1;
    moveNode(
      drag.nodeId,
      drag.startNodeX + dx / scale,
      drag.startNodeY + dy / scale,
    );
  };

  const endDrag = (e: ReactPointerEvent<SVGSVGElement>) => {
    const drag = dragRef.current;
    if (!drag || drag.pointerId !== e.pointerId) return null;
    dragRef.current = null;
    if (e.currentTarget.hasPointerCapture(e.pointerId)) {
      e.currentTarget.releasePointerCapture(e.pointerId);
    }
    if (drag.mode === "node" && drag.moved) pinNode(null);
    return drag;
  };

  const onPointerUp = (e: ReactPointerEvent<SVGSVGElement>) => {
    const drag = endDrag(e);
    if (!drag || drag.moved) return;

    if (drag.mode === "pan") {
      lastTapRef.current = null;
      onSelect(null);
      return;
    }
    const last = lastTapRef.current;
    if (
      last &&
      last.nodeId === drag.nodeId &&
      e.timeStamp - last.time < DOUBLE_TAP_MS
    ) {
      lastTapRef.current = null;
      onOpen(drag.nodeId);
      return;
    }
    lastTapRef.current = { nodeId: drag.nodeId, time: e.timeStamp };
    onSelect(drag.nodeId);
  };

  const onPointerCancel = (e: ReactPointerEvent<SVGSVGElement>) => {
    endDrag(e);
  };

  return {
    onBackgroundPointerDown,
    onNodePointerDown,
    onPointerMove,
    onPointerUp,
    onPointerCancel,
  };
}
