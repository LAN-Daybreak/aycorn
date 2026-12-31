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
import { useTaskFilters } from "@/features/task-filters/hooks/useTaskFilters";
import { useDebounce } from "@/hooks/use-debounce";

const PROJECT_VIEWS = [
  "list",
  "kanban",
  "month",
  "week",
  "documents",
  "github",
] as const;
type ProjectView = (typeof PROJECT_VIEWS)[number];

const parseView = (value: unknown): ProjectView =>
  typeof value === "string" &&
  (PROJECT_VIEWS as readonly string[]).includes(value)
    ? (value as ProjectView)
    : "list";

export const Route = createFileRoute("/project/$projectId")({
  component: RouteComponent,
  validateSearch: (
    search: Record<string, unknown>,
  ): { view?: ProjectView } => ({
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
  // Reset transient search and its debounce timer when changing projects.
  return <ProjectScreen key={projectId} projectId={Number(projectId)} />;
}

function ProjectScreen({ projectId }: { projectId: number }) {
  const { view = "list" } = Route.useSearch();
  const navigate = useNavigate({ from: Route.fullPath });
  const setView = (newView: string) =>
    navigate({ search: { view: parseView(newView) } });

  const isValidProjectId = Number.isInteger(projectId) && projectId > 0;
  const filtersApi = useTaskFilters(`project.${projectId}`);
  const search = useDebounce(filtersApi.filters.search, 200);
  // Calendar views already group by planned date. Project totals and links
  // come back unfiltered on every detail response, including filtered reads.
  const plannedFilterApplies = view !== "month" && view !== "week";
  const { data, isPending, isFetching, error, failureReason, refetch } =
    useProjectDetailsQuery(
      projectId,
      view === "documents" || view === "github"
        ? null
        : { ...filtersApi.filters, search },
      isValidProjectId,
      plannedFilterApplies,
    );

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
    <ProjectProvider defaultState={data.Project} taskLinks={data.TaskLinks}>
      <Page>
        <ProjectPageHeader />
        <PageContent>
          <ProjectDetails
            projectId={projectId}
            view={view}
            filtersApi={{ ...filtersApi, plannedFilterApplies }}
            data={data}
            isFetching={isFetching}
            setView={setView}
          />
        </PageContent>
      </Page>
    </ProjectProvider>
  );
}
