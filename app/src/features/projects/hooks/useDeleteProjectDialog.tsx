import { useRef, useState } from "react";
import { DeleteProjectDialog } from "@/features/projects/delete-project-dialog";

// Mount only on demand and outside the menu so closing it doesn't unmount
// the confirmation or bubble dialog clicks through a navigable project card.
export function useDeleteProjectDialog(projectId: number) {
  const triggerRef = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);

  return {
    triggerRef,
    onDelete: () => setOpen(true),
    dialog: open && (
      <DeleteProjectDialog
        key={projectId}
        projectId={projectId}
        triggerRef={triggerRef}
        onClose={() => setOpen(false)}
      />
    ),
  };
}
