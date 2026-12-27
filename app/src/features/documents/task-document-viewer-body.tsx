import {
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
  type Ref,
} from "react";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { DocumentDetailsHeader } from "@/features/documents/document-details-header";
import { DocumentPdfPlaceholder } from "@/features/documents/document-pdf-placeholder";
import type { DocumentSummary } from "@/features/documents/document-types";
import { useDocumentQuery } from "@/features/documents/queries/useDocumentsQuery";
import { TaskDocumentViewerToolbar } from "@/features/documents/task-document-viewer-body/task-document-viewer-toolbar";
import {
  resolveDocumentInitialBody,
  useDocumentEditorActions,
} from "@/features/documents/use-document-editor-actions";
import {
  buildDocumentLinkHref,
  buildDocumentSectionLabel,
  scrollToDocumentHeadingWhenReady,
} from "@/features/editor/document-headings";
import { EditorSaveError } from "@/features/editor/editor-save-error";
import { DocumentLinkContext } from "@/features/editor/document-link-context";
import { RichEditor } from "@/features/editor/rich-editor";
import { useStableCallback } from "@/hooks/useStableCallback";
import { copyToClipboard } from "@/utils/clipboard";

export type TaskDocumentViewerHandle = {
  flushPendingSaves: () => Promise<boolean>;
};

/**
 * Shared document viewer/editor rendered inside either the full-screen task
 * split pane or the drawer's centered modal. Hosts mount it with
 * `key={documentId}`, so switching documents unmounts this instance and its
 * editor hook flushes the outgoing document's pending body edits.
 */
