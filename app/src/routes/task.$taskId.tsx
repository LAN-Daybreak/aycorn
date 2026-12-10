import { useContext } from "react";
import { createFileRoute, Link } from "@tanstack/react-router";
import { AlertCircle, FileQuestion } from "lucide-react";
import { Page, PageContent, PageHeader } from "@/components/page/Page";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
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
    isError,
    error,
    failureReason,
    refetch,
  } = useTaskQuery(isValidTaskId ? parsedTaskId : 0);

  const activeError = error ?? failureReason;
  const isNotFound =
    !isValidTaskId ||
    (activeError instanceof HttpError && activeError.status === 404);

  if (isNotFound) {
    return (
      <Page>
        <PageHeader
          breadcrumb={[{ label: "Projects", to: "/" }, "Not Found"]}
        />
        <PageContent>
          <Empty className="border">
            <div className="flex flex-col items-center gap-2">
              <FileQuestion className="size-10 text-muted-foreground" />
              <h1 className="text-lg font-semibold">Task not found</h1>
              <EmptyDescription>
                This task may have been deleted or does not exist.
              </EmptyDescription>
            </div>
            <Button asChild variant="outline">
              <Link to="/">Back to Projects</Link>
            </Button>
          </Empty>
        </PageContent>
      </Page>
    );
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

  if (isError || !task) {
    return (
      <Page>
        <PageHeader breadcrumb={[{ label: "Projects", to: "/" }, "Error"]} />
        <PageContent>
          <Empty className="border">
            <div className="flex flex-col items-center gap-2">
              <AlertCircle className="size-10 text-muted-foreground" />
              <h1 className="text-lg font-semibold">Failed to load task</h1>
              <EmptyDescription>
                {error instanceof Error && error.message
                  ? error.message
                  : "Something went wrong while loading this task."}
              </EmptyDescription>
            </div>
            <div className="flex items-center gap-2">
              <Button variant="outline" onClick={() => void refetch()}>
                Retry
              </Button>
              <Button asChild variant="ghost">
                <Link to="/">Back to Projects</Link>
              </Button>
            </div>
          </Empty>
        </PageContent>
      </Page>
    );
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
