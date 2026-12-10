import { useContext } from "react";
import { createFileRoute } from "@tanstack/react-router";
import { Page, PageContent, PageHeader } from "@/components/page/Page";
import { PageLoadError } from "@/components/page/page-load-error";
import { Skeleton } from "@/components/ui/skeleton";
import { ProjectContext, ProjectProvider } from "@/contexts/project-context";
import { TaskContext, TaskProvider } from "@/contexts/task-context";
import { HttpError } from "@/features/auth/auth-session";
import { TaskPage } from "@/features/task/task-page/task-page";
import { useTaskQuery } from "@/queries/useTaskQuery";

export const Route = createFileRoute("/task/$taskId")({
  component: RouteComponent,
});

function TaskPageHeader({ projectId }: { projectId: number }) {
  const { Project } = useContext(ProjectContext);
  const { state: task } = useContext(TaskContext);

  return (
    <PageHeader
      breadcrumb={[
        { label: "Projects", to: "/" },
        {
          label: Project.Name || "Project",
          to: "/project/$projectId",
          params: { projectId: String(projectId) },
        },
        task.Name || "Task",
      ]}
    />
  );
}

function RouteComponent() {
  const { taskId } = Route.useParams();
  const parsedTaskId = Number(taskId);
  const isValidTaskId = Number.isInteger(parsedTaskId) && parsedTaskId > 0;
  const {
    data: task,
    isPending,
    error,
    failureReason,
    refetch,
  } = useTaskQuery(isValidTaskId ? parsedTaskId : 0);

  // failureReason surfaces a 404 on the first attempt instead of after the
  // default retries; a missing task never comes back on retry.
  const loadError = error ?? failureReason;
  if (
    !isValidTaskId ||
    (loadError instanceof HttpError && loadError.status === 404)
  ) {
    return <PageLoadError entity="task" notFound />;
  }

  if (isPending) {
    return (
      <Page>
        <PageHeader breadcrumb={[{ label: "Projects", to: "/" }, "Loading..."]} />
        <PageContent>
          <div className="flex flex-col gap-4 max-w-4xl w-full">
            <Skeleton className="h-8 w-2/3" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-3/4" />
          </div>
        </PageContent>
      </Page>
    );
  }

  // Only replace the page when there is nothing to show: a failed background
  // refetch keeps the loaded task on screen.
  if (!task) {
    return <PageLoadError entity="task" error={error} onRetry={() => void refetch()} />;
  }

  return (
    <ProjectProvider>
      {/*
        TaskProvider seeds its state once, so a task that moves to another
        project would keep pointing at the old project's stage and checklist.
        Keying on the project remounts it with the refetched task.
      */}
      <TaskProvider key={task.ProjectID} defaultState={task}>
        <Page>
          <TaskPageHeader projectId={task.ProjectID} />
          <PageContent>
            <TaskPage projectId={task.ProjectID} />
          </PageContent>
        </Page>
      </TaskProvider>
    </ProjectProvider>
  );
}
