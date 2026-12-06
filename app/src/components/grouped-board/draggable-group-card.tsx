import type React from "react";
import { useDraggable } from "@dnd-kit/core";
import { GripVertical } from "lucide-react";
import { useSharedSelection } from "@/hooks/useSelection";

type DragListeners = Record<string, (e: React.SyntheticEvent) => void>;

export type DraggableCardBindings = {
  dragRef: (node: HTMLElement | null) => void;
  dragStyle: React.CSSProperties;
  dragAttributes: Record<string, unknown>;
  itemProps: ReturnType<ReturnType<typeof useSharedSelection>["getItemProps"]>;
  dragHandle: React.ReactNode;
};

type Props = {
  dragId: string;
  dragData: Record<string, unknown>;
  handleAriaLabel: string;
  stopHandleClick?: boolean;
  children: (bindings: DraggableCardBindings) => React.ReactNode;
};

/**
 * Shared draggable wrapper for grouped board cards.
 * Desktop drags the whole card; touch devices drag only via the mobile grip handle.
 */
export function DraggableGroupCard({
  dragId,
  dragData,
  handleAriaLabel,
  stopHandleClick = false,
  children,
}: Props) {
  const { getItemProps } = useSharedSelection();
  const { attributes, listeners, setNodeRef, isDragging } = useDraggable({
    id: dragId,
    data: dragData,
  });

  const { onTouchStart, ...pointerListeners } = (listeners ?? {}) as {
    onTouchStart?: React.TouchEventHandler;
  } & DragListeners;

  const itemProps = getItemProps(dragId, { listeners: pointerListeners });

  const dragHandle = (
    <button
      type="button"
      data-drag-handle=""
      aria-label={handleAriaLabel}
      onTouchStart={onTouchStart}
      onClick={
        stopHandleClick
          ? (e) => {
              e.stopPropagation();
              e.preventDefault();
            }
          : undefined
      }
      style={{ touchAction: "none" }}
      className="hidden pointer-coarse:flex cursor-grab text-muted-foreground p-1 rounded hover:bg-accent"
    >
      <GripVertical className="size-4" />
    </button>
  );

  return (
    <>
      {children({
        dragRef: setNodeRef,
        dragStyle: { opacity: isDragging ? 0.4 : 1 },
        dragAttributes: attributes as unknown as Record<string, unknown>,
        itemProps,
        dragHandle,
      })}
    </>
  );
}
