import {
  defaultTaskContextValue,
  TaskContext,
} from "@/contexts/task-context";
import { useTaskMutation } from "@/queries/useTaskMutation";
import TaskEditorDrawer from "@/features/task/task-editor-drawer-trigger";
import { Button } from "@/components/ui/button";
import { Plus } from "lucide-react";
import { useCallback, useContext } from "react";
import { ProjectContext } from "@/contexts/project-context";
import type { ChecklistTask, Task } from "@/types/types";
import { Slot } from "@radix-ui/react-slot";
import { getDefaultChecklistId } from "@/features/checklists/default-checklist";
import { toApiDate } from "@/utils/date";

export function NewTaskEditorDrawer({
  setTaskDrawerOpen,
  stageId,
  date,
  startTime,
  children,
}: {
  setTaskDrawerOpen?: (open: boolean) => void;
  stageId?: number;
  date?: Date;
  startTime?: { hour: number; minute: number };
  children?: React.ReactNode;
}) {
  const { setState: setTask } = useContext(TaskContext);
  const { Project, Checklists, Stages } = useContext(ProjectContext);
  const { create } = useTaskMutation(Project.ID);

  const handleAddTask = useCallback(() => {
    const resolvedStage =
      stageId ?? Stages.find((s) => s.Type === "open")?.ID ?? Stages[0]?.ID ?? 0;

    let dateOverrides: Partial<Task> = {};
    if (date && startTime) {
      const start = new Date(date);
      start.setHours(startTime.hour, startTime.minute);
      const end = new Date(date);
      end.setHours(startTime.hour, startTime.minute + 30);
      dateOverrides = { TimePlannedStart: toApiDate(start), TimePlannedEnd: toApiDate(end) };
    } else if (date) {
      dateOverrides = { TimePlannedStart: toApiDate(date) };
    }

    create.mutate(
      {
        ...defaultTaskContextValue.state,
        Checklist: getDefaultChecklistId(Checklists),
        Stage: resolvedStage,
        ...dateOverrides,
      },
      { onSuccess: (newTask: ChecklistTask) => setTask(newTask) },
    );
  }, [create, Checklists, Stages, setTask, stageId, date, startTime]);

  return (
    <TaskEditorDrawer
      onRetryCreate={create.isError ? handleAddTask : undefined}
      onOpenChange={(open) => {
        setTaskDrawerOpen?.(open);
        if (!open) {
          // Detach any late creation callback from this closed drawer.
          create.reset();
          setTask(defaultTaskContextValue.state);
        }
      }}
    >
      <Slot onClick={handleAddTask}>
        {children ?? (
          <Button className="hover:cursor-pointer">
            <Plus />
            New Task
          </Button>
        )}
      </Slot>
    </TaskEditorDrawer>
  );
}
