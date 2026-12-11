import { Fragment, useMemo, useRef, useState } from "react";
import { FileTextIcon, PlusIcon, UploadIcon } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { ItemGroup, ItemSeparator } from "@/components/ui/item";
import { Skeleton } from "@/components/ui/skeleton";
import { DocumentEditorDrawer } from "@/features/documents/document-editor-drawer";
import {
  ACCEPTED_DOCUMENT_IMPORT_ACCEPT,
  countActiveDocumentFilters,
  EMPTY_DOCUMENT_FILTERS,
  type DocumentFilters,
  type DocumentsDisplayMode,
  type DocumentSummary,
} from "@/features/documents/document-types";
import { DocumentsBulkActionsToolbar } from "@/features/documents/documents-bulk-actions-toolbar";
import { DocumentsListRow } from "@/features/documents/documents-list-row";
import { DocumentsSearchResults } from "@/features/documents/documents-search-results";
import { DocumentsViewToolbar } from "@/features/documents/documents-view/documents-view-toolbar";
import { DocumentGraphView } from "@/features/documents/graph/document-graph-view";
import { useDocumentMutations } from "@/features/documents/queries/useDocumentMutations";
import {
  useProjectDocumentSearchQuery,
  useProjectDocumentsQuery,
  useProjectDocumentTagsQuery,
} from "@/features/documents/queries/useDocumentsQuery";
import { useDocumentImport } from "@/features/documents/use-document-import";
import { useDebounce } from "@/hooks/use-debounce";
import { useLocalStorage } from "@/hooks/useLocalStorage";
import { useSharedSelection } from "@/hooks/useSelection";
import { cn } from "@/lib/utils";

