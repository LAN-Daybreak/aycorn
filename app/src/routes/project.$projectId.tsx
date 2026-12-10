import { useContext } from "react";
import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { AlertCircle, FolderX } from "lucide-react";
import { Page, PageContent, PageHeader } from "@/components/page/Page";
import { RelativeTimeWithTooltip } from "@/components/relative-time-with-tooltip";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import { ProjectContext, ProjectProvider } from "@/contexts/project-context";
import { HttpError } from "@/features/auth/auth-session";
import { ProjectDetails } from "@/features/projects/details/project-details";
import { useProjectDetailsQuery } from "@/features/projects/queries/useProjects";
import { EMPTY_FILTERS } from "@/features/task-filters/task-filters";

const PROJECT_VIEWS = ["list", "kanban", "month", "week"] as const;
type ProjectView = (typeof PROJECT_VIEWS)[number];

const parseView = (value: unknown): ProjectView =>
  typeof value === "string" &&
  (PROJECT_VIEWS as readonly string[]).includes(value)
    ? (value as ProjectView)
    : "list";

export const Route = createFileRoute("/project/$projectId")({
  component: RouteComponent,
  validateSearch: (search: Record<string, unknown>): { view?: ProjectView } => ({
    view: parseView(search.view),
  }),
});

function ProjectPageHeader() {
  const { Project } = useContext(ProjectContext);
  return (
    <PageHeader
      breadcrumb={[
        { label: "Projects", to: "/" },
        Project.Name || "New Project",
      ]}
    >
      <RelativeTimeWithTooltip
        className="hidden sm:flex"
        date={Project.TimeModified}
        label="Modified"
      />
    </PageHeader>
  );
}

function RouteComponent() {
  const { projectId } = Route.useParams();
  const { view } = Route.useSearch();
  const navigate = useNavigate({ from: Route.fullPath });
  const setView = (newView: string) =>
    navigate({ search: { view: parseView(newView) } });

  const parsedProjectId = Number(projectId);
  const isValidProjectId =
    Number.isInteger(parsedProjectId) && parsedProjectId > 0;
  const { data, isPending, isError, error, failureReason, refetch } =
    useProjectDetailsQuery(parsedProjectId, EMPTY_FILTERS, isValidProjectId);

  const activeError = error ?? failureReason;
  const isNotFound =
    !isValidProjectId ||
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
              <FolderX className="size-10 text-muted-foreground" />
              <h1 className="text-lg font-semibold">Project not found</h1>
              <EmptyDescription>
                This project may have been deleted or does not exist.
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
        <PageHeader
          breadcrumb={[{ label: "Projects", to: "/" }, "Loading..."]}
        />
        <PageContent>
          <div className="flex flex-col gap-4 w-full">
            <Skeleton className="h-9 w-64" />
            <Skeleton className="h-9 w-80" />
            <Skeleton className="h-48 w-full" />
          </div>
        </PageContent>
      </Page>
    );
  }

  if (isError || !data) {
    return (
      <Page>
        <PageHeader breadcrumb={[{ label: "Projects", to: "/" }, "Error"]} />
        <PageContent>
          <Empty className="border">
            <div className="flex flex-col items-center gap-2">
              <AlertCircle className="size-10 text-muted-foreground" />
              <h1 className="text-lg font-semibold">Failed to load project</h1>
              <EmptyDescription>
                {error instanceof Error && error.message
                  ? error.message
                  : "Something went wrong while loading this project."}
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
    <ProjectProvider key={parsedProjectId} defaultState={data.Project}>
      <Page>
        <ProjectPageHeader />
        <PageContent>
          <ProjectDetails
            projectId={parsedProjectId}
            view={view ?? "list"}
            setView={setView}
          />
        </PageContent>
      </Page>
    </ProjectProvider>
  );
}
