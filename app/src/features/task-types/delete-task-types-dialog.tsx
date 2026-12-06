import { DynamicIcon, type IconName } from "@/features/icon-picker/dynamic-icon";
import { BulkDeleteWithTransferDialog } from "@/components/bulk-delete-with-transfer-dialog";
import { useTaskTypeMutation } from "@/features/task-types/queries/useTaskTypes";
import { bulkResultToast } from "@/utils/bulk-result-toast";
import { stageStrokeClass } from "@/features/stage/stage-palette";
import type { TaskTypeGlobal } from "@/types/types";
import { cn } from "@/lib/utils";
import { toast } from "sonner";

type Props = {
  allTypes: TaskTypeGlobal[];
  typesToDelete: TaskTypeGlobal[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSuccess?: () => void;
};

export function DeleteTaskTypesDialog({
  allTypes,
  typesToDelete,
  open,
  onOpenChange,
  onSuccess,
}: Props) {
  const { bulkDeleteTaskTypes } = useTaskTypeMutation();

  return (
    <BulkDeleteWithTransferDialog
      allItems={allTypes}
      itemsToDelete={typesToDelete}
      isProtected={(t) => t.IsDefault}
      getLabel={(t) => (t.Name !== "" ? t.Name : "Untitled Type")}
      renderIcon={(t) => (
        <DynamicIcon
          name={(t.Icon || "circle-dashed") as IconName}
          className={cn("size-4 shrink-0", stageStrokeClass(t.Color))}
          fallback={() => <span className="size-4 shrink-0" />}
        />
      )}
      entitySingular="type"
      entityPlural="types"
      columnHeading="Types being deleted"
      selectPlaceholder="Pick a type..."
      descriptionTarget="another type"
      mappingHint="You can map several deleted types to the same destination."
      skippedHint="The default type can't be deleted and will be skipped."
      scrollable
      isPending={bulkDeleteTaskTypes.isPending}
      open={open}
      onOpenChange={onOpenChange}
      onConfirm={(ids, taskMappings, close) =>
        bulkDeleteTaskTypes.mutate(
          { ids, taskMappings },
          {
            onSuccess: (result) => {
              bulkResultToast(
                result,
                `Deleted ${result.success} type${result.success !== 1 ? "s" : ""}.`,
              );
              close();
              onSuccess?.();
            },
            onError: (err) => toast.error(err.message || "Failed to delete types."),
          },
        )
      }
    />
  );
}
