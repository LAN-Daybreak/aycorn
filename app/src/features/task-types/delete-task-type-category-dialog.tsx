import { TransferDeleteDialog } from "@/components/transfer-delete-dialog";
import { useTaskTypeCategoryMutation } from "@/features/task-types/queries/useTaskTypes";
import type { TaskTypeCategory } from "@/types/types";
import { toast } from "sonner";

type Props = {
  category: TaskTypeCategory;
  allCategories: TaskTypeCategory[];
  typeCount: number;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

export function DeleteTaskTypeCategoryDialog({
  category,
  allCategories,
  typeCount,
  open,
  onOpenChange,
}: Props) {
  const { deleteCategory } = useTaskTypeCategoryMutation();
  const displayName = category.Name !== "" ? category.Name : "Untitled Category";
  const hasTypes = typeCount > 0;

  return (
    <TransferDeleteDialog
      open={open}
      onOpenChange={onOpenChange}
      title={`Delete "${displayName}"?`}
      description={
        hasTypes
          ? "This category has task types. Choose a category to move them to before deleting."
          : "This category is empty and will be permanently deleted."
      }
      needsTransfer={hasTypes}
      isPending={deleteCategory.isPending}
      options={allCategories
        .filter((c) => c.ID !== category.ID)
        .map((c) => ({ id: c.ID, label: c.Name !== "" ? c.Name : "Untitled Category" }))}
      onConfirm={(transferCategoryId) =>
        deleteCategory.mutate(
          { id: category.ID, transferCategoryId },
          {
            onSuccess: () => toast(`Deleted "${displayName}".`),
            onError: (err) => toast.error(err.message || "Failed to delete category."),
          },
        )
      }
    />
  );
}
