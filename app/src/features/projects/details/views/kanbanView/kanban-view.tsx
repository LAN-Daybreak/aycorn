import {
  DndContext,
  DragOverlay,
  KeyboardCode,
  KeyboardSensor,
  PointerSensor,
  TouchSensor,
  useSensor,
  useSensors,
  type Announcements,
  type DragEndEvent,
  type DragStartEvent,
  type DropAnimation,
  type KeyboardCoordinateGetter,
  type UniqueIdentifier,
} from "@dnd-kit/core";
import { CSS } from "@dnd-kit/utilities";
import { KanbanColumn } from "@/features/projects/details/views/kanbanView/kanban-column";
import { ViewHeaderControls } from "@/features/projects/details/views/view-header-controls";
import { useCallback, useContext, useRef, useState } from "react";
import type { ChecklistTask, Task } from "@/types/types";
import { KanbanItem } from "./kanban-item";
import { useTaskMutation } from "@/queries/useTaskMutation";
import { ProjectContext } from "@/contexts/project-context";
import { useSharedSelection } from "@/hooks/useSelection";
import { toast } from "sonner";
import { stageDisplayName } from "@/features/stage/stage-name";

// Kanban cards are plain draggables (not sortable), so
// sortableKeyboardCoordinates can't resolve a target; Left/Right jump to the
// nearest stage column in that direction and stop at the first/last column.
const kanbanKeyboardCoordinates: KeyboardCoordinateGetter = (
  event,
  { context: { collisionRect, droppableRects, droppableContainers, over } },
) => {
  const direction =
    event.code === KeyboardCode.Right
      ? 1
      : event.code === KeyboardCode.Left
        ? -1
        : 0;
  if (direction === 0) return undefined;
  event.preventDefault();
  if (!collisionRect) return undefined;

  const fromLeft =
    (over ? droppableRects.get(over.id)?.left : undefined) ??
    collisionRect.left;
  let target: { left: number; top: number } | undefined;
  for (const container of droppableContainers.getEnabled()) {
    const rect = droppableRects.get(container.id);
    if (!rect) continue;
    const distance = (rect.left - fromLeft) * direction;
    if (
      distance > 0 &&
      (!target || distance < (target.left - fromLeft) * direction)
    ) {
      target = rect;
    }
  }
  return target ? { x: target.left, y: target.top } : undefined;
};

const overlayDropAnimation: DropAnimation = {
  duration: 200,
  easing: "ease-out",
  keyframes({ transform }) {
    const initial = CSS.Transform.toString(transform.initial);
    return [
      { opacity: "1", transform: initial },
      { opacity: "0", transform: `${initial} scale(0.95)` },
    ];
  },
};