export function TaskDocumentViewerBody({
  ref,
  projectId,
  documentId,
  headingSlug,
  scrollNonce,
  linkedDocuments,
  onOpenDocument,
  onInsertLink,
  onDropDocumentFiles,
  onClose,
}: {
  ref?: Ref<TaskDocumentViewerHandle>;
  projectId: number;
  documentId: number;
  headingSlug: string | null;
  scrollNonce: number;
  linkedDocuments: DocumentSummary[];
  /** Opens a document (or a section of one) in this viewer's host. */
  onOpenDocument: (documentId: number, headingSlug: string | null) => void;
  /** Inserts a link into the task description; false when nothing was inserted. */
  onInsertLink?: (url: string, label: string) => boolean;
  onDropDocumentFiles?: (files: File[]) => void;
  onClose: () => void;
}) {
  const navigate = useNavigate();
  const scrollContainerRef = useRef<HTMLDivElement>(null);
  const [openingFullScreen, setOpeningFullScreen] = useState(false);

  const {
    data: doc,
    isPending,
    refetch,
  } = useDocumentQuery(documentId, documentId > 0);

  const {
    editorReady,
    updateMetadata,
    handleEditorValueChange,
    handleEditorReady,
    titleRef,
    title,
    commitTitle,
    saveFailed,
    flushPendingSaves,
    handleUploadImage,
  } = useDocumentEditorActions(doc, doc?.project ?? projectId);

  useImperativeHandle(
    ref,
    () => ({
      flushPendingSaves,
    }),
    [flushPendingSaves],
  );

  // Scroll to target heading once the markdown editor renders its headings.
  useEffect(() => {
    if (!headingSlug || !editorReady || doc?.kind !== "markdown") return;
    const container = scrollContainerRef.current;
    if (!container) return;

    return scrollToDocumentHeadingWhenReady(container, headingSlug);
  }, [doc?.kind, editorReady, headingSlug, scrollNonce]);

  const initialBody = useMemo(
    () => (doc?.kind === "markdown" ? resolveDocumentInitialBody(doc) : []),
    [doc],
  );

  // The title only saves on blur, so flush it (and the body) before leaving.
  const openDocument = async (nextId: number, slug: string | null) => {
    if (nextId !== documentId && !(await flushPendingSaves())) return;
    onOpenDocument(nextId, slug);
  };

  const handleClose = async () => {
    if (!(await flushPendingSaves())) return;
    onClose();
  };

  const handleOpenFullScreen = async () => {
    if (!doc) return;
    setOpeningFullScreen(true);
    try {
      if (!(await flushPendingSaves())) return;
      await navigate({
        to: "/document/$documentId",
        params: { documentId: String(doc.id) },
      });
    } finally {
      setOpeningFullScreen(false);
    }
  };

  const handleCopyLink = async () => {
    if (!doc) return;
    try {
      await copyToClipboard(buildDocumentLinkHref(doc.id, headingSlug));
      toast("Document link copied");
    } catch {
      toast.error("Failed to copy link");
    }
  };

  const insertLink = (url: string, label: string, successMessage: string) => {
    if (!onInsertLink) return;
    if (onInsertLink(url, label)) {
      toast(successMessage);
    } else {
      toast.error("The task description isn't ready yet — try again in a moment.");
    }
  };

  // Headings and links read this context, so keep it stable across the
  // host's re-renders.
  const openDocumentLink = useStableCallback(
    (targetId: number, slug: string | null) => void openDocument(targetId, slug),
  );
  const insertSectionLink = useStableCallback(
    (targetId: number, docTitle: string, headingText: string, slug: string) =>
      insertLink(
        buildDocumentLinkHref(targetId, slug),
        buildDocumentSectionLabel(docTitle, headingText),
        "Inserted section link into task",
      ),
  );
  const canInsertLink = onInsertLink !== undefined;
  const viewerLinkContext = useMemo(
    () => ({
      openDocumentLink,
      activeDocumentId: doc?.id,
      activeDocumentTitle: doc?.title,
      onInsertSectionLink: canInsertLink ? insertSectionLink : undefined,
    }),
    [canInsertLink, doc?.id, doc?.title, insertSectionLink, openDocumentLink],
  );

  return (
    <div className="flex h-full min-h-0 flex-col bg-background">
      <TaskDocumentViewerToolbar
        doc={doc}
        documentId={documentId}
        linkedDocuments={linkedDocuments}
        openingFullScreen={openingFullScreen}
        onSwitchDocument={(nextId) => void openDocument(nextId, null)}
        onInsertLink={
          doc && onInsertLink
            ? () =>
                insertLink(
                  buildDocumentLinkHref(doc.id),
                  buildDocumentSectionLabel(doc.title),
                  "Inserted document link into task",
                )
            : undefined
        }
        onCopyLink={() => void handleCopyLink()}
        onOpenFullScreen={() => void handleOpenFullScreen()}
        onClose={() => void handleClose()}
      />

      {saveFailed && <EditorSaveError onRetry={flushPendingSaves} />}
      <div
        ref={scrollContainerRef}
        className="flex-1 min-h-0 overflow-y-auto"
        onWheel={(e) => e.stopPropagation()}
      >
        {isPending ? (
          <div className="flex flex-col gap-3 p-6">
            <Skeleton className="h-8 w-2/3" />
            <Skeleton className="h-5 w-44" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-3/4" />
          </div>
        ) : !doc ? (
          <div className="flex flex-col items-center justify-center gap-3 p-8 text-center">
            <p className="text-sm text-muted-foreground">
              Failed to load document.
            </p>
            <Button variant="outline" size="sm" onClick={() => void refetch()}>
              Retry
            </Button>
          </div>
        ) : (
          <div className="flex flex-col">
            <div className="space-y-2.5 px-4 pt-4 pb-3 sm:px-6">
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
            </div>

            <Separator />

            {doc.kind === "pdf" ? (
              <DocumentPdfPlaceholder doc={doc} className="py-12" />
            ) : (
              <DocumentLinkContext.Provider value={viewerLinkContext}>
                <RichEditor
                  onUploadImage={handleUploadImage}
                  onDropDocumentFiles={onDropDocumentFiles}
                  onDebounceChange={handleEditorValueChange}
                  onEditorReady={handleEditorReady}
                  debounceDuration={300}
                  initialValue={initialBody}
                  className="px-4 sm:px-6"
                />
              </DocumentLinkContext.Provider>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
