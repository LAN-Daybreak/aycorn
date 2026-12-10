import { useCallback, useMemo, useState } from "react";
import { DndContext, DragOverlay } from "@dnd-kit/core";
import { SortableContext, verticalListSortingStrategy } from "@dnd-kit/sortable";
import { FolderPlus, Search } from "lucide-react";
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
  useAllProjectsQuery,
  useAllProjectsMutation,
  useProjectFoldersQuery,
  useProjectFolderMutation,
} from "@/features/projects/queries/useProjects";
import { ProjectCard } from "@/features/projects/project-card";
import { ProjectFolderSection } from "@/features/projects/project-folder-section";
import { ProjectsBulkActionsToolbar } from "@/features/projects/projects-bulk-actions-toolbar";
import { NewProjectButton } from "@/features/projects/new-project-button";
import { useCollapsedIds } from "@/hooks/useCollapsedIds";
import { bulkResultToast } from "@/utils/bulk-result-toast";
import { EMPTY_ARRAY } from "@/utils/empty-array";
import type { Project } from "@/types/types";

type ArchiveFilter = "open" | "archived";

const getProjectFolder = (p: Project) => p.Folder;
const matchesProjectSearch = (p: Project, q: string) =>
  p.Name.toLowerCase().includes(q);

export function ProjectsPage() {
  const [search, setSearch] = useState("");
  const [archiveFilter, setArchiveFilter] = useState<ArchiveFilter>("open");
  const archivedView = archiveFilter === "archived";

  const { data: projects = EMPTY_ARRAY, isFetching: projectsFetching } =
    useAllProjectsQuery(archivedView);
  const { data: folders = EMPTY_ARRAY, isFetching: foldersFetching } =
    useProjectFoldersQuery();
  const { bulkSetFolder } = useAllProjectsMutation();
  const { createFolder, reorderFolders } = useProjectFolderMutation();
  const { isCollapsed, toggle: toggleFolderCollapsed, collapseIds, expandIds } =
    useCollapsedIds("aycorn.projects.collapsedFolders");

  const board = useGroupedSortableBoard({
    groups: folders,
    items: projects,
    search,
    groupPrefix: "folder-",
    itemPrefix: "proj-",
    getItemGroupId: getProjectFolder,
    matchesSearch: matchesProjectSearch,
    onReorderGroups: useCallback(
      (orderedIds, revert) =>
        reorderFolders.mutate(orderedIds, {
          onError: () => {
            revert();
            toast.error("Failed to reorder folders.");
          },
        }),
      [reorderFolders],
    ),
    onMoveSingle: useCallback(
      (project: Project, folder: number, { onSettled }: { onSettled: () => void }) =>
        bulkSetFolder.mutate(
          { ids: [project.ID], folder },
          { onSettled, onError: () => toast.error("Failed to move project.") },
        ),
      [bulkSetFolder],
    ),
    onMoveBulk: useCallback(
      (ids, folder, { onSettled }) =>
        bulkSetFolder.mutate(
          { ids, folder },
          {
            onSuccess: (result) =>
              bulkResultToast(
                result,
                `Moved ${result.success} project${result.success !== 1 ? "s" : ""}.`,
              ),
            onError: () => toast.error("Failed to move projects."),
            onSettled,
          },
        ),
      [bulkSetFolder],
    ),
  });

  const isLoading =
    (projectsFetching && projects.length === 0) ||
    (foldersFetching && folders.length === 0);

  // Archived tab only ever shows folders that actually hold an archived
  // project — an empty folder there is never reachable.
  const visibleFolders = useMemo(
    () =>
      board.orderedGroups.filter((f) => {
        if (search) return board.filteredByGroup.has(f.ID);
        if (archivedView) return (board.itemsByGroup.get(f.ID)?.length ?? 0) > 0;
        return true;
      }),
    [board.orderedGroups, board.filteredByGroup, board.itemsByGroup, search, archivedView],
  );

  const visibleFolderIds = useMemo(
    () => visibleFolders.map((f) => f.ID),
    [visibleFolders],
  );
  const emptyFolderIds = useMemo(
    () =>
      visibleFolders
        .filter((f) => (board.itemsByGroup.get(f.ID)?.length ?? 0) === 0)
        .map((f) => f.ID),
    [visibleFolders, board.itemsByGroup],
  );
  const nonEmptyFolderIds = useMemo(
    () =>
      visibleFolders
        .filter((f) => (board.itemsByGroup.get(f.ID)?.length ?? 0) > 0)
        .map((f) => f.ID),
    [visibleFolders, board.itemsByGroup],
  );

  return (
    <div className="flex flex-col gap-4 flex-1 min-h-0">
      <div className="flex gap-2 items-center flex-col md:flex-row">
        <InputGroup>
          <InputGroupInput
            placeholder="Filter Projects..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <InputGroupAddon>
            <Search />
          </InputGroupAddon>
          <InputGroupAddon align="inline-end">
            {search
              ? `${board.totalFilteredCount} projects`
              : `${projects.length} projects`}
          </InputGroupAddon>
        </InputGroup>

        {/* Wraps because this row carries three controls — without it the last
            button is clipped off-screen on narrow viewports. */}
        <div className="flex flex-wrap gap-2 justify-start sm:justify-end w-full md:w-fit md:shrink-0">
          <ToggleGroup
            type="single"
            variant="outline"
            value={archiveFilter}
            onValueChange={(v) => setArchiveFilter((v || "open") as ArchiveFilter)}
          >
            <ToggleGroupItem value="open">Open</ToggleGroupItem>
            <ToggleGroupItem value="archived">Archived</ToggleGroupItem>
          </ToggleGroup>
          <Button
            variant="outline"
            onClick={() =>
              createFolder.mutate(undefined, {
                onError: () => toast.error("Failed to create folder."),
              })
            }
            disabled={createFolder.isPending}
          >
            <FolderPlus />
            New Folder
          </Button>
          <NewProjectButton />
        </div>
      </div>

      {isLoading ? (
        <div className="flex items-center justify-center rounded-lg border border-dashed py-12 text-sm text-muted-foreground">
          Loading projects...
        </div>
      ) : visibleFolders.length === 0 && search ? (
        <div className="flex items-center justify-center rounded-lg border border-dashed py-12 text-sm text-muted-foreground">
          No projects match your search.
        </div>
      ) : archivedView && projects.length === 0 ? (
        <div className="flex items-center justify-center rounded-lg border border-dashed py-12 text-sm text-muted-foreground">
          No archived projects.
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
                  No projects yet.
                </div>
              ) : (
                visibleFolders.map((folder) => (
                  <ProjectFolderSection
                    key={folder.ID}
                    folder={folder}
                    allFolders={board.orderedGroups}
                    projects={board.filteredByGroup.get(folder.ID) ?? EMPTY_ARRAY}
                    isDropTarget={board.isGroupDropTarget(folder.ID)}
                    collapsed={isCollapsed(folder.ID)}
                    onToggleCollapsed={() => toggleFolderCollapsed(folder.ID)}
                    archivedView={archivedView}
                    visibleFolderIds={visibleFolderIds}
                    emptyFolderIds={emptyFolderIds}
                    nonEmptyFolderIds={nonEmptyFolderIds}
                    collapseFolders={collapseIds}
                    expandFolders={expandIds}
                    renderProjectCard={(project) => (
                      <DraggableGroupCard
                        key={project.ID}
                        dragId={`proj-${project.ID}`}
                        dragData={{ type: "project", projectId: project.ID }}
                        handleAriaLabel="Drag to move to another folder"
                        stopHandleClick
                      >
                        {({ dragRef, dragStyle, dragAttributes, itemProps, dragHandle }) => (
                          <ProjectCard
                            project={project}
                            folders={board.orderedGroups}
                            dragRef={dragRef}
                            dragStyle={dragStyle}
                            dragAttributes={dragAttributes}
                            itemProps={itemProps}
                          >
                            {dragHandle}
                          </ProjectCard>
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
                <ProjectCard
                  project={board.activeDragItem}
                  folders={board.orderedGroups}
                />
              </div>
            ) : null}
          </DragOverlay>
        </DndContext>
      )}

      <ProjectsBulkActionsToolbar
        projects={projects}
        folders={board.orderedGroups}
        archivedView={archivedView}
      />
    </div>
  );
}
