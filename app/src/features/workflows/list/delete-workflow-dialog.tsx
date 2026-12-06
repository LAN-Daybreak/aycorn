import { toast } from "sonner";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { useWorkflowMutation } from "@/features/workflows/shared/queries/useWorkflows";
import type { Workflow } from "@/types/types";

type DeleteWorkflowDialogProps = {
  workflow: Workflow;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onDeleted?: () => void;
};

export function DeleteWorkflowDialog({
  workflow,
  open,
  onOpenChange,
  onDeleted,
}: DeleteWorkflowDialogProps) {
  const { deleteWorkflow } = useWorkflowMutation(workflow.ID);
  const displayName =
    workflow.Name !== "" ? workflow.Name : "Untitled Workflow";

  return (
    <ConfirmDeleteDialog
      open={open}
      onOpenChange={onOpenChange}
      title="Delete workflow"
      description={
        <>
          Delete <b>{displayName}</b>? This action cannot be undone.
        </>
      }
      onConfirm={() =>
        deleteWorkflow.mutate(undefined, {
          onSuccess: () => {
            toast(`Deleted ${displayName} successfully.`);
            onDeleted?.();
          },
          onError: (err) => toast(err.message || "Failed deleting workflow."),
        })
      }
    />
  );
}
