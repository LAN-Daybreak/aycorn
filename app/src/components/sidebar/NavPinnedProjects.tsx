import { useState } from "react";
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
import { useOptimisticOrder } from "@/hooks/useOptimisticOrder";
import type { Project } from "@/types/types";

const EMPTY_PINNED_PROJECTS: Project[] = [];

export function NavPinnedProjects() {
  const { data: pinnedProjects = EMPTY_PINNED_PROJECTS, isFetching } =
    usePinnedProjectsQuery();
  const { reorderPinnedProjects } = useAllProjectsMutation();

  const [isReordering, setIsReordering] = useState(false);
  const [projectToDelete, setProjectToDelete] = useState<Project | null>(null);
  const {
    ordered: items,
    move: movePinned,
    reset: resetPinnedOrder,
  } = useOptimisticOrder(pinnedProjects);

  // Reorder mode is meaningless with fewer than two pins, and leaving it on
  // after an unpin would strand the user in a mode with nothing to drag.
  if (isReordering && items.length < 2) {
    setIsReordering(false);
  }

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    }),
  );

  const handleDragEnd = ({ active, over }: DragEndEvent) => {
    if (!over) return;
    // Optimistic per the dnd drag-reorder carve-out; revert on error.
    const reorderedIds = movePinned(Number(active.id), Number(over.id));
    if (!reorderedIds) return;
    reorderPinnedProjects.mutate(reorderedIds, {
      onError: () => {
        resetPinnedOrder();
        toast.error("Failed to reorder pinned projects.");
      },
    });
  };

  if (isFetching && items.length === 0) return null;

  const list = items.map((project) => (
    <PinnedProjectItem
      key={project.ID}
      project={project}
      isReordering={isReordering}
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
            {isReordering ? "Done" : "Reorder"}
          </SidebarGroupAction>
        )}

        <SidebarMenu>
          {isReordering ? (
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
