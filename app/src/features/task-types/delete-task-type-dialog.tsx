import { DynamicIcon, type IconName } from "lucide-react/dynamic";
import { TransferDeleteDialog } from "@/components/transfer-delete-dialog";
import { stageStrokeClass } from "@/features/stage/stage-palette";
import { useTaskTypesQuery } from "@/features/task-types/queries/useTaskTypes";
import { useTaskTypeMutation } from "@/features/task-types/queries/useTaskTypes";
import { cn } from "@/lib/utils";
import type { TaskTypeGlobal } from "@/types/types";
import { toast } from "sonner";

type Props = {
  type: TaskTypeGlobal;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

export function DeleteTaskTypeDialog({ type, open, onOpenChange }: Props) {
  const { data: allTypes = [] } = useTaskTypesQuery();
  const { deleteTaskType } = useTaskTypeMutation();

  const hasTasksToTransfer = type.TaskCount > 0;
  const displayName = type.Name !== "" ? type.Name : "Untitled Type";

  return (
    <TransferDeleteDialog
      open={open}
      onOpenChange={onOpenChange}
      title={`Delete "${displayName}"?`}
      description={
        hasTasksToTransfer
          ? `${type.TaskCount} ${type.TaskCount === 1 ? "task uses" : "tasks use"} this type. Choose a replacement type before deleting.`
          : "This action cannot be undone."
      }
      needsTransfer={hasTasksToTransfer}
      isPending={deleteTaskType.isPending}
      options={allTypes
        .filter((t) => t.ID !== type.ID)
        .map((t) => ({
          id: t.ID,
          label: t.Name !== "" ? t.Name : "Untitled Type",
          subtitle:
            t.TaskCount > 0
              ? t.TaskCount === 1
                ? "1 task"
                : `${t.TaskCount} tasks`
              : undefined,
          leading: (
            <DynamicIcon
              name={t.Icon as IconName}
              className={cn("size-4 shrink-0", stageStrokeClass(t.Color))}
            />
          ),
        }))}
      onConfirm={(transferId) =>
        deleteTaskType.mutate(
          { id: type.ID, transferTypeId: transferId ?? 0 },
          {
            onSuccess: () => toast(`Deleted "${displayName}".`),
            onError: (err) => toast.error(err.message || "Failed to delete type."),
          },
        )
      }
    />
  );
}
