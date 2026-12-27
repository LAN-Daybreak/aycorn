import { useMemo, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Maximize2Icon, XIcon } from "lucide-react";
import { toast } from "sonner";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { Button } from "@/components/ui/button";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerTitle,
} from "@/components/ui/drawer";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { DocumentChainBar } from "@/features/documents/document-chain-bar";
import { DocumentDetailsHeader } from "@/features/documents/document-details-header";
import { DocumentDrawerActions } from "@/features/documents/document-editor-drawer/document-drawer-actions";
import { DocumentLinkedTasksSection } from "@/features/documents/document-linked-tasks-section";
import { DocumentLinksSection } from "@/features/documents/document-links-section";
import { DocumentPdfPlaceholder } from "@/features/documents/document-pdf-placeholder";
import { useDocumentQuery } from "@/features/documents/queries/useDocumentsQuery";
import {
  resolveDocumentInitialBody,
  useDocumentEditorActions,
} from "@/features/documents/use-document-editor-actions";
import { useOwnDocumentLinkContext } from "@/features/documents/use-own-document-link-context";
import { EditorSaveError } from "@/features/editor/editor-save-error";
import { DocumentLinkContext } from "@/features/editor/document-link-context";
import { RichEditor } from "@/features/editor/rich-editor";
import { useFocusAndSelect } from "@/hooks/useFocusAndSelect";
import { useIsMobile } from "@/hooks/useMobile";

