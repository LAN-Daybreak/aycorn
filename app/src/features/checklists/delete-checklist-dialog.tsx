import { GoalIcon } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { TransferDeleteDialog } from "@/components/transfer-delete-dialog";
import { useChecklistMutation } from "@/queries/useChecklistMutation";
import type { ChecklistDetails } from "@/types/types";

type Props = {
  checklist: ChecklistDetails;
  candidates: ChecklistDetails[];
  projectId: number;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

export function DeleteChecklistDialog({
  checklist,
  candidates,
  projectId,
  open,
  onOpenChange,
}: Props) {
  const { deleteChecklist } = useChecklistMutation(projectId);

  const displayName =
    checklist.Name !== "" ? checklist.Name : "Untitled Checklist";
  const hasTasksToTransfer = checklist.TotalCount > 0;

  return (
    <TransferDeleteDialog
      open={open}
      onOpenChange={onOpenChange}
      title={`Delete "${displayName}"?`}
      description={
        hasTasksToTransfer
          ? `${checklist.TotalCount} ${checklist.TotalCount === 1 ? "task uses" : "tasks use"} this checklist. Choose a destination before deleting.`
          : "This action cannot be undone."
      }
      notice={
        checklist.IsDefault
          ? (selectedId) => {
              const selected =
                selectedId !== null
                  ? candidates.find((c) => c.ID === selectedId)
                  : null;
              return (
                <p className="text-sm text-muted-foreground -mt-2">
                  {hasTasksToTransfer && selected
                    ? `"${selected.Name || "Untitled Checklist"}" will become the new default.`
                    : "Since this is the default checklist, the next checklist will become the new default."}
                </p>
              );
            }
          : undefined
      }
      needsTransfer={hasTasksToTransfer}
      isPending={deleteChecklist.isPending}
      options={candidates.map((c) => ({
        id: c.ID,
        label: c.Name !== "" ? c.Name : "Untitled Checklist",
        subtitle:
          c.TotalCount === 0
            ? "No tasks"
            : `${c.TotalCount} ${c.TotalCount === 1 ? "task" : "tasks"}`,
        trailing: c.IsDefault ? (
          <Badge variant="outline" className="text-muted-foreground">
            <GoalIcon />
            Default
          </Badge>
        ) : undefined,
      }))}
      onConfirm={(transferId) =>
        deleteChecklist.mutate(
          { id: checklist.ID, transferChecklistId: transferId ?? 0 },
          {
            onSuccess: () => toast(`Deleted "${displayName}".`),
            onError: (err) =>
              toast.error(err.message || "Failed to delete checklist."),
          },
        )
      }
    />
  );
}
