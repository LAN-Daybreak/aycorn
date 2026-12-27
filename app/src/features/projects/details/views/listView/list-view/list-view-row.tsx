import type {
  CSSProperties,
  KeyboardEventHandler,
  TouchEventHandler,
} from "react";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { ChevronRightIcon, GripVertical, LandPlot } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemFooter,
  ItemMedia,
} from "@/components/ui/item";
import type { ListRow } from "@/features/projects/details/views/listView/list-hierarchy";
import { ListViewTaskName } from "@/features/projects/details/views/listView/list-view/list-view-task-name";
import { AssigneePills } from "@/features/task/assignee-pills";
import TaskEditorDrawer from "@/features/task/task-editor-drawer-trigger";
import { StageIcon } from "@/features/stage/stage-visual";
import TaskTypeBadge from "@/features/task/properties/task-type-badge";
import { TaskProvider } from "@/contexts/task-context";
import TaskPriorityIcon from "@/features/task/properties/icons/TaskPriorityIcon";
import { TaskPlannedDates } from "@/features/task/properties/task-planned-dates";
import {
  selectedItemClasses,
  type DragListeners,
  type SelectionAPI,
} from "@/hooks/useSelection";
import { UnresolvedBlockersBadge } from "@/features/task/relationships/unresolved-blockers-badge";
import { SubtaskProgressBar } from "@/features/task/relationships/subtask-progress-bar";
import { cn } from "@/lib/utils";
import type { Stage } from "@/types/types";
import { useSubtaskProgress } from "@/features/task/relationships/queries/useTaskRelationships";

export function ListViewRow({
  row: { task, depth, expanded },
  onDrawerOpenChange,
  onToggle,
  grouped,
  stage,
  showChecklist,
  sortable,
  getItemProps,
}: {
  row: ListRow;
  onDrawerOpenChange: (open: boolean) => void;
  onToggle: () => void;
  grouped: boolean;
  stage: Stage | undefined;
  showChecklist: boolean;
  sortable: boolean;
  getItemProps: SelectionAPI["getItemProps"];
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
  // touch devices and Enter-to-open on the row button both stay unaffected.
  const { onTouchStart, onKeyDown, ...pointerListeners } = (listeners ??
    {}) as {
    onTouchStart?: TouchEventHandler;
    onKeyDown?: KeyboardEventHandler;
  } & DragListeners;

  const { onClick, ...itemProps } = getItemProps(
    task.ID.toString(),
    sortable ? { listeners: pointerListeners } : undefined,
  );
  const title = task.Name || "Untitled Task";
  const subtaskProgress = useSubtaskProgress(task.ID);

  // The mobile progress footer adds a line and a gap below the main row.
  const alignControls = subtaskProgress && "-translate-y-4 sm:translate-y-0";
  const style: CSSProperties = {
    transform: CSS.Transform.toString(transform),
    transition,
    marginInlineStart: depth ? `min(${depth} * var(--indent), 22%)` : undefined,
  };

  return (
    <div
      role="listitem"
      aria-level={depth + 1}
      ref={sortable ? setNodeRef : undefined}
      style={style}
      data-task-card={sortable ? "" : undefined}
      className={cn(
        "relative flex items-center border-t first:border-t-0 [--indent:1.375rem] sm:[--indent:2rem]",
        grouped && "ps-7",
        isDragging && "z-10 rounded-md bg-background opacity-60 shadow-md",
      )}
    >
      {expanded !== undefined && (
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-expanded={expanded}
          aria-label={`${expanded ? "Collapse" : "Expand"} subtasks of ${title}`}
          data-keep-selection=""
          onClick={onToggle}
          className={cn(
            "absolute start-0 size-7 text-muted-foreground hover:text-foreground",
            alignControls,
          )}
        >
          <ChevronRightIcon
            className={cn("transition-transform", expanded && "rotate-90")}
          />
        </Button>
      )}
      <div
        {...itemProps}
        className={cn(
          itemProps.className,
          "relative flex min-w-0 flex-1 items-center rounded-md transition-colors hover:bg-secondary",
          selectedItemClasses(),
        )}
      >
        {sortable && (
          <button
            type="button"
            data-drag-handle=""
            aria-label={`Reorder ${title}`}
            {...attributes}
            onTouchStart={onTouchStart}
            onKeyDown={onKeyDown}
            className={cn(
              "absolute start-px sm:start-2 flex cursor-grab touch-none rounded p-0.5 text-muted-foreground/60 outline-none hover:text-foreground focus-visible:text-foreground focus-visible:ring-2 focus-visible:ring-ring active:cursor-grabbing",
              alignControls,
            )}
          >
            <GripVertical className="size-4" />
          </button>
        )}
        <TaskProvider defaultState={task}>
          <TaskEditorDrawer autoFocus onOpenChange={onDrawerOpenChange}>
            <Item asChild>
              <button
                type="button"
                aria-label={`Open ${title}`}
                onClick={onClick}
                className={cn(
                  "min-w-0 flex-1 ps-0 pe-1 text-left sm:px-2",
                  sortable && "cursor-grab active:cursor-grabbing",
                )}
              >
                <ItemMedia className={cn("flex flex-col", sortable && "ms-9")}>
                  <StageIcon stage={stage} />
                  <TaskPriorityIcon variant={task.Priority} />
                </ItemMedia>
                <ItemContent className="flex-1 min-w-0 overflow-visible">
                  <ListViewTaskName />

                  <ItemDescription className="line-clamp-none">
                    <span className="w-full h-fit flex flex-wrap gap-2">
                      <TaskTypeBadge
                        className="flex sm:hidden"
                        type={task.Type}
                      />

                      <AssigneePills assignees={task.Assignees} />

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
                        className="w-32 md:w-48 lg:w-64"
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
              </button>
            </Item>
          </TaskEditorDrawer>
        </TaskProvider>
      </div>
    </div>
  );
}
