import { TransferDeleteDialog } from "@/components/transfer-delete-dialog";
import {
  useAllProjectsQuery,
  useProjectFolderMutation,
} from "@/features/projects/queries/useProjects";
import { folderName } from "@/features/projects/folder-name";
import type { ProjectFolder } from "@/types/types";
import { toast } from "sonner";

type Props = {
  folder: ProjectFolder;
  allFolders: ProjectFolder[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

export function DeleteProjectFolderDialog({ folder, allFolders, open, onOpenChange }: Props) {
  const { deleteFolder } = useProjectFolderMutation();
  // Query unfiltered (open + archived) projects so we don't try to delete a
  // folder that looks empty in the current tab but still holds archived projects.
  const { data: allProjects } = useAllProjectsQuery(undefined, { enabled: open });

  const displayName = folderName(folder);
  const countLoaded = allProjects !== undefined;
  const hasProjects = allProjects?.some((p) => p.Folder === folder.ID) ?? false;

  return (
    <TransferDeleteDialog
      open={open}
      onOpenChange={onOpenChange}
      title={`Delete "${displayName}"?`}
      description={
        !countLoaded
          ? "Checking for projects in this folder..."
          : hasProjects
            ? "This folder has projects (including any archived ones). Choose a folder to move them to before deleting."
            : "This folder is empty and will be permanently deleted."
      }
      needsTransfer={hasProjects}
      ready={countLoaded}
      isPending={deleteFolder.isPending}
      options={allFolders
        .filter((f) => f.ID !== folder.ID)
        .map((f) => ({ id: f.ID, label: folderName(f) }))}
      onConfirm={(transferFolderId) =>
        deleteFolder.mutate(
          { id: folder.ID, transferFolderId },
          {
            onSuccess: () => toast(`Deleted "${displayName}".`),
            onError: (err) => toast.error(err.message || "Failed to delete folder."),
          },
        )
      }
    />
  );
}
