import { useCallback, useState } from "react";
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
import { Empty, EmptyDescription } from "@/components/ui/empty";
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
import { pluralize } from "@/utils/pluralize";
import type { Project } from "@/types/types";
import { EMPTY_ARRAY } from "@/utils/empty-array";

type ArchiveFilter = "open" | "archived";

const getProjectFolder = (p: Project) => p.Folder;
const matchesProjectSearch = (p: Project, q: string) =>
  p.Name.toLowerCase().includes(q);

export function ProjectsPage() {
  const [search, setSearch] = useState("");
  const [archiveFilter, setArchiveFilter] = useState<ArchiveFilter>("open");
  const archivedView = archiveFilter === "archived";

  const projectsQuery = useAllProjectsQuery(archivedView);
  const foldersQuery = useProjectFoldersQuery();
  const projects = projectsQuery.data ?? EMPTY_ARRAY;
  const folders = foldersQuery.data ?? EMPTY_ARRAY;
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

  // Keep every folder in the board and move menus, even when hidden.
  const visibleFolders = board.orderedGroups.filter((folder) => {
    if (search || archivedView) return board.filteredByGroup.has(folder.ID);
    return !folder.IsDefault || board.itemsByGroup.has(folder.ID);
  });
  if (board.activeDragItem && !search && !archivedView) {
    // Appending the temporary target keeps the dragged card under the pointer.
    const emptyDefault = board.orderedGroups.find(
      (folder) => folder.IsDefault && !board.itemsByGroup.has(folder.ID),
    );
    if (emptyDefault) visibleFolders.push(emptyDefault);
  }

  const visibleFolderIds = visibleFolders.map((folder) => folder.ID);
  const emptyFolderIds = visibleFolderIds.filter((id) => !board.itemsByGroup.has(id));
  const nonEmptyFolderIds = visibleFolderIds.filter((id) => board.itemsByGroup.has(id));

  return (
    <div className="flex flex-col gap-4 flex-1 min-h-0">
      <div className="flex gap-2 items-center flex-col md:flex-row">
        <InputGroup>
          <InputGroupInput
            aria-label="Filter projects"
            placeholder="Filter Projects..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
          <InputGroupAddon>
            <Search />
          </InputGroupAddon>
          <InputGroupAddon align="inline-end">
            {pluralize(
              search ? board.totalFilteredCount : projects.length,
              "project",
            )}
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

      {projectsQuery.isPending || foldersQuery.isPending ? (
        <Empty className="flex-none border" role="status">
          <EmptyDescription>Loading projects...</EmptyDescription>
        </Empty>
      ) : !projectsQuery.data || !foldersQuery.data ? (
        <Empty className="flex-none border" role="alert">
          <EmptyDescription>Failed to load projects.</EmptyDescription>
          <Button
            variant="outline"
            onClick={() => {
              if (projectsQuery.isError) void projectsQuery.refetch();
              if (foldersQuery.isError) void foldersQuery.refetch();
            }}
          >
            Retry
          </Button>
        </Empty>
      ) : visibleFolders.length === 0 ? (
        <Empty className="flex-none border" role="status">
          <EmptyDescription>
            {search
              ? "No projects match your search."
              : archivedView
                ? "No archived projects."
                : "No open projects. Choose New Project to get started."}
          </EmptyDescription>
        </Empty>
      ) : (
        <DndContext {...board.dndContextProps}>
          <SortableContext
            items={visibleFolderIds.map((id) => `folder-${id}`)}
            strategy={verticalListSortingStrategy}
          >
            <div className="flex flex-col gap-2 flex-1 min-h-0 overflow-y-auto">
              {visibleFolders.map((folder) => (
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
              ))}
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
