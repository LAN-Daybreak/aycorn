import { useContext, useEffect, useState } from "react";
import { toast } from "sonner";
import { Skeleton } from "@/components/ui/skeleton";
import { ProjectContext } from "@/contexts/project-context";
import { EMPTY_FILTERS } from "@/features/task-filters/task-filters";
import { RichEditor } from "@/features/editor/rich-editor";
import { useProjectDetailsQuery } from "@/features/projects/queries/useProjects";
import { TaskActionsMenu } from "@/features/task/header/task-actions-menu";
import TaskTypeBadge from "@/features/task/properties/task-type-badge";
import { WorkflowStageChip } from "@/features/workflows/shared/workflow-stage-chip";
import { useTaskEditorActions } from "@/features/task/use-task-editor-actions";
import { TaskPropertiesCollapsible } from "@/features/task/task-properties-collapsible";

export function TaskPage({ projectId }: { projectId: number }) {
  const {
    SetProject,
    SetWorkflow,
    SetStages,
    SetChecklists,
    SetTasks,
    Stages,
  } = useContext(ProjectContext);
  const [propertiesOpen, setPropertiesOpen] = useState(true);
  const {
    task,
    deleteTask,
    editorReady,
    handleTaskChanges,
    handleEditorValueChange,
    handleCopyAsMarkdown,
    handleCopyAsPlainText,
    handleEditorReady,
  } = useTaskEditorActions(projectId);

  const { isPending, isFetching, data } = useProjectDetailsQuery(
    projectId,
    EMPTY_FILTERS,
    true,
  );

  useEffect(() => {
    if (data && !isPending && !isFetching) {
      SetTasks(data.Tasks);
      SetChecklists(data.Checklists);
      SetProject(data.Project);
      SetWorkflow(data.Workflow);
      SetStages(data.Stages);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data, isFetching, isPending]);

  const stage = Stages.find((s) => s.ID === task.Stage);

  const handleDelete = () => {
    const taskName = task.Name === "" ? "Untitled Task" : task.Name;
    deleteTask.mutate(task.ID, {
      onSuccess: () => {
        toast(`Deleted '${taskName}'`);
        window.history.back();
      },
      onError: () => toast.error(`Failed deleting '${taskName}'`),
    });
  };

  if (isPending) {
    return (
      <div className="flex flex-col gap-4 p-3 sm:p-6 max-w-4xl w-full">
        <Skeleton className="h-8 w-2/3" />
        <Skeleton className="h-4 w-full" />
        <Skeleton className="h-4 w-full" />
        <Skeleton className="h-4 w-3/4" />
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2 w-full">
      <TaskPropertiesCollapsible
        task={task}
        stage={stage}
        open={propertiesOpen}
        onOpenChange={setPropertiesOpen}
        onTaskChange={handleTaskChanges}
        contentClassName="my-2"
        headerActions={
          <TaskActionsMenu
            task={task}
            projectId={projectId}
            onDelete={handleDelete}
            onCopyAsMarkdown={handleCopyAsMarkdown}
            onCopyAsPlainText={handleCopyAsPlainText}
            isEditorReady={editorReady}
            triggerClassName="shrink-0 self-start"
          />
        }
        leadingBadges={
          <>
            <TaskTypeBadge type={task.Type} />
            {stage && (
              <WorkflowStageChip className="rounded-full" stage={stage} />
            )}
          </>
        }
      />

      <RichEditor
        key={task.ID}
        taskId={task.ID}
        onDebounceChange={handleEditorValueChange}
        onEditorReady={handleEditorReady}
        debounceDuration={250}
        initialValue={task.Body && task.Body.length > 0 ? task.Body : []}
        className="px-2"
      />
    </div>
  );
}
