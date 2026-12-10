import { Link } from "@tanstack/react-router";
import { AlertCircle, SearchX } from "lucide-react";
import { Page, PageContent, PageHeader } from "@/components/page/Page";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";

type PageLoadErrorProps = { entity: string } & (
  | { notFound: true; error?: never; onRetry?: never }
  | { notFound?: false; error: unknown; onRetry: () => void }
);

/** Full-page state for a detail route whose entity is missing or failed to load. */
export function PageLoadError({
  entity,
  notFound,
  error,
  onRetry,
}: PageLoadErrorProps) {
  const Icon = notFound ? SearchX : AlertCircle;
  const message =
    error instanceof Error && error.message
      ? error.message
      : `Something went wrong while loading this ${entity}.`;

  return (
    <Page>
      <PageHeader
        breadcrumb={[
          { label: "Projects", to: "/" },
          notFound ? "Not Found" : "Error",
        ]}
      />
      <PageContent>
        <Empty className="border" role={notFound ? undefined : "alert"}>
          <div className="flex flex-col items-center gap-2">
            <Icon className="size-10 text-muted-foreground" aria-hidden="true" />
            <h1 className="text-lg font-semibold">
              {notFound
                ? `${entity[0].toUpperCase()}${entity.slice(1)} not found`
                : `Failed to load ${entity}`}
            </h1>
            <EmptyDescription>
              {notFound
                ? `This ${entity} may have been deleted or does not exist.`
                : message}
            </EmptyDescription>
          </div>
          <div className="flex items-center gap-2">
            {onRetry && (
              <Button variant="outline" onClick={onRetry}>
                Retry
              </Button>
            )}
            <Button asChild variant={onRetry ? "ghost" : "outline"}>
              <Link to="/">Back to Projects</Link>
            </Button>
          </div>
        </Empty>
      </PageContent>
    </Page>
  );
}
