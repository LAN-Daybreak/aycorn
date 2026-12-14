import { NetworkIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";

/** Pending, error, and empty states shown in place of the graph canvas. */
export function GraphCanvasStatus({
  status,
  onRetry,
  onResetFilters,
}: {
  status: "pending" | "error" | "empty";
  onRetry: () => void;
  onResetFilters: () => void;
}) {
  if (status === "pending") {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-8">
        <Skeleton className="size-24 rounded-full" />
        <Skeleton className="h-4 w-48" />
      </div>
    );
  }

  return (
    <div className="flex h-full items-center justify-center p-8">
      {status === "error" ? (
        <Empty>
          <EmptyDescription>Failed to load knowledge graph.</EmptyDescription>
          <Button variant="outline" size="sm" onClick={onRetry}>
            Retry
          </Button>
        </Empty>
      ) : (
        <Empty>
          <NetworkIcon className="size-8 text-muted-foreground/60" />
          <EmptyDescription>
            No documents to display in the knowledge graph.
          </EmptyDescription>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={onResetFilters}
          >
            Reset filters
          </Button>
        </Empty>
      )}
    </div>
  );
}
