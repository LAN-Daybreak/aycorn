import { ProjectContext } from "@/contexts/project-context";
import { forwardRef, useContext } from "react";
import { EditableHeader } from "@/components/EditableHeader";
import { useProjectMutation } from "@/features/projects/queries/useProjects";

export const EditableProjectName = forwardRef<HTMLHeadingElement>(
  function EditableProjectName(_, ref) {
    const { Project, SetProject } = useContext(ProjectContext);
    const { updateProject } = useProjectMutation(Project.ID);

    return (
      <div className="grow flex flex-col text-wrap select-text">
        <EditableHeader
          ref={ref}
          value={Project.Name}
          setValue={(newName) => {
            if (newName !== Project.Name) {
              SetProject({
                ...Project,
                Name: newName,
              });
              updateProject.mutate({
                ...Project,
                Name: newName,
              });
            }
          }}
          placeholder="New Project..."
        />
      </div>
    );
  },
);
