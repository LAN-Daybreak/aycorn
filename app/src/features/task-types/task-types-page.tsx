import { useCallback, useState } from "react";
import { DndContext, DragOverlay } from "@dnd-kit/core";
import { SortableContext, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { Plus, Search } from "lucide-react";
import { toast } from "sonner";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import { Button } from "@/components/ui/button";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { useGroupedSortableBoard } from "@/components/grouped-board/use-grouped-sortable-board";
import { DraggableGroupCard } from "@/components/grouped-board/draggable-group-card";
import {
  useTaskTypesQuery,
  type TaskTypeUsageFilter,
  useTaskTypeMutation,
  useTaskTypeCategoriesQuery,
  useTaskTypeCategoryMutation,
} from "@/features/task-types/queries/useTaskTypes";
import { TaskTypeCard } from "@/features/task-types/task-type-card";
import { TaskTypeCategorySection } from "@/features/task-types/task-type-category-section";
import { TaskTypesBulkActionsToolbar } from "@/features/task-types/task-types-bulk-actions-toolbar";
import { useCollapsedIds } from "@/hooks/useCollapsedIds";
import { bulkResultToast } from "@/utils/bulk-result-toast";
import { pluralize } from "@/utils/pluralize";
import type { TaskTypeCategory, TaskTypeGlobal } from "@/types/types";

const EMPTY_TASK_TYPES: TaskTypeGlobal[] = [];
const EMPTY_CATEGORIES: TaskTypeCategory[] = [];

const getTypeCategory = (t: TaskTypeGlobal) => t.Category;
const matchesTypeSearch = (t: TaskTypeGlobal, q: string) =>
  t.Name.toLowerCase().includes(q);

export function TaskTypesPage() {
  const [search, setSearch] = useState("");
  const [usageFilter, setUsageFilter] = useState<TaskTypeUsageFilter>("all");
  const { data: types = EMPTY_TASK_TYPES, isFetching: typesFetching } =
    useTaskTypesQuery(usageFilter);
  const { data: categories = EMPTY_CATEGORIES, isFetching: categoriesFetching } =
    useTaskTypeCategoriesQuery();
  const { updateTaskType, bulkUpdateTaskTypes } = useTaskTypeMutation();
  const { createCategory, reorderCategories } = useTaskTypeCategoryMutation();
  const { isCollapsed, toggle: toggleCategoryCollapsed, expandIds } =
    useCollapsedIds("aycorn.taskTypes.collapsedCategories");

  const board = useGroupedSortableBoard({
    groups: categories,
    items: types,
    search,
    groupPrefix: "cat-",
    itemPrefix: "tt-",
    getItemGroupId: getTypeCategory,
    matchesSearch: matchesTypeSearch,
    onReorderGroups: useCallback(
      (orderedIds, revert) =>
        reorderCategories.mutate(orderedIds, {
          onError: () => {
            revert();
            toast.error("Failed to reorder categories.");
          },
        }),
      [reorderCategories],
    ),
    onMoveSingle: useCallback(
      (taskType: TaskTypeGlobal, Category: number, { onSettled }: { onSettled: () => void }) =>
        updateTaskType.mutate(
          { ...taskType, Category },
          { onSettled, onError: () => toast.error("Failed to move type.") },
        ),
      [updateTaskType],
    ),
    onMoveBulk: useCallback(
      (ids, Category, { onSettled }) =>
        bulkUpdateTaskTypes.mutate(
          { ids, changes: { Category } },
          {
            onSuccess: (result) =>
              bulkResultToast(
                result,
                `Moved ${result.success} type${result.success !== 1 ? "s" : ""}.`,
              ),
            onError: () => toast.error("Failed to move types."),
            onSettled,
          },
        ),
      [bulkUpdateTaskTypes],
    ),
  });

  const isLoading =
    (typesFetching && types.length === 0) ||
    (categoriesFetching && categories.length === 0);

  const visibleCategories = board.orderedGroups.filter(
    (c) => !search || board.filteredByGroup.has(c.ID),
  );

  return (
    <div className="flex flex-col gap-4 flex-1 min-h-0">
      <div className="flex gap-2 items-center flex-col md:flex-row">
        <InputGroup>
          <InputGroupInput
            placeholder="Search types..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <InputGroupAddon>
            <Search />
          </InputGroupAddon>
          <InputGroupAddon align="inline-end">
            {pluralize(search ? board.totalFilteredCount : types.length, "type")}
          </InputGroupAddon>
        </InputGroup>

        <div className="flex gap-2 justify-between sm:justify-end w-full md:w-fit">
          <ToggleGroup
            type="single"
            variant="outline"
            value={usageFilter}
            onValueChange={(v) =>
              setUsageFilter((v || "all") as TaskTypeUsageFilter)
            }
          >
            <ToggleGroupItem value="all">All</ToggleGroupItem>
            <ToggleGroupItem value="in-use">In Use</ToggleGroupItem>
            <ToggleGroupItem value="unused">Unused</ToggleGroupItem>
          </ToggleGroup>
          <Button
            onClick={() =>
              createCategory.mutate(undefined, {
                onError: () => toast.error("Failed to create category."),
              })
            }
            disabled={createCategory.isPending}
          >
            <Plus />
            New Category
          </Button>
        </div>
      </div>

      {isLoading ? (
        <div className="flex items-center justify-center rounded-lg border border-dashed py-12 text-sm text-muted-foreground">
          Loading types...
        </div>
      ) : visibleCategories.length === 0 && search ? (
        <div className="flex items-center justify-center rounded-lg border border-dashed py-12 text-sm text-muted-foreground">
          No types match your search.
        </div>
      ) : (
        <DndContext {...board.dndContextProps}>
          <SortableContext
            items={board.sortableItems}
            strategy={verticalListSortingStrategy}
          >
            <div className="flex flex-col gap-2 flex-1 min-h-0 overflow-y-auto">
              {board.orderedGroups.length === 0 ? (
                <div className="flex items-center justify-center rounded-lg border border-dashed py-12 text-sm text-muted-foreground">
                  No task types yet.
                </div>
              ) : (
                visibleCategories.map((category) => (
                  <TaskTypeCategorySection
                    key={category.ID}
                    category={category}
                    allCategories={board.orderedGroups}
                    types={board.filteredByGroup.get(category.ID) ?? EMPTY_TASK_TYPES}
                    isDropTarget={board.isGroupDropTarget(category.ID)}
                    collapsed={isCollapsed(category.ID)}
                    onToggleCollapsed={() => toggleCategoryCollapsed(category.ID)}
                    onExpand={() => expandIds([category.ID])}
                    renderTypeCard={(type) => (
                      <DraggableGroupCard
                        key={type.ID}
                        dragId={`tt-${type.ID}`}
                        dragData={{ type: "taskType", taskTypeId: type.ID }}
                        handleAriaLabel="Drag to move to another category"
                      >
                        {({ dragRef, dragStyle, dragAttributes, itemProps, dragHandle }) => (
                          <TaskTypeCard
                            type={type}
                            dragRef={dragRef}
                            dragStyle={dragStyle}
                            dragAttributes={dragAttributes}
                            itemProps={itemProps}
                          >
                            {dragHandle}
                          </TaskTypeCard>
                        )}
                      </DraggableGroupCard>
                    )}
                  />
                ))
              )}
            </div>
          </SortableContext>

          <DragOverlay dropAnimation={board.dropAnimation}>
            {board.activeDragItem ? (
              <div className="opacity-90 rotate-1 pointer-events-none">
                <TaskTypeCard type={board.activeDragItem} />
              </div>
            ) : null}
          </DragOverlay>
        </DndContext>
      )}

      <TaskTypesBulkActionsToolbar
        types={types}
        categories={board.orderedGroups}
      />
    </div>
  );
}
