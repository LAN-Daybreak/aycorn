import { useContext } from "react";
import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Page, PageContent, PageHeader } from "@/components/page/Page";
import { RelativeTimeWithTooltip } from "@/components/relative-time-with-tooltip";
import { ProjectContext, ProjectProvider } from "@/contexts/project-context";
import { ProjectDetails } from "@/features/projects/details/project-details";

export const Route = createFileRoute("/project/$projectId")({
  component: RouteComponent,
  validateSearch: (search: Record<string, unknown>): { view?: string } => ({
    view: (search.view as string) ?? "list",
  }),
});

function ProjectPageHeader() {
  const { Project } = useContext(ProjectContext);
  return (
    <PageHeader breadcrumb={[{ label: "Projects", to: "/" }, Project.Name]}>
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
  const setView = (newView: string) => navigate({ search: { view: newView } });

  return (
    <ProjectProvider>
      <Page>
        <ProjectPageHeader />
        <PageContent>
          <ProjectDetails
            projectId={Number.parseInt(projectId)}
            view={view ?? "list"}
            setView={setView}
          />
        </PageContent>
      </Page>
    </ProjectProvider>
  );
}
