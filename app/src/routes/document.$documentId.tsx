import { createFileRoute } from "@tanstack/react-router";
import { Page, PageContent, PageHeader } from "@/components/page/Page";
import { PageLoadError } from "@/components/page/page-load-error";
import { Skeleton } from "@/components/ui/skeleton";
import { HttpError } from "@/features/auth/auth-session";
import { DocumentPage } from "@/features/documents/document-page";
import { useDocumentQuery } from "@/features/documents/queries/useDocumentsQuery";
import { useProjectDetailsQuery } from "@/features/projects/queries/useProjects";
import { EMPTY_FILTERS } from "@/features/task-filters/task-filters";

export const Route = createFileRoute("/document/$documentId")({
  component: RouteComponent,
});

function RouteComponent() {
  const { documentId } = Route.useParams();
  const parsedDocumentId = Number(documentId);
  const isValidDocumentId =
    Number.isInteger(parsedDocumentId) && parsedDocumentId > 0;

  const {
    data: doc,
    isPending,
    error,
    failureReason,
    refetch,
  } = useDocumentQuery(isValidDocumentId ? parsedDocumentId : 0);

  const projectId = doc?.project ?? 0;
  const { data: projectDetails } = useProjectDetailsQuery(
    projectId,
    EMPTY_FILTERS,
    projectId > 0,
  );

  const loadError = error ?? failureReason;
  if (
    !isValidDocumentId ||
    (loadError instanceof HttpError && loadError.status === 404)
  ) {
    return <PageLoadError entity="document" notFound />;
  }

  if (isPending) {
    return (
      <Page>
        <PageHeader
          breadcrumb={[{ label: "Projects", to: "/" }, "Loading..."]}
        />
        <PageContent>
          <div className="mx-auto flex w-full max-w-4xl flex-col gap-4">
            <Skeleton className="h-8 w-2/3" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-3/4" />
          </div>
        </PageContent>
      </Page>
    );
  }

  if (!doc) {
    return (
      <PageLoadError
        entity="document"
        error={error}
        onRetry={() => void refetch()}
      />
    );
  }

  return (
    <Page>
      <PageHeader
        breadcrumb={[
          { label: "Projects", to: "/" },
          {
            label: projectDetails?.Project.Name || "Project",
            to: "/project/$projectId",
            params: { projectId: String(doc.project) },
          },
          {
            label: "Documents",
            to: "/project/$projectId",
            params: { projectId: String(doc.project) },
            search: { view: "documents" },
          },
          doc.title || "Untitled Document",
        ]}
      />
      <PageContent>
        <DocumentPage doc={doc} />
      </PageContent>
    </Page>
  );
}
