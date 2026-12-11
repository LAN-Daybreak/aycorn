import { useEffect, useMemo, useRef, useState } from "react";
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
import { DocumentDetailsHeader } from "@/features/documents/document-details-header";
import { scrollToDocumentHeading } from "@/features/documents/document-headings";
import { DocumentLinkContext } from "@/features/documents/document-link-context";
import { DocumentLinkedTasksSection } from "@/features/documents/document-linked-tasks-section";
import { DocumentPdfPlaceholder } from "@/features/documents/document-pdf-placeholder";
import {
  triggerDocumentDownload,
  type DocumentDetail,
} from "@/features/documents/document-types";
import {
  resolveDocumentInitialBody,
  useDocumentEditorActions,
} from "@/features/documents/use-document-editor-actions";
import { RichEditor } from "@/features/editor/rich-editor";
import { stageBadgeClass } from "@/features/stage/stage-palette";

export function DocumentPage({ doc }: { doc: DocumentDetail }) {
  const navigate = useNavigate();
  const titleRef = useRef<HTMLHeadingElement>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);

  const {
    editorReady,
    updateMetadata,
    deleteDocument,
    handleEditorValueChange,
    handleEditorReady,
    commitTitle,
    handleCopyAsMarkdown,
    handleUploadImage,
  } = useDocumentEditorActions(doc, doc.project);

  const initialBody = useMemo(
    () => (doc.kind === "markdown" ? resolveDocumentInitialBody(doc) : []),
    [doc],
  );

  const documentLinkContextValue = useMemo(
    () => ({
      activeDocumentId: doc.id,
      activeDocumentTitle: doc.title,
    }),
    [doc.id, doc.title],
  );

  // Scroll smoothly to `#slug` and highlight it when visiting /document/$id#slug.
  useEffect(() => {
    if (!editorReady || doc.kind !== "markdown") return;

    const scrollFromHash = () => {
      const rawHash = window.location.hash.replace(/^#/, "");
      if (!rawHash) return;
      let slug = rawHash;
      try {
        slug = decodeURIComponent(rawHash);
      } catch {
        // Keep rawHash when malformed percent-encoding is present.
      }
      let attempt = 0;
      const tryScroll = () => {
        if (scrollToDocumentHeading(document, slug)) return;
        attempt += 1;
        if (attempt < 6) {
          window.setTimeout(tryScroll, 60);
        }
      };
      window.requestAnimationFrame(tryScroll);
    };

    scrollFromHash();
    window.addEventListener("hashchange", scrollFromHash);
    return () => window.removeEventListener("hashchange", scrollFromHash);
  }, [doc.id, doc.kind, editorReady]);

  const handleToggleOutdated = () => {
    updateMetadata.mutate({
      documentId: doc.id,
      isOutdated: !doc.isOutdated,
    });
  };

  const handleDelete = () => {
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
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0 flex-1 space-y-2.5">
            <DocumentDetailsHeader
              doc={doc}
              titleRef={titleRef}
              onTitleBlur={() => commitTitle(titleRef.current)}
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
