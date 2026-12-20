import { useContext } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Page, PageContent, PageHeader } from "@/components/page/Page";
import { PageLoadError } from "@/components/page/page-load-error";
import { RelativeTimeWithTooltip } from "@/components/relative-time-with-tooltip";
import { Skeleton } from "@/components/ui/skeleton";
import { ProjectContext, ProjectProvider } from "@/contexts/project-context";
import { HttpError } from "@/features/auth/auth-session";
import { ProjectDetails } from "@/features/projects/details/project-details";
import { useProjectDetailsQuery } from "@/features/projects/queries/useProjects";
import { EMPTY_FILTERS } from "@/features/task-filters/task-filters";

const PROJECT_VIEWS = ["list", "kanban", "month", "week", "documents"] as const;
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
  // Gates the page on the project existing and seeds the breadcrumb; with the
  // default filters it shares ProjectDetails' cache entry.
  const { data, isPending, error, failureReason, refetch } =
    useProjectDetailsQuery(parsedProjectId, EMPTY_FILTERS, isValidProjectId);

  // failureReason surfaces a 404 on the first attempt instead of after the
  // default retries; a missing project never comes back on retry.
  const loadError = error ?? failureReason;
  if (
    !isValidProjectId ||
    (loadError instanceof HttpError && loadError.status === 404)
  ) {
    return <PageLoadError entity="project" notFound />;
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

  // Only replace the page when there is nothing to show: a failed background
  // refetch keeps the loaded project on screen.
  if (!data) {
    return (
      <PageLoadError
        entity="project"
        error={error}
        onRetry={() => void refetch()}
      />
    );
  }

  return (
    <ProjectProvider
      key={parsedProjectId}
      defaultState={data.Project}
      taskLinks={data.TaskLinks}
    >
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
