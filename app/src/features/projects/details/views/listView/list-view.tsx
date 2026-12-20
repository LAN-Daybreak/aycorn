import { useContext, useEffect, useMemo, useState } from "react";
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  TouchSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
  type Over,
} from "@dnd-kit/core";
import { restrictToVerticalAxis } from "@dnd-kit/modifiers";
import {
  SortableContext,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { ItemGroup } from "@/components/ui/item";
import { ProjectContext } from "@/contexts/project-context";
import { useProjectMutation } from "@/features/projects/queries/useProjects";
import { ViewHeaderControls } from "@/features/projects/details/views/view-header-controls";
import {
  normalizeListSort,
  sortListTasks,
  type ListSortState,
} from "@/features/projects/details/views/listView/list-sort";
import {
  buildListRows,
  reorderListRows,
} from "@/features/projects/details/views/listView/list-hierarchy";
import { ListColumnHeader } from "@/features/projects/details/views/listView/list-view/list-column-header";
import { ListSortDropdown } from "@/features/projects/details/views/listView/list-view/list-sort-dropdown";
import { ListViewRow } from "@/features/projects/details/views/listView/list-view/list-view-row";
import { useCollapsedIds } from "@/hooks/useCollapsedIds";
import { useLocalStorage } from "@/hooks/useLocalStorage";
import { useSharedSelection } from "@/hooks/useSelection";
import type { ChecklistTask } from "@/types/types";

export function ListView({
  setTaskDrawerOpen,
}: {
  setTaskDrawerOpen: (open: boolean) => void;
}) {
  const { Project, Tasks, TaskLinks, Stages, Checklists } =
    useContext(ProjectContext);
  const { reorderTasks } = useProjectMutation(Project.ID);
  const {
    getItemProps,
    wrapDragStart,
    wrapDragEnd,
    selectedIds,
    setSelectedIds,
  } = useSharedSelection();
  const { collapsedIds, toggle } = useCollapsedIds(
    `aycorn.project.${Project.ID}.collapsedTasks`,
  );

  const [rawSort, setRawSort] = useLocalStorage<ListSortState>(
    `aycorn.project.${Project.ID}.listSort`,
    null,
  );
  const showChecklist = Checklists.length > 1;
  // A saved checklist sort is ignored once the project has a single checklist,
  // since its column and dropdown entry are hidden and could not clear it.
  const sort = useMemo(() => {
    const normalized = normalizeListSort(rawSort);
    return normalized?.field === "checklist" && !showChecklist
      ? null
      : normalized;
  }, [rawSort, showChecklist]);
  const isManualOrder = sort === null;

  // Optimistic drag order, tied to the `Tasks` reference it was built from:
  // once the refetch delivers a new reference, the server order wins. No
  // effect or render-time setState, so a fresh `Tasks` array can't loop.
  const [dragOrder, setDragOrder] = useState<{
    base: ChecklistTask[];
    items: ChecklistTask[];
  } | null>(null);
  const manualTasks = dragOrder?.base === Tasks ? dragOrder.items : Tasks;

  const stagesById = useMemo(
    () => new Map(Stages.map((s) => [s.ID, s])),
    [Stages],
  );

  const sortedTasks = useMemo(
    () =>
      isManualOrder
        ? manualTasks
        : sortListTasks(manualTasks, sort, stagesById),
    [isManualOrder, manualTasks, sort, stagesById],
  );

  const [editingId, setEditingId] = useState<number>();
  const rows = useMemo(
    () => buildListRows(sortedTasks, TaskLinks, collapsedIds, editingId),
    [sortedTasks, TaskLinks, collapsedIds, editingId],
  );
  const visibleIds = useMemo(() => rows.map(({ task }) => task.ID), [rows]);

  // Bulk actions must never include a hidden descendant.
  useEffect(() => {
    if (!selectedIds.size) return;
    const visible = new Set(visibleIds.map(String));
    const next = new Set([...selectedIds].filter((id) => visible.has(id)));
    if (next.size !== selectedIds.size) setSelectedIds(next);
  }, [visibleIds, selectedIds, setSelectedIds]);

  const grouped = rows.some((row) => row.expanded !== undefined);
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(TouchSensor, {
      activationConstraint: { delay: 250, tolerance: 5 },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );

  const move = (ids: Set<number>, over: Over | null) => {
    if (!isManualOrder || !over) return;
    const next = reorderListRows(manualTasks, rows, ids, Number(over.id));
    if (next.every((task, i) => task === manualTasks[i])) return;
    setDragOrder({ base: Tasks, items: next });
    reorderTasks.mutate(
      next.map((t) => t.ID),
      { onError: () => setDragOrder(null) },
    );
  };

  const handleDragStart = wrapDragStart(() => {});

  const handleDragEnd = wrapDragEnd(
    ({ active, over }: DragEndEvent) =>
      move(new Set([Number(active.id)]), over),
    (ids, over) => move(new Set(Array.from(ids, Number)), over),
  );

  return (
    <div className="h-full box-border flex flex-col gap-2 overflow-visible">
      <ViewHeaderControls
        setTaskDrawerOpen={setTaskDrawerOpen}
        leadingControls={
          <ListSortDropdown
            sort={sort}
            onSortChange={setRawSort}
            showChecklist={showChecklist}
          />
        }
      />

      {(rows.length > 0 || sort !== null) && (
        <ListColumnHeader
          sort={sort}
          onSortChange={setRawSort}
          showChecklist={showChecklist}
        />
      )}

      <div className="h-full min-h-0 overflow-auto">
        {rows.length > 0 ? (
          <DndContext
            sensors={sensors}
            collisionDetection={closestCenter}
            modifiers={[restrictToVerticalAxis]}
            onDragStart={handleDragStart}
            onDragEnd={handleDragEnd}
          >
            <SortableContext
              items={visibleIds}
              strategy={verticalListSortingStrategy}
              disabled={!isManualOrder}
            >
              <ItemGroup className="h-fit box-border rounded-md overflow-visible p-1">
                {rows.map((row) => (
                  <ListViewRow
                    key={row.task.ID}
                    row={row}
                    onToggle={() => toggle(row.task.ID)}
                    onDrawerOpenChange={(open) =>
                      setEditingId(open ? row.task.ID : undefined)
                    }
                    grouped={grouped}
                    stage={stagesById.get(row.task.Stage)}
                    showChecklist={showChecklist}
                    sortable={isManualOrder}
                    getItemProps={getItemProps}
                  />
                ))}
              </ItemGroup>
            </SortableContext>
          </DndContext>
        ) : (
          <Empty>
            <EmptyDescription>No Tasks Found</EmptyDescription>
          </Empty>
        )}
      </div>
    </div>
  );
}
