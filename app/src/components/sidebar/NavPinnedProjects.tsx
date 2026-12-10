import { useMemo, useState } from "react";
import {
  DndContext,
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import { restrictToVerticalAxis } from "@dnd-kit/modifiers";
import {
  SortableContext,
  arrayMove,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { toast } from "sonner";
import {
  SidebarGroup,
  SidebarGroupAction,
  SidebarGroupLabel,
  SidebarMenu,
} from "@/components/ui/sidebar";
import {
  usePinnedProjectsQuery,
  useAllProjectsMutation,
} from "@/features/projects/queries/useProjects";
import { PinnedProjectItem } from "@/components/sidebar/nav-pinned-projects/pinned-project-item";
import { DeleteProjectDialog } from "@/features/projects/delete-project-dialog";
import type { Project } from "@/types/types";

const EMPTY_PINNED_PROJECTS: Project[] = [];

type PinnedDragOverride = {
  baseOrderKey: string;
  orderedIds: number[];
};

export function NavPinnedProjects() {
  const { data: pinnedProjects = EMPTY_PINNED_PROJECTS, isFetching } =
    usePinnedProjectsQuery();
  const { reorderPinnedProjects } = useAllProjectsMutation();

  const [isReordering, setIsReordering] = useState(false);
  const [dragOrder, setDragOrder] = useState<PinnedDragOverride | null>(null);
  const [projectToDelete, setProjectToDelete] = useState<Project | null>(null);

  const pinnedOrderKey = pinnedProjects.map((p) => p.ID).join(",");
  if (dragOrder !== null && dragOrder.baseOrderKey !== pinnedOrderKey) {
    setDragOrder(null);
  }

  const items = useMemo(() => {
    if (!dragOrder || dragOrder.baseOrderKey !== pinnedOrderKey) {
      return pinnedProjects;
    }
    const byId = new Map(pinnedProjects.map((p) => [p.ID, p]));
    const ordered: Project[] = [];
    for (const id of dragOrder.orderedIds) {
      const project = byId.get(id);
      if (project) {
        ordered.push(project);
        byId.delete(id);
      }
    }
    for (const remaining of byId.values()) {
      ordered.push(remaining);
    }
    return ordered;
  }, [dragOrder, pinnedOrderKey, pinnedProjects]);

  // Reorder mode is meaningless with fewer than two pins, and leaving it on
  // after an unpin would strand the user in a mode with nothing to drag.
  if (isReordering && items.length < 2) {
    setIsReordering(false);
  }
  const reorderingActive = isReordering && items.length > 1;

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );

  const handleDragEnd = (e: DragEndEvent) => {
    const { active, over } = e;
    if (!over || active.id === over.id) return;

    const oldIndex = items.findIndex((p) => p.ID === active.id);
    const newIndex = items.findIndex((p) => p.ID === over.id);
    if (oldIndex === -1 || newIndex === -1) return;

    // Optimistic per the dnd drag-reorder carve-out; revert on error.
    const reorderedIds = arrayMove(
      items.map((p) => p.ID),
      oldIndex,
      newIndex,
    );
    setDragOrder({ baseOrderKey: pinnedOrderKey, orderedIds: reorderedIds });

    reorderPinnedProjects.mutate(reorderedIds, {
      onError: () => {
        setDragOrder(null);
        toast.error("Failed to reorder pinned projects.");
      },
    });
  };

  if (isFetching && items.length === 0) return null;

  const list = items.map((project) => (
    <PinnedProjectItem
      key={project.ID}
      project={project}
      isReordering={reorderingActive}
      onDelete={setProjectToDelete}
    />
  ));

  return (
    <>
      <SidebarGroup className="group-data-[collapsible=icon]:hidden">
        <SidebarGroupLabel>Pinned Projects</SidebarGroupLabel>
        {items.length > 1 && (
          <SidebarGroupAction
            // Overrides the icon-sized default so a text label fits.
            className="aspect-auto w-auto px-1.5 text-xs font-medium"
            onClick={() => setIsReordering((prev) => !prev)}
          >
            {reorderingActive ? "Done" : "Reorder"}
          </SidebarGroupAction>
        )}

        <SidebarMenu>
          {reorderingActive ? (
            <DndContext
              sensors={sensors}
              collisionDetection={closestCenter}
              modifiers={[restrictToVerticalAxis]}
              onDragEnd={handleDragEnd}
            >
              <SortableContext
                items={items.map((p) => p.ID)}
                strategy={verticalListSortingStrategy}
              >
                {list}
              </SortableContext>
            </DndContext>
          ) : (
            list
          )}
        </SidebarMenu>
      </SidebarGroup>

      {projectToDelete && (
        <DeleteProjectDialog
          project={projectToDelete}
          open={projectToDelete !== null}
          onOpenChange={(open) => {
            if (!open) setProjectToDelete(null);
          }}
        />
      )}
    </>
  );
}
