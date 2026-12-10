import type {
  CSSProperties,
  KeyboardEventHandler,
  TouchEventHandler,
} from "react";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { ChevronRightIcon, GripVertical, LandPlot, User } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemFooter,
  ItemMedia,
} from "@/components/ui/item";
import { ListViewTaskName } from "@/features/projects/details/views/listView/list-view/list-view-task-name";
import TaskEditorDrawer from "@/features/task/task-editor-drawer";
import { StageIcon } from "@/features/stage/stage-visual";
import TaskTypeBadge from "@/features/task/properties/task-type-badge";
import { TaskProvider } from "@/contexts/task-context";
import TaskPriorityIcon from "@/features/task/properties/icons/TaskPriorityIcon";
import { TaskPlannedDates } from "@/features/task/properties/task-planned-dates";
import { selectedItemClasses } from "@/hooks/useSelection";
import { UnresolvedBlockersBadge } from "@/features/task/relationships/unresolved-blockers-badge";
import { SubtaskProgressBar } from "@/features/task/relationships/subtask-progress-bar";
import { cn } from "@/lib/utils";
import type { DragListeners } from "@/hooks/useSelection";
import type { ChecklistTask, Stage } from "@/types/types";
import { useSubtaskProgress } from "@/features/task/relationships/queries/useTaskRelationships";


export function ListViewRow({
  task,
  stage,
  showChecklist,
  sortable,
  getItemProps,
}: {
  task: ChecklistTask;
  stage: Stage | undefined;
  showChecklist: boolean;
  sortable: boolean;
  getItemProps: (
    id: string,
    opts?: { listeners?: DragListeners },
  ) => Record<string, unknown>;
}) {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: task.ID, disabled: !sortable });

  // Desktop: whole row drags via PointerSensor (onPointerDown).
  // Mobile & keyboard: dedicated grip button owns TouchSensor (onTouchStart)
  // and KeyboardSensor (onKeyDown + sortable aria attributes) so scrolling on
  // touch devices and Enter-to-open on the row link both stay unaffected.
  const { onTouchStart, onKeyDown, ...pointerListeners } = (listeners ?? {}) as {
    onTouchStart?: TouchEventHandler;
    onKeyDown?: KeyboardEventHandler;
  } & DragListeners;

  const itemProps = getItemProps(
    task.ID.toString(),
    sortable ? { listeners: pointerListeners } : undefined,
  );
  const itemClassName = (itemProps.className as string | undefined) ?? "";
  const subtaskProgress = useSubtaskProgress(task.ID);

  const style: CSSProperties | undefined = sortable
    ? {
        transform: CSS.Transform.toString(transform),
        transition,
      }
    : undefined;

  return (
    <TaskProvider defaultState={task}>
      <TaskEditorDrawer>
        <Item asChild>
          <a
            ref={sortable ? setNodeRef : undefined}
            style={style}
            {...itemProps}
            data-task-card={sortable ? "" : undefined}
            className={cn(
              "px-0 sm:px-2",
              sortable && "cursor-grab active:cursor-grabbing",
              isDragging && "opacity-60 z-10 relative bg-background shadow-md",
              itemClassName,
              selectedItemClasses(),
            )}
          >
            {sortable && (
              <button
                type="button"
                data-drag-handle=""
                aria-label={`Reorder ${task.Name !== "" ? task.Name : "Untitled Task"}`}
                {...attributes}
                onTouchStart={onTouchStart}
                onKeyDown={onKeyDown}
                onClick={(e) => e.stopPropagation()}
                style={{ touchAction: "none" }}
                className="flex shrink-0 cursor-grab active:cursor-grabbing text-muted-foreground/60 hover:text-foreground focus-visible:text-foreground outline-none focus-visible:ring-2 focus-visible:ring-ring rounded p-0.5 self-center"
              >
                <GripVertical className="size-4" />
              </button>
            )}
            <ItemMedia className="flex flex-col">
              <StageIcon stage={stage} />
              <TaskPriorityIcon variant={task.Priority} />
            </ItemMedia>
            <ItemContent className="flex-1 min-w-0 overflow-visible">
              <ListViewTaskName />

              <ItemDescription className="line-clamp-none">
                <span className="w-full h-fit flex flex-wrap gap-2">
                  <TaskTypeBadge className="flex sm:hidden" type={task.Type} />

                  <Badge
                    variant={task.Assignee !== "" ? "secondary" : "outline"}
                    className={
                      task.Assignee !== ""
                        ? ""
                        : "bg-background text-muted-foreground"
                    }
                  >
                    <User className="size-2" />
                    {task.Assignee === "" ? "Not Assigned" : task.Assignee}
                  </Badge>

                  <TaskPlannedDates
                    className="hidden sm:flex"
                    start={task.TimePlannedStart}
                    end={task.TimePlannedEnd}
                    hasStartTime={task.HasTimePlannedStart}
                    hasEndTime={task.HasTimePlannedEnd}
                    excludeYear
                  />

                  {showChecklist && (
                    <Badge
                      variant="outline"
                      className="bg-background flex sm:hidden"
                    >
                      <LandPlot className="size-2" />
                      {task.ChecklistName !== ""
                        ? task.ChecklistName
                        : "Untitled Checklist"}
                    </Badge>
                  )}

                  <UnresolvedBlockersBadge taskId={task.ID} />
                </span>
              </ItemDescription>
            </ItemContent>
            <ItemActions>
              <span className="hidden sm:flex w-full justify-end gap-2">
                {subtaskProgress && (
                  <SubtaskProgressBar
                    done={subtaskProgress.done}
                    total={subtaskProgress.total}
                    className="min-w-3xs"
                  />
                )}
                <TaskTypeBadge type={task.Type} />
                {showChecklist && (
                  <Badge variant="outline" className="bg-background">
                    <LandPlot className="size-2" />
                    {task.ChecklistName !== ""
                      ? task.ChecklistName
                      : "Untitled Checklist"}
                  </Badge>
                )}
              </span>
              <ChevronRightIcon className="size-4" />
            </ItemActions>
            {subtaskProgress && (
              <ItemFooter className="sm:hidden">
                <SubtaskProgressBar
                  done={subtaskProgress.done}
                  total={subtaskProgress.total}
                />
              </ItemFooter>
            )}
          </a>
        </Item>
      </TaskEditorDrawer>
    </TaskProvider>
  );
}
