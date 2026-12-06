import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { ProjectContext } from "@/contexts/project-context";
import { TaskContext } from "@/contexts/task-context";
import { useContext } from "react";

export default function UpcomingRowProjectChecklist() {
  const {
    state: { ChecklistName },
  } = useContext(TaskContext);
  const { Project } = useContext(ProjectContext);

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span className="self-start max-w-full truncate text-xs text-muted-foreground">
          {Project.Name} · {ChecklistName}
        </span>
      </TooltipTrigger>
      {ChecklistName && (
        <TooltipContent>
          {Project.Name} · {ChecklistName}
        </TooltipContent>
      )}
    </Tooltip>
  );
}
