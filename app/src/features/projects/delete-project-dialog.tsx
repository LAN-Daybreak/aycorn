import { toast } from "sonner";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { useProjectMutation } from "@/features/projects/queries/useProjects";
import type { Project } from "@/types/types";

type Props = {
  project: Project;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

export function DeleteProjectDialog({ project, open, onOpenChange }: Props) {
  const { deleteProject } = useProjectMutation(project.ID);
  const displayName = project.Name !== "" ? project.Name : "New Project";

  return (
    <ConfirmDeleteDialog
      open={open}
      onOpenChange={onOpenChange}
      title="Delete project"
      description={
        <>
          Delete <b>{displayName}</b>? This action cannot be undone.
        </>
      }
      busy={deleteProject.isPending}
      onConfirm={() =>
        deleteProject.mutate(project.ID, {
          onSuccess: () => toast(`Deleted "${displayName}".`),
          onError: () => toast.error("Failed deleting project."),
        })
      }
    />
  );
}
