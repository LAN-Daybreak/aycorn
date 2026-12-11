import React, {
  type ChangeEvent,
  type DragEvent,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  FileTextIcon,
  PlusIcon,
  SearchIcon,
  UploadIcon,
  XIcon,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { ItemGroup, ItemSeparator } from "@/components/ui/item";
import { Skeleton } from "@/components/ui/skeleton";
import { DocumentEditorDrawer } from "@/features/documents/document-editor-drawer";
import {
  ACCEPTED_DOCUMENT_IMPORT_ACCEPT,
  countActiveDocumentFilters,
  EMPTY_DOCUMENT_FILTERS,
  MAX_DOCUMENT_IMPORT_BYTES,
  type DocumentFilters,
  type DocumentSummary,
} from "@/features/documents/document-types";
import { DocumentsBulkActionsToolbar } from "@/features/documents/documents-bulk-actions-toolbar";
import { DocumentsFilterDrawer } from "@/features/documents/documents-filter-drawer";
import { DocumentsListRow } from "@/features/documents/documents-list-row";
import { useDocumentMutations } from "@/features/documents/queries/useDocumentMutations";
import {
  useProjectDocumentsQuery,
  useProjectDocumentTagsQuery,
} from "@/features/documents/queries/useDocumentsQuery";
import { deserializeMarkdownToPlate } from "@/features/editor/markdown-utils";
import { useDebounce } from "@/hooks/use-debounce";
import { useSharedSelection } from "@/hooks/useSelection";
import { cn } from "@/lib/utils";

const MARKDOWN_EXT_RE = /\.(md|markdown)$/i;
const PDF_EXT_RE = /\.pdf$/i;

const isSupportedImportFile = (file: File): boolean =>
  MARKDOWN_EXT_RE.test(file.name) || PDF_EXT_RE.test(file.name);

export function DocumentsView({ projectId }: { projectId: number }) {
  const [filters, setFilters] = useState<DocumentFilters>(
    EMPTY_DOCUMENT_FILTERS,
  );
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [activeDocId, setActiveDocId] = useState<number | null>(null);
  const [isDragOver, setIsDragOver] = useState(false);
  const [importing, setImporting] = useState(false);

  const fileInputRef = useRef<HTMLInputElement>(null);
  const dragDepthRef = useRef(0);

  const debouncedSearch = useDebounce(filters.search, 200);
  const queryFilters = useMemo<DocumentFilters>(
    () => ({ ...filters, search: debouncedSearch }),
    [filters, debouncedSearch],
  );

  const {
    data: documents = [],
    isPending,
    isError,
    refetch,
  } = useProjectDocumentsQuery(projectId, queryFilters);
  const { data: tags = [] } = useProjectDocumentTagsQuery(projectId);
  const { create, importFile, updateMetadata, deleteDocument } =
    useDocumentMutations(projectId);

  const selection = useSharedSelection();
  const selectedDocuments = useMemo(
    () => documents.filter((d) => selection.selectedIds.has(String(d.id))),
    [documents, selection.selectedIds],
  );

  const hasActiveFilters =
    filters.search.trim() !== "" || countActiveDocumentFilters(filters) > 0;

  const handleCreateDocument = async () => {
    try {
      const created = await create.mutateAsync({});
      setActiveDocId(created.id);
      setDrawerOpen(true);
    } catch {
      // Mutation onError handles toast.
    }
  };

  const handleImportFiles = async (files: File[]) => {
    if (files.length === 0 || importing) return;

    const validFiles: File[] = [];
    for (const file of files) {
      if (!isSupportedImportFile(file)) {
        toast.error(
          `Unsupported file "${file.name}". Only .md, .markdown, and .pdf files can be imported.`,
        );
        continue;
      }
      if (file.size === 0) {
        toast.error(`File "${file.name}" is empty.`);
        continue;
      }
      if (file.size > MAX_DOCUMENT_IMPORT_BYTES) {
        toast.error(`File "${file.name}" exceeds the 24 MiB limit.`);
        continue;
      }
      validFiles.push(file);
    }

    if (validFiles.length === 0) return;

    setImporting(true);
    const loadingToast = toast.loading(
      validFiles.length === 1
        ? `Importing "${validFiles[0].name}"...`
        : `Importing ${validFiles.length} documents...`,
    );

    let importedCount = 0;
    let lastImportedId: number | null = null;
    try {
      for (const file of validFiles) {
        try {
          let body;
          if (MARKDOWN_EXT_RE.test(file.name)) {
            const text = await file.text();
            body = deserializeMarkdownToPlate(text);
          }
          const created = await importFile.mutateAsync({ file, body });
          importedCount += 1;
          lastImportedId = created.id;
        } catch {
          // importFile.onError already surfaces the error toast.
        }
      }
    } finally {
      toast.dismiss(loadingToast);
      setImporting(false);
    }

    if (importedCount > 0) {
      toast(
        importedCount === 1
          ? "Imported 1 document"
          : `Imported ${importedCount} documents`,
      );
      if (importedCount === 1 && lastImportedId !== null) {
        setActiveDocId(lastImportedId);
        setDrawerOpen(true);
      }
    }
  };

  const handleFileInputChange = (e: ChangeEvent<HTMLInputElement>) => {
    const selected = e.target.files ? Array.from(e.target.files) : [];
    e.target.value = "";
    if (selected.length > 0) {
      void handleImportFiles(selected);
    }
  };

  const handleDragEnter = (e: DragEvent<HTMLDivElement>) => {
    if (!e.dataTransfer.types.includes("Files")) return;
    e.preventDefault();
    dragDepthRef.current += 1;
    setIsDragOver(true);
  };

  const handleDragOver = (e: DragEvent<HTMLDivElement>) => {
    if (!e.dataTransfer.types.includes("Files")) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "copy";
  };

  const handleDragLeave = (e: DragEvent<HTMLDivElement>) => {
    if (!e.dataTransfer.types.includes("Files")) return;
    e.preventDefault();
    dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);
    if (dragDepthRef.current === 0) {
      setIsDragOver(false);
    }
  };

  const handleDrop = (e: DragEvent<HTMLDivElement>) => {
    e.preventDefault();
    dragDepthRef.current = 0;
    setIsDragOver(false);
    const dropped = e.dataTransfer?.files ? Array.from(e.dataTransfer.files) : [];
    if (dropped.length > 0) {
      void handleImportFiles(dropped);
    }
  };

  const handleOpenDocument = (doc: DocumentSummary) => {
    setActiveDocId(doc.id);
    setDrawerOpen(true);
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
      className={cn(
        "relative flex h-full min-h-0 flex-col gap-3 rounded-lg transition-colors",
        isDragOver && "bg-accent/30 ring-2 ring-ring ring-dashed",
      )}
      onDragEnter={handleDragEnter}
      onDragOver={handleDragOver}
      onDragLeave={handleDragLeave}
      onDrop={handleDrop}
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

      <div className="flex flex-col gap-2 sm:flex-row">
        <div className="flex flex-1 items-center gap-2">
          <div className="relative flex-1 max-w-sm">
            <SearchIcon className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              type="search"
              value={filters.search}
              onChange={(e) =>
                setFilters((prev) => ({ ...prev, search: e.target.value }))
              }
              placeholder="Search documents..."
              aria-label="Search documents"
              className="pl-8 pr-8"
            />
            {filters.search !== "" && (
              <button
                type="button"
                aria-label="Clear search"
                onClick={() =>
                  setFilters((prev) => ({ ...prev, search: "" }))
                }
                className="absolute top-1/2 right-2 -translate-y-1/2 rounded p-0.5 text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <XIcon className="size-3.5" />
              </button>
            )}
          </div>

          <DocumentsFilterDrawer
            filters={filters}
            onChange={setFilters}
            tags={tags}
          />
        </div>

        <div className="flex items-center justify-between gap-2 sm:justify-end">
          <Button
            type="button"
            variant="outline"
            disabled={importing}
            onClick={() => fileInputRef.current?.click()}
          >
            <UploadIcon className="size-4" />
            Import
          </Button>
          <Button
            type="button"
            disabled={create.isPending}
            onClick={() => void handleCreateDocument()}
          >
            <PlusIcon className="size-4" />
            New Document
          </Button>
        </div>
      </div>

      <div className="flex-1 min-h-0 overflow-auto">
        {isPending ? (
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
              <React.Fragment key={doc.id}>
                <DocumentsListRow
                  doc={doc}
                  onOpen={handleOpenDocument}
                  onToggleOutdated={handleToggleOutdated}
                  onDelete={handleDeleteDocument}
                  deleting={deleteDocument.isPending}
                />
                {idx < documents.length - 1 && <ItemSeparator />}
              </React.Fragment>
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
        documentId={activeDocId}
        open={drawerOpen}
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