export function DocumentsView({ projectId }: { projectId: number }) {
  const [filters, setFilters] = useState<DocumentFilters>(
    EMPTY_DOCUMENT_FILTERS,
  );
  const [displayMode, setDisplayMode] = useLocalStorage<DocumentsDisplayMode>(
    `aycorn-documents-view-${projectId}`,
    "list",
  );
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [activeDocId, setActiveDocId] = useState<number | null>(null);
  const [focusTitleOnOpen, setFocusTitleOnOpen] = useState(false);

  const containerRef = useRef<HTMLDivElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const openDocument = (documentId: number, isNew = false) => {
    setActiveDocId(documentId);
    setFocusTitleOnOpen(isNew);
    setDrawerOpen(true);
  };

  const { importing, isDragOver, handleFileInputChange, dropZoneProps } =
    useDocumentImport({ projectId, containerRef, onImportedOne: openDocument });

  const debouncedSearch = useDebounce(filters.search, 200);
  const isSearchActive = debouncedSearch.trim() !== "";
  const queryFilters = useMemo<DocumentFilters>(
    () => ({ ...filters, search: debouncedSearch }),
    [filters, debouncedSearch],
  );

  const {
    data: documents = [],
    isPending,
    isError,
    refetch,
  } = useProjectDocumentsQuery(
    projectId,
    queryFilters,
    displayMode === "list" && !isSearchActive,
  );
  const {
    data: searchResults = [],
    isPending: isSearchPending,
    isError: isSearchError,
    refetch: refetchSearch,
  } = useProjectDocumentSearchQuery(projectId, queryFilters, isSearchActive);
  const { data: tags = [] } = useProjectDocumentTagsQuery(projectId);
  const { create, updateMetadata, deleteDocument } =
    useDocumentMutations(projectId);

  const highlightedNodeIds = useMemo(
    () =>
      isSearchActive
        ? new Set(searchResults.map((r) => r.document.id))
        : new Set<number>(),
    [isSearchActive, searchResults],
  );

  const selection = useSharedSelection();
  const selectedDocuments = useMemo(
    () =>
      displayMode === "list" && !isSearchActive
        ? documents.filter((d) => selection.selectedIds.has(String(d.id)))
        : [],
    [displayMode, isSearchActive, documents, selection.selectedIds],
  );

  const handleDisplayModeChange = (nextMode: DocumentsDisplayMode) => {
    setDisplayMode(nextMode);
    if (nextMode === "graph") {
      selection.clearSelection();
    }
  };

  const hasActiveFilters =
    filters.search.trim() !== "" || countActiveDocumentFilters(filters) > 0;

  const handleCreateDocument = async () => {
    try {
      const created = await create.mutateAsync();
      openDocument(created.id, true);
    } catch {
      // Mutation onError handles toast.
    }
  };

  const handleToggleOutdated = (doc: DocumentSummary) => {
    updateMetadata.mutate(
      { documentId: doc.id, isOutdated: !doc.isOutdated },
      {
        onSuccess: () => {
          toast(
            doc.isOutdated
              ? `Marked "${doc.title}" as current`
              : `Marked "${doc.title}" as outdated`,
          );
        },
      },
    );
  };

  const handleDeleteDocument = (doc: DocumentSummary) => {
    deleteDocument.mutate(doc.id, {
      onSuccess: () => {
        toast(`Deleted "${doc.title}"`);
        if (activeDocId === doc.id) {
          setDrawerOpen(false);
          setActiveDocId(null);
        }
      },
    });
  };

  return (
    <div
      ref={containerRef}
      className={cn(
        "relative flex h-full min-h-0 flex-col gap-3 rounded-lg border-2 border-transparent transition-colors",
        isDragOver && "border-dashed border-ring bg-accent/30",
      )}
      {...dropZoneProps}
    >
      <input
        ref={fileInputRef}
        type="file"
        accept={ACCEPTED_DOCUMENT_IMPORT_ACCEPT}
        multiple
        aria-label="Import documents"
        tabIndex={-1}
        className="sr-only"
        onChange={handleFileInputChange}
      />

      {isDragOver && (
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 z-20 flex flex-col items-center justify-center gap-2 rounded-lg bg-background/80 backdrop-blur-xs"
        >
          <UploadIcon className="size-8 text-primary" />
          <p className="text-sm font-medium text-foreground">
            Drop .md or .pdf files to import
          </p>
        </div>
      )}

      <DocumentsViewToolbar
        filters={filters}
        onFiltersChange={setFilters}
        displayMode={displayMode}
        onDisplayModeChange={handleDisplayModeChange}
        tags={tags}
        importing={importing}
        creating={create.isPending}
        onImport={() => fileInputRef.current?.click()}
        onCreate={() => void handleCreateDocument()}
      />

      <div className="flex-1 min-h-0 overflow-auto">
        {displayMode === "graph" ? (
          <DocumentGraphView
            key={projectId}
            projectId={projectId}
            filters={filters}
            highlightedNodeIds={highlightedNodeIds}
            onOpenEditor={openDocument}
            onResetFilters={() => setFilters(EMPTY_DOCUMENT_FILTERS)}
          />
        ) : isSearchActive ? (
          <DocumentsSearchResults
            query={debouncedSearch.trim()}
            results={searchResults}
            isPending={isSearchPending}
            isError={isSearchError}
            onRetry={() => void refetchSearch()}
            onResetFilters={() => setFilters(EMPTY_DOCUMENT_FILTERS)}
            onOpenDocument={(id) => openDocument(id)}
          />
        ) : isPending ? (
          <div className="flex flex-col gap-2 py-2">
            <Skeleton className="h-14 w-full rounded-md" />
            <Skeleton className="h-14 w-full rounded-md" />
            <Skeleton className="h-14 w-full rounded-md" />
          </div>
        ) : isError ? (
          <Empty>
            <EmptyDescription>Failed to load documents.</EmptyDescription>
            <Button variant="outline" size="sm" onClick={() => void refetch()}>
              Retry
            </Button>
          </Empty>
        ) : documents.length > 0 ? (
          <ItemGroup className="h-fit box-border rounded-md border p-1">
            {documents.map((doc, idx) => (
              <Fragment key={doc.id}>
                <DocumentsListRow
                  doc={doc}
                  onOpen={(d) => openDocument(d.id)}
                  onToggleOutdated={handleToggleOutdated}
                  onDelete={handleDeleteDocument}
                  deleting={deleteDocument.isPending}
                />
                {idx < documents.length - 1 && <ItemSeparator />}
              </Fragment>
            ))}
          </ItemGroup>
        ) : hasActiveFilters ? (
          <Empty>
            <FileTextIcon className="size-8 text-muted-foreground/60" />
            <EmptyDescription>
              No documents match the current filters.
            </EmptyDescription>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setFilters(EMPTY_DOCUMENT_FILTERS)}
            >
              Reset filters
            </Button>
          </Empty>
        ) : (
          <Empty>
            <FileTextIcon className="size-8 text-muted-foreground/60" />
            <EmptyDescription>
              No documents yet. Create a Markdown doc or drag &amp; drop .md /
              .pdf files here.
            </EmptyDescription>
            <div className="flex items-center gap-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => fileInputRef.current?.click()}
              >
                <UploadIcon className="size-4" />
                Import files
              </Button>
              <Button
                type="button"
                size="sm"
                onClick={() => void handleCreateDocument()}
              >
                <PlusIcon className="size-4" />
                New Document
              </Button>
            </div>
          </Empty>
        )}
      </div>

      <DocumentEditorDrawer
        projectId={projectId}
        documentId={activeDocId}
        focusTitleOnOpen={focusTitleOnOpen}
        open={drawerOpen}
        onSelectDocument={openDocument}
        onOpenChange={(nextOpen) => {
          setDrawerOpen(nextOpen);
          if (!nextOpen) {
            setActiveDocId(null);
          }
        }}
      />

      <DocumentsBulkActionsToolbar
        projectId={projectId}
        selectedDocuments={selectedDocuments}
        tags={tags}
        onClear={selection.clearSelection}
      />
    </div>
  );
}
