import { Fragment } from "react";
import { FileTextIcon, PlusIcon, UploadIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { ItemGroup, ItemSeparator } from "@/components/ui/item";
import { Skeleton } from "@/components/ui/skeleton";
import type { DocumentSummary } from "@/features/documents/document-types";
import { DocumentsListRow } from "@/features/documents/documents-list-row";

/** List-mode body of the documents view: pending, error, list, and empty states. */
export function DocumentsListContent({
  documents,
  isPending,
  isError,
  hasActiveFilters,
  deleting,
  onRetry,
  onResetFilters,
  onOpen,
  onToggleOutdated,
  onDelete,
  onImport,
  onCreate,
}: {
  documents: DocumentSummary[];
  isPending: boolean;
  isError: boolean;
  hasActiveFilters: boolean;
  deleting: boolean;
  onRetry: () => void;
  onResetFilters: () => void;
  onOpen: (doc: DocumentSummary) => void;
  onToggleOutdated: (doc: DocumentSummary) => void;
  onDelete: (doc: DocumentSummary) => void;
  onImport: () => void;
  onCreate: () => void;
}) {
  if (isPending) {
    return (
      <div className="flex flex-col gap-2 py-2">
        <Skeleton className="h-14 w-full rounded-md" />
        <Skeleton className="h-14 w-full rounded-md" />
        <Skeleton className="h-14 w-full rounded-md" />
      </div>
    );
  }

  if (isError) {
    return (
      <Empty>
        <EmptyDescription>Failed to load documents.</EmptyDescription>
        <Button variant="outline" size="sm" onClick={onRetry}>
          Retry
        </Button>
      </Empty>
    );
  }

  if (documents.length > 0) {
    return (
      <ItemGroup className="h-fit box-border rounded-md border p-1">
        {documents.map((doc, idx) => (
          <Fragment key={doc.id}>
            <DocumentsListRow
              doc={doc}
              onOpen={onOpen}
              onToggleOutdated={onToggleOutdated}
              onDelete={onDelete}
              deleting={deleting}
            />
            {idx < documents.length - 1 && <ItemSeparator />}
          </Fragment>
        ))}
      </ItemGroup>
    );
  }

  if (hasActiveFilters) {
    return (
      <Empty>
        <FileTextIcon className="size-8 text-muted-foreground/60" />
        <EmptyDescription>
          No documents match the current filters.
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
    );
  }

  return (
    <Empty>
      <FileTextIcon className="size-8 text-muted-foreground/60" />
      <EmptyDescription>
        No documents yet. Create a Markdown doc or drag &amp; drop .md / .pdf
        files here.
      </EmptyDescription>
      <div className="flex items-center gap-2">
        <Button type="button" variant="outline" size="sm" onClick={onImport}>
          <UploadIcon className="size-4" />
          Import files
        </Button>
        <Button type="button" size="sm" onClick={onCreate}>
          <PlusIcon className="size-4" />
          New Document
        </Button>
      </div>
    </Empty>
  );
}
