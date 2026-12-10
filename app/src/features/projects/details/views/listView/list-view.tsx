import React, { useContext, useMemo, useState } from "react";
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
  arrayMove,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { ItemGroup, ItemSeparator } from "@/components/ui/item";
import { ProjectContext } from "@/contexts/project-context";
import { useProjectMutation } from "@/features/projects/queries/useProjects";
import { ViewHeaderControls } from "@/features/projects/details/views/view-header-controls";
import {
  normalizeListSort,
  sortListTasks,
  type ListSortState,
} from "@/features/projects/details/views/listView/list-sort";
import { ListColumnHeader } from "@/features/projects/details/views/listView/list-view/list-column-header";
import { ListSortDropdown } from "@/features/projects/details/views/listView/list-view/list-sort-dropdown";
import { ListViewRow } from "@/features/projects/details/views/listView/list-view/list-view-row";
import { useLocalStorage } from "@/hooks/useLocalStorage";
import { useSharedSelection } from "@/hooks/useSelection";
import type { ChecklistTask } from "@/types/types";

export function ListView({
  setTaskDrawerOpen,
}: {
  setTaskDrawerOpen: (open: boolean) => void;
}) {
  const { Project, Tasks, Stages, Checklists } = useContext(ProjectContext);
  const { reorderTasks } = useProjectMutation(Project.ID);
  const { getItemProps, wrapDragStart, wrapDragEnd } = useSharedSelection();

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

  const displayedTasks = useMemo(
    () =>
      isManualOrder
        ? manualTasks
        : sortListTasks(manualTasks, sort, stagesById),
    [isManualOrder, manualTasks, sort, stagesById],
  );

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(TouchSensor, {
      activationConstraint: { delay: 250, tolerance: 5 },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );

  const persistOrder = (next: ChecklistTask[]) => {
    setDragOrder({ base: Tasks, items: next });
    reorderTasks.mutate(
      next.map((t) => t.ID),
      { onError: () => setDragOrder(null) },
    );
  };

  const handleDragStart = wrapDragStart(() => {});

  const handleDragEnd = wrapDragEnd(
    (e: DragEndEvent) => {
      if (!isManualOrder) return;
      const { active, over } = e;
      if (!over || active.id === over.id) return;

      const oldIndex = manualTasks.findIndex((t) => t.ID === Number(active.id));
      const newIndex = manualTasks.findIndex((t) => t.ID === Number(over.id));
      if (oldIndex === -1 || newIndex === -1) return;

      persistOrder(arrayMove(manualTasks, oldIndex, newIndex));
    },
    (ids: Set<string>, over: Over | null) => {
      if (!isManualOrder || !over) return;
      const overId = Number(over.id);
      const selectedSet = new Set(Array.from(ids).map(Number));

      const block = manualTasks.filter((t) => selectedSet.has(t.ID));
      const remaining = manualTasks.filter((t) => !selectedSet.has(t.ID));
      if (block.length === 0) return;

      const anchorIdx = manualTasks.findIndex((t) => t.ID === overId);
      let beforeId: number | null = null;
      if (anchorIdx !== -1) {
        if (selectedSet.has(overId)) {
          for (let i = anchorIdx + 1; i < manualTasks.length; i++) {
            if (!selectedSet.has(manualTasks[i].ID)) {
              beforeId = manualTasks[i].ID;
              break;
            }
          }
        } else {
          beforeId = overId;
        }
      }

      const insertIdx =
        beforeId === null
          ? remaining.length
          : remaining.findIndex((t) => t.ID === beforeId);

      const next = [
        ...remaining.slice(0, insertIdx),
        ...block,
        ...remaining.slice(insertIdx),
      ];
      persistOrder(next);
    },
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

      {(displayedTasks.length > 0 || sort !== null) && (
        <ListColumnHeader
          sort={sort}
          onSortChange={setRawSort}
          showChecklist={showChecklist}
        />
      )}

      <div className="h-full min-h-0 overflow-auto">
        {displayedTasks.length > 0 ? (
          <DndContext
            sensors={sensors}
            collisionDetection={closestCenter}
            modifiers={[restrictToVerticalAxis]}
            onDragStart={handleDragStart}
            onDragEnd={handleDragEnd}
          >
            <SortableContext
              items={displayedTasks.map((t) => t.ID)}
              strategy={verticalListSortingStrategy}
              disabled={!isManualOrder}
            >
              <ItemGroup className="h-fit box-border rounded-md overflow-visible p-1">
                {displayedTasks.map((task, i) => (
                  <React.Fragment key={task.ID}>
                    <ListViewRow
                      task={task}
                      stage={stagesById.get(task.Stage)}
                      showChecklist={showChecklist}
                      sortable={isManualOrder}
                      getItemProps={getItemProps}
                    />
                    {displayedTasks.length - 1 !== i && <ItemSeparator />}
                  </React.Fragment>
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
