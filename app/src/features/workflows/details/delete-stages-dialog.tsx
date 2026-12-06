import { BulkDeleteWithTransferDialog } from "@/components/bulk-delete-with-transfer-dialog";
import { useStageMutation } from "@/features/workflows/shared/queries/useWorkflows";
import { StageTypeBadge } from "@/features/workflows/details/stage-type-badge";
import { StageIcon } from "@/features/stage/stage-visual";
import { bulkResultToast } from "@/utils/bulk-result-toast";
import type { Stage } from "@/types/types";
import { toast } from "sonner";

type DeleteStagesDialogProps = {
  stages: Stage[];
  stagesToDelete: Stage[];
  workflowId: number;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function DeleteStagesDialog({
  stages,
  stagesToDelete,
  workflowId,
  open,
  onOpenChange,
  onSuccess,
}: DeleteStagesDialogProps) {
  const { bulkDeleteStages } = useStageMutation(workflowId);

  return (
    <BulkDeleteWithTransferDialog
      allItems={stages}
      itemsToDelete={stagesToDelete}
      isProtected={(s) => s.Type === "open"}
      getLabel={(s) => (s.Name !== "" ? s.Name : "Untitled stage")}
      renderIcon={(s) => <StageIcon stage={s} className="shrink-0" />}
      renderBadge={(s) => <StageTypeBadge type={s.Type} />}
      entitySingular="stage"
      entityPlural="stages"
      columnHeading="Stages being deleted"
      selectPlaceholder="Pick a stage..."
      descriptionTarget="a destination"
      mappingHint="You can map several deleted stages to the same destination. Type compatibility is not enforced."
      isPending={bulkDeleteStages.isPending}
      open={open}
      onOpenChange={onOpenChange}
      onConfirm={(ids, taskMappings, close) =>
        bulkDeleteStages.mutate(
          { ids, taskMappings },
          {
            onSuccess: (result) => {
              bulkResultToast(
                result,
                `Deleted ${result.success} stage${result.success !== 1 ? "s" : ""}.`,
              );
              close();
              onSuccess?.();
            },
            onError: (err) => toast.error(err.message || "Failed to delete stages."),
          },
        )
      }
    />
  );
}
