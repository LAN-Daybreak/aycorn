import { useEffect, useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import {
  ArchiveIcon,
  CheckCircle2Icon,
  CopyIcon,
  DownloadIcon,
  EllipsisIcon,
  Trash2Icon,
} from "lucide-react";
import { toast } from "sonner";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Separator } from "@/components/ui/separator";
import { DocumentChainBar } from "@/features/documents/document-chain-bar";
import { DocumentDetailsHeader } from "@/features/documents/document-details-header";
import { DocumentLinkedTasksSection } from "@/features/documents/document-linked-tasks-section";
import { DocumentLinksSection } from "@/features/documents/document-links-section";
import { DocumentPdfPlaceholder } from "@/features/documents/document-pdf-placeholder";
import {
  triggerDocumentDownload,
  type DocumentDetail,
} from "@/features/documents/document-types";
import {
  resolveDocumentInitialBody,
  useDocumentEditorActions,
} from "@/features/documents/use-document-editor-actions";
import { useOwnDocumentLinkContext } from "@/features/documents/use-own-document-link-context";
import { scrollToDocumentHeadingWhenReady } from "@/features/editor/document-headings";
import { EditorSaveError } from "@/features/editor/editor-save-error";
import { DocumentLinkContext } from "@/features/editor/document-link-context";
import { RichEditor } from "@/features/editor/rich-editor";
import { stageBadgeClass } from "@/features/stage/stage-palette";

export function DocumentPage({ doc }: { doc: DocumentDetail }) {
  const navigate = useNavigate();
  const [deleteOpen, setDeleteOpen] = useState(false);

  const {
    editorReady,
    updateMetadata,
    deleteDocument,
    handleEditorValueChange,
    handleEditorReady,
    titleRef,
    title,
    commitTitle,
    saveFailed,
    flushPendingSaves,
    handleCopyAsMarkdown,
    handleUploadImage,
  } = useDocumentEditorActions(doc, doc.project);

  const initialBody = useMemo(
    () => (doc.kind === "markdown" ? resolveDocumentInitialBody(doc) : []),
    [doc],
  );

  // This page stays mounted across /document/$id links, so the link handler
  // flushes the outgoing document's edits before navigating.
  const documentLinkContextValue = useOwnDocumentLinkContext({
    doc,
    flushPendingSaves,
  });

  // Scroll smoothly to `#slug` and highlight it when visiting /document/$id#slug.
  useEffect(() => {
    if (!editorReady || doc.kind !== "markdown") return;

    let cancelScroll = () => {};
    const scrollFromHash = () => {
      cancelScroll();
      const rawHash = window.location.hash.replace(/^#/, "");
      if (!rawHash) return;
      let slug = rawHash;
      try {
        slug = decodeURIComponent(rawHash);
      } catch {
        // Keep rawHash when malformed percent-encoding is present.
      }
      cancelScroll = scrollToDocumentHeadingWhenReady(document, slug);
    };

    scrollFromHash();
    window.addEventListener("hashchange", scrollFromHash);
    return () => {
      cancelScroll();
      window.removeEventListener("hashchange", scrollFromHash);
    };
  }, [doc.id, doc.kind, editorReady]);

  const handleNavigateDocument = async (targetDocId: number) => {
    if (!(await flushPendingSaves())) return;
    await navigate({
      to: "/document/$documentId",
      params: { documentId: String(targetDocId) },
    });
  };

  const handleToggleOutdated = () => {
    updateMetadata.mutate({
      documentId: doc.id,
      isOutdated: !doc.isOutdated,
    });
  };

  const handleDelete = async () => {
    if (!(await flushPendingSaves())) return;
    const name = doc.title || "Untitled Document";
    deleteDocument.mutate(doc.id, {
      onSuccess: () => {
        toast(`Deleted "${name}"`);
        setDeleteOpen(false);
        void navigate({
          to: "/project/$projectId",
          params: { projectId: String(doc.project) },
          search: { view: "documents" },
        });
      },
    });
  };

  return (
    <>
      <div className="mx-auto flex w-full max-w-4xl flex-col gap-3">
        {saveFailed && <EditorSaveError onRetry={flushPendingSaves} />}
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0 flex-1 space-y-2.5">
            <DocumentDetailsHeader
              doc={doc}
              title={title}
              titleRef={titleRef}
              onTitleBlur={commitTitle}
              tagsBusy={updateMetadata.isPending}
              onChangeTagIds={(tagIds) =>
                updateMetadata.mutate({ documentId: doc.id, tagIds })
              }
            />
            <DocumentLinkedTasksSection
              projectId={doc.project}
              documentId={doc.id}
              linkedTasks={doc.linkedTasks}
            />
            <DocumentChainBar
              projectId={doc.project}
              documentId={doc.id}
              onBeforeNavigate={flushPendingSaves}
              onNavigateDocument={handleNavigateDocument}
            />
            <DocumentLinksSection
              projectId={doc.project}
              documentId={doc.id}
              onBeforeMutate={flushPendingSaves}
              onNavigateDocument={handleNavigateDocument}
            />
          </div>

          <div className="flex shrink-0 items-center gap-1">
            <Button
              type="button"
              variant={doc.isOutdated ? "secondary" : "outline"}
              size="sm"
              onClick={handleToggleOutdated}
              disabled={updateMetadata.isPending}
              className={doc.isOutdated ? stageBadgeClass("amber") : undefined}
            >
              {doc.isOutdated ? (
                <>
                  <CheckCircle2Icon className="size-4" />
                  Outdated
                </>
              ) : (
                <>
                  <ArchiveIcon className="size-4" />
                  Mark outdated
                </>
              )}
            </Button>

            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  type="button"
                  variant="outline"
                  size="icon-sm"
                  aria-label="Document actions"
                >
                  <EllipsisIcon className="size-4" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                {doc.kind === "markdown" && (
                  <DropdownMenuItem
                    disabled={!editorReady}
                    onSelect={() => void handleCopyAsMarkdown()}
                  >
                    <CopyIcon className="size-4" />
                    Copy as Markdown
                  </DropdownMenuItem>
                )}
                <DropdownMenuItem
                  onSelect={() => triggerDocumentDownload(doc.id)}
                >
                  <DownloadIcon className="size-4" />
                  Download {doc.kind === "pdf" ? "PDF" : ".md"}
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  variant="destructive"
                  onSelect={() => setDeleteOpen(true)}
                >
                  <Trash2Icon className="size-4" />
                  Delete document
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>

        <Separator />

        {doc.kind === "pdf" ? (
          <DocumentPdfPlaceholder
            doc={doc}
            className="rounded-lg border bg-muted/20 py-14"
          />
        ) : (
          <DocumentLinkContext.Provider value={documentLinkContextValue}>
            <RichEditor
              key={doc.id}
              onUploadImage={handleUploadImage}
              onDebounceChange={handleEditorValueChange}
              onEditorReady={handleEditorReady}
              debounceDuration={300}
              initialValue={initialBody}
              className="px-2"
            />
          </DocumentLinkContext.Provider>
        )}
      </div>

      <ConfirmDeleteDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={`Delete "${doc.title}"?`}
        description="This permanently deletes the document and any embedded images."
        busy={deleteDocument.isPending}
        onConfirm={handleDelete}
      />
    </>
  );
}