export function KanbanView({
  setTaskDrawerOpen,
}: {
  setTaskDrawerOpen: (open: boolean) => void;
}) {
  const { Project, Tasks, Stages } = useContext(ProjectContext);
  const { update, bulkUpdate } = useTaskMutation(Project.ID);

  const [draggedTask, setDraggedTask] = useState<ChecklistTask | null>(null);
  const scrollContainerRef = useRef<HTMLDivElement>(null);

  const preserveScroll = useCallback(() => {
    const el = scrollContainerRef.current;
    if (!el) return;
    const scrollLeft = el.scrollLeft;
    requestAnimationFrame(() => {
      el.scrollLeft = scrollLeft;
    });
  }, []);

  const [lastDrop, setLastDrop] = useState<{
    taskIds: Set<number>;
    animClass: string;
  } | null>(null);

  const setDropAnimation = (
    taskIds: Set<number>,
    sourceStageId: number,
    destStageId: number,
  ) => {
    const sourceIdx = Stages.findIndex((s) => s.ID === sourceStageId);
    const destIdx = Stages.findIndex((s) => s.ID === destStageId);
    const animClass =
      sourceIdx < destIdx
        ? "animate-in fade-in slide-in-from-left-3 duration-200"
        : "animate-in fade-in slide-in-from-right-3 duration-200";
    setLastDrop({ taskIds, animClass });
    setTimeout(() => setLastDrop(null), 300);
  };

  const { getItemProps, wrapDragStart, wrapDragEnd } = useSharedSelection();

  const taskLabel = (id: UniqueIdentifier) =>
    Tasks.find((t) => t.ID.toString() === id.toString())?.Name ||
    "Untitled task";
  const stageLabel = (id: UniqueIdentifier) => {
    const stage = Stages.find((s) => s.ID === Number(id));
    return stage ? stageDisplayName(stage) : "stage";
  };
  const announcements: Announcements = {
    onDragStart: ({ active }) => `Picked up ${taskLabel(active.id)}.`,
    onDragOver: ({ active, over }) =>
      over
        ? `${taskLabel(active.id)} is over ${stageLabel(over.id)}.`
        : `${taskLabel(active.id)} is not over a stage.`,
    onDragEnd: ({ active, over }) =>
      over
        ? `${taskLabel(active.id)} was dropped in ${stageLabel(over.id)}.`
        : `${taskLabel(active.id)} was dropped outside any stage.`,
    onDragCancel: ({ active }) =>
      `Moving ${taskLabel(active.id)} was cancelled.`,
  };

  const handleWrappedDragEnd = wrapDragEnd(
    (e: DragEndEvent) => {
      const overId = e.over?.id;
      if (overId === undefined) {
        setDraggedTask(null);
        return;
      }
      const newStage = Number(overId);
      if (draggedTask && newStage !== draggedTask.Stage) {
        setDropAnimation(
          new Set([draggedTask.ID]),
          draggedTask.Stage,
          newStage,
        );
        update.mutate({
          ...draggedTask,
          Stage: newStage,
        } as Task);
      }
      setDraggedTask(null);
    },
    (ids, over) => {
      const sourceStageId = draggedTask?.Stage;
      setDraggedTask(null);
      if (!over) return;
      const newStage = Number(over.id);
      const movingTasks = Tasks.filter(
        (t) => ids.has(t.ID.toString()) && t.Stage !== newStage,
      );
      if (movingTasks.length === 0) return;
      if (sourceStageId !== undefined) {
        setDropAnimation(
          new Set(movingTasks.map((t) => t.ID)),
          sourceStageId,
          newStage,
        );
      }
      const stageName = stageLabel(newStage);
      bulkUpdate.mutate(
        { tasks: movingTasks, changes: { Stage: newStage } },
        {
          onSuccess: (result) =>
            toast(
              `Moved ${result.success} task${result.success !== 1 ? "s" : ""} to ${stageName}.`,
            ),
          onError: () => toast.error("Failed moving tasks."),
        },
      );
    },
  );

  // A keyboard-dropped card remounts in its new column, so dnd-kit's focus
  // restore misses it; refocus the remounted card once it renders.
  const refocusAfterKeyboardDrop = (e: DragEndEvent) => {
    const original = e.activatorEvent.target;
    if (!(e.activatorEvent instanceof KeyboardEvent) || !e.over) return;
    let frames = 0;
    const attempt = () => {
      const card = scrollContainerRef.current?.querySelector<HTMLElement>(
        `[data-task-card][data-id="${e.active.id}"]`,
      );
      if (card && card !== original) card.focus({ preventScroll: true });
      else if (frames++ < 30) requestAnimationFrame(attempt);
    };
    requestAnimationFrame(attempt);
  };

  const handleDragEnd = (e: DragEndEvent) => {
    preserveScroll();
    refocusAfterKeyboardDrop(e);
    handleWrappedDragEnd(e);
  };

  const handleDragStart = wrapDragStart((e: DragStartEvent) => {
    setDraggedTask(
      (e.active.data?.current?.task as ChecklistTask | null) ?? null,
    );
  });

  const handleDragCancel = () => {
    setDraggedTask(null);
  };

  const sensors = useSensors(
    useSensor(PointerSensor, {
      activationConstraint: { distance: 8 },
    }),
    useSensor(TouchSensor, {
      // Long press (300ms) on the drag handle to distinguish drag from scroll/tap.
      // Tolerance is kept at 3px — below the browser's ~4px scroll-commit threshold —
      // so event.cancelable stays true when drag activates, letting preventDefault work.
      // Future context menu: detect onDragEnd with over===null + minimal movement.
      activationConstraint: { delay: 300, tolerance: 3 },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: kanbanKeyboardCoordinates,
    }),
  );

  return (
    <div className="h-full overflow-visible min-h-0 flex flex-col gap-2">
      <ViewHeaderControls setTaskDrawerOpen={setTaskDrawerOpen} />

      <DndContext
        sensors={sensors}
        accessibility={{ announcements }}
        onDragStart={handleDragStart}
        onDragEnd={handleDragEnd}
        onDragCancel={handleDragCancel}
      >
        <div
          ref={scrollContainerRef}
          className="flex gap-2 h-full min-h-0 min-w-0 overflow-x-auto"
        >
          {Stages.map((stage) => (
            <KanbanColumn
              key={stage.ID}
              stage={stage}
              getItemProps={getItemProps}
              lastDrop={lastDrop}
              setTaskDrawerOpen={setTaskDrawerOpen}
            />
          ))}
        </div>

        <DragOverlay dropAnimation={overlayDropAnimation}>
          {draggedTask && <KanbanItem task={draggedTask} />}
        </DragOverlay>
      </DndContext>
    </div>
  );
}
