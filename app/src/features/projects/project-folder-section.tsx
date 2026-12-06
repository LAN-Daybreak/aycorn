import React, { useState } from "react";
import {
  ChevronsDownUp,
  ChevronsUpDown,
  MoreHorizontal,
  Plus,
  Trash2Icon,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { CollapsibleGroupSection } from "@/components/collapsible-group-section";
import { DeleteProjectFolderDialog } from "@/features/projects/delete-project-folder-dialog";
import { useProjectFolderMutation } from "@/features/projects/queries/useProjects";
import { CreateProjectMenu } from "@/features/projects/create-project-menu";
import { folderName } from "@/features/projects/folder-name";
import type { Project, ProjectFolder } from "@/types/types";

type Props = {
  folder: ProjectFolder;
  allFolders: ProjectFolder[];
  projects: Project[];
  isDropTarget: boolean;
  collapsed: boolean;
  onToggleCollapsed: () => void;
  archivedView: boolean;
  visibleFolderIds: number[];
  emptyFolderIds: number[];
  nonEmptyFolderIds: number[];
  collapseFolders: (ids: number[]) => void;
  expandFolders: (ids: number[]) => void;
  renderProjectCard: (project: Project) => React.ReactNode;
};

export function ProjectFolderSection({
  folder,
  allFolders,
  projects,
  isDropTarget,
  collapsed,
  onToggleCollapsed,
  archivedView,
  visibleFolderIds,
  emptyFolderIds,
  nonEmptyFolderIds,
  collapseFolders,
  expandFolders,
  renderProjectCard,
}: Props) {
  const [deleteOpen, setDeleteOpen] = useState(false);
  const { updateFolder } = useProjectFolderMutation();

  return (
    <>
      <CollapsibleGroupSection
        sortableId={`folder-${folder.ID}`}
        sortableData={{ type: "folder", folderId: folder.ID }}
        name={folder.Name}
        displayName={folderName(folder)}
        placeholder="Untitled Folder"
        isDefault={folder.IsDefault}
        count={projects.length}
        isDropTarget={isDropTarget}
        collapsed={collapsed}
        onToggleCollapsed={onToggleCollapsed}
        onSaveName={(name) =>
          updateFolder.mutate(
            { id: folder.ID, name },
            { onError: () => toast.error("Failed to rename folder.") },
          )
        }
        dragAriaLabel="Drag to reorder folder"
        collapseAriaLabel={collapsed ? "Expand folder" : "Collapse folder"}
        emptyMessage="No projects in this folder."
        actions={
          <>
            <CreateProjectMenu
              folderId={folder.ID}
              onCreated={() => {
                if (collapsed) expandFolders([folder.ID]);
              }}
              renderTrigger={({ onClick, disabled }) => (
                <Button
                  variant="ghost"
                  size="icon"
                  className="size-7"
                  onClick={onClick}
                  disabled={disabled}
                  aria-label="Add project to folder"
                >
                  <Plus className="size-4" />
                </Button>
              )}
            />

            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" size="icon" className="size-7" aria-label="Folder options">
                  <MoreHorizontal className="size-4" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem
                  disabled={visibleFolderIds.length === 0}
                  onClick={() => collapseFolders(visibleFolderIds)}
                >
                  <ChevronsDownUp />
                  Collapse all
                </DropdownMenuItem>
                <DropdownMenuItem
                  disabled={visibleFolderIds.length === 0}
                  onClick={() => expandFolders(visibleFolderIds)}
                >
                  <ChevronsUpDown />
                  Expand all
                </DropdownMenuItem>
                {!archivedView && (
                  <>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      disabled={emptyFolderIds.length === 0}
                      onClick={() => collapseFolders(emptyFolderIds)}
                    >
                      <ChevronsDownUp />
                      Collapse empty
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      disabled={nonEmptyFolderIds.length === 0}
                      onClick={() => expandFolders(nonEmptyFolderIds)}
                    >
                      <ChevronsUpDown />
                      Expand non-empty
                    </DropdownMenuItem>
                  </>
                )}
                {!folder.IsDefault && (
                  <>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem variant="destructive" onClick={() => setDeleteOpen(true)}>
                      <Trash2Icon />
                      Delete
                    </DropdownMenuItem>
                  </>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          </>
        }
      >
        {!collapsed &&
          projects.map((project) => (
            <React.Fragment key={project.ID}>{renderProjectCard(project)}</React.Fragment>
          ))}
      </CollapsibleGroupSection>

      <DeleteProjectFolderDialog
        folder={folder}
        allFolders={allFolders}
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
      />
    </>
  );
}
