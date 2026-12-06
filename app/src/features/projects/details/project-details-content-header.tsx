import { useRef, useState } from "react";
import { useFocusAndSelect } from "@/hooks/useFocusAndSelect";
import { EditableProjectName } from "@/features/projects/details/editable-project-name";
import { ProjectIconPicker } from "@/features/projects/project-icon-picker";
import { ProjectDropdownMenu } from "@/features/projects/details/pageHeader/project-dropdown-menu";
import { DeleteProjectDialog } from "@/features/projects/details/pageHeader/confirm-delete-project-dialog";
import { Ellipsis } from "lucide-react";

export function ProjectContentHeader() {
  const [isDeleteDialogOpen, setIsDeleteDialogOpen] = useState(false);
  const editableRef = useRef<HTMLHeadingElement>(null);
  const focusAndSelect = useFocusAndSelect(editableRef);

  return (
    <>
      <div className="flex items-center gap-2">
        <ProjectIconPicker />

        <EditableProjectName ref={editableRef} />

        <ProjectDropdownMenu
          onRenameClick={() => setTimeout(focusAndSelect, 0)}
          onDeleteClick={() => setIsDeleteDialogOpen(true)}
        >
          <Ellipsis />
        </ProjectDropdownMenu>
      </div>

      <DeleteProjectDialog
        open={isDeleteDialogOpen}
        onOpenChange={setIsDeleteDialogOpen}
      />
    </>
  );
}