export function DocumentEditorDrawer({
  projectId,
  documentId,
  focusTitleOnOpen,
  open,
  onSelectDocument,
  onOpenChange,
}: {
  projectId: number;
  documentId: number | null;
  /** Focus and select the title on open, e.g. for a just-created document. */
  focusTitleOnOpen: boolean;
  open: boolean;
  onSelectDocument?: (documentId: number, isNew?: boolean) => void;
  onOpenChange: (open: boolean) => void;
}) {
  const isMobile = useIsMobile();
  const navigate = useNavigate();
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [openingFullScreen, setOpeningFullScreen] = useState(false);
  const scrollContainerRef = useRef<HTMLDivElement>(null);

  const activeId = open && documentId ? documentId : 0;
  const { data: doc, isPending, refetch } = useDocumentQuery(
    activeId,
    activeId > 0,
  );

  const {
    editorReady,
    updateMetadata,
    deleteDocument,
    handleEditorValueChange,
    handleEditorReady,
    resetEditor,
    titleRef,
    title,
    commitTitle,
    saveFailed,
    flushPendingSaves,
    handleCopyAsMarkdown,
    handleUploadImage,
  } = useDocumentEditorActions(doc, projectId);

  const focusAndSelectTitle = useFocusAndSelect(titleRef);

  const handleDrawerOpenChange = async (nextOpen: boolean) => {
    if (!nextOpen) {
      if (!(await flushPendingSaves())) return;
      resetEditor();
    }
    onOpenChange(nextOpen);
  };

  // The full-screen page mounts its editor from the cached document, so every
  // pending save must land in the cache before navigating.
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

  const initialBody = useMemo(
    () => (doc?.kind === "markdown" ? resolveDocumentInitialBody(doc) : []),
    [doc],
  );

  const documentLinkContextValue = useOwnDocumentLinkContext({
    doc,
    scrollContainerRef,
    flushPendingSaves,
  });

  const handleNavigateDocument = async (
    targetDocId: number,
    isNew = false,
  ) => {
    if (!(await flushPendingSaves())) return;
    resetEditor();
    if (onSelectDocument) {
      onSelectDocument(targetDocId, isNew);
      return;
    }
    await navigate({
      to: "/document/$documentId",
      params: { documentId: String(targetDocId) },
    });
  };

  const handleToggleOutdated = () => {
    if (!doc) return;
    updateMetadata.mutate({
      documentId: doc.id,
      isOutdated: !doc.isOutdated,
    });
  };

  const handleDelete = async () => {
    if (!(await flushPendingSaves())) return;
    if (!doc) return;
    const name = doc.title || "Untitled Document";
    deleteDocument.mutate(doc.id, {
      onSuccess: () => {
        toast(`Deleted "${name}"`);
        setDeleteOpen(false);
        resetEditor();
        onOpenChange(false);
      },
    });
  };

  return (
    <>
      <Drawer
        handleOnly={!isMobile}
        repositionInputs={!isMobile}
        direction={isMobile ? "bottom" : "right"}
        open={open}
        onOpenChange={handleDrawerOpenChange}
      >
        <DrawerContent
          className="md:min-w-3xl p-0 overflow-x-visible box-border rounded-lg data-[vaul-drawer-direction=bottom]:h-[calc(100dvh-var(--header-height))] data-[vaul-drawer-direction=bottom]:max-h-dvh"
          onOpenAutoFocus={(e) => {
            if (!focusTitleOnOpen || !titleRef.current) return;
            e.preventDefault();
            focusAndSelectTitle();
          }}
        >
          <DrawerTitle className="sr-only">
            {doc?.title ?? "Document"}
          </DrawerTitle>
          <DrawerDescription className="sr-only">
            View and edit document details
          </DrawerDescription>

          <div className="flex items-center justify-between gap-2 border-b px-3 py-2 sm:px-4">
            <div className="flex items-center gap-1">
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Close drawer"
                    onClick={() => handleDrawerOpenChange(false)}
                  >
                    <XIcon className="size-4" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>Close</TooltipContent>
              </Tooltip>

              {doc?.kind === "markdown" && (
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label="Open full screen"
                      disabled={openingFullScreen}
                      onClick={() => void handleOpenFullScreen()}
                    >
                      <Maximize2Icon className="size-4" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>Open full screen</TooltipContent>
                </Tooltip>
              )}
            </div>

            {doc && (
              <DocumentDrawerActions
                doc={doc}
                editorReady={editorReady}
                outdatedBusy={updateMetadata.isPending}
                onToggleOutdated={handleToggleOutdated}
                onCopyAsMarkdown={() => void handleCopyAsMarkdown()}
                onDelete={() => setDeleteOpen(true)}
              />
            )}
          </div>

          {saveFailed && <EditorSaveError onRetry={flushPendingSaves} />}
          <div
            ref={scrollContainerRef}
            className="flex-1 min-h-0 overflow-y-auto"
            data-vaul-no-drag
            onWheel={(e) => e.stopPropagation()}
          >
            {isPending ? (
              <div className="flex flex-col gap-3 p-6">
                <Skeleton className="h-8 w-2/3" />
                <Skeleton className="h-5 w-48" />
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
                <div className="space-y-3 px-4 pt-5 pb-3 sm:px-6">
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

                <Separator />

                {doc.kind === "pdf" ? (
                  <DocumentPdfPlaceholder
                    doc={doc}
                    className="py-12"
                    onDelete={() => setDeleteOpen(true)}
                  />
                ) : (
                  <div data-vaul-no-drag>
                    <DocumentLinkContext.Provider
                      value={documentLinkContextValue}
                    >
                      <RichEditor
                        key={`${doc.id}-${open}`}
                        onUploadImage={handleUploadImage}
                        onDebounceChange={handleEditorValueChange}
                        onEditorReady={handleEditorReady}
                        debounceDuration={300}
                        initialValue={initialBody}
                      />
                    </DocumentLinkContext.Provider>
                  </div>
                )}
              </div>
            )}
          </div>
        </DrawerContent>
      </Drawer>

      <ConfirmDeleteDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={doc ? `Delete "${doc.title}"?` : "Delete document?"}
        description="This permanently deletes the document and any embedded images."
        busy={deleteDocument.isPending}
        onConfirm={handleDelete}
      />
    </>
  );
}
