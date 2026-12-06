import { toast } from "sonner";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { useRelationshipTypeMutation } from "@/features/relationship-types/queries/useRelationshipTypeMutation";
import type { TaskRelationshipType } from "@/types/types";

type Props = {
  type: TaskRelationshipType;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

export function DeleteRelationshipTypeDialog({ type, open, onOpenChange }: Props) {
  const { deleteRelationshipType } = useRelationshipTypeMutation();
  const displayName = type.FromName || type.ToName || "Untitled Type";

  return (
    <ConfirmDeleteDialog
      open={open}
      onOpenChange={onOpenChange}
      title={`Delete "${displayName}"?`}
      description={
        (type.UsageCount ?? 0) > 0
          ? `This will also delete ${type.UsageCount} existing ${type.UsageCount === 1 ? "relationship" : "relationships"} of this type. This action cannot be undone.`
          : "This action cannot be undone."
      }
      busy={deleteRelationshipType.isPending}
      onConfirm={() =>
        deleteRelationshipType.mutate(type.ID, {
          onSuccess: () => toast(`Deleted "${displayName}".`),
          onError: () => toast.error("Failed to delete relationship type."),
        })
      }
    />
  );
}
