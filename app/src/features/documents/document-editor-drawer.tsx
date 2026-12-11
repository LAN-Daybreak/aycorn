import { useMemo, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import {
  ArchiveIcon,
  CopyIcon,
  DownloadIcon,
  FileIcon,
  Maximize2Icon,
  Trash2Icon,
  XIcon,
} from "lucide-react";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { EditableHeader } from "@/components/EditableHeader";
import { RelativeTimeWithTooltip } from "@/components/relative-time-with-tooltip";
import { Badge } from "@/components/ui/badge";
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
import { DocumentTagPicker } from "@/features/documents/document-tag-picker";
import {
  formatFileSize,
  triggerDocumentDownload,
} from "@/features/documents/document-types";
import { useDocumentQuery } from "@/features/documents/queries/useDocumentsQuery";
import {
  resolveDocumentInitialBody,
  useDocumentEditorActions,
} from "@/features/documents/use-document-editor-actions";
import { RichEditor } from "@/features/editor/rich-editor";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { useIsMobile } from "@/hooks/useMobile";
import { cn } from "@/lib/utils";
import { toast } from "sonner";

export function DocumentEditorDrawer({
  documentId,
  open,
  onOpenChange,
}: {
  documentId: number | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const isMobile = useIsMobile();
  const [deleteOpen, setDeleteOpen] = useState(false);
  const titleRef = useRef<HTMLHeadingElement>(null);

  const activeId = open && documentId ? documentId : 0;
  const { data: doc, isPending, isError, refetch } = useDocumentQuery(
    activeId,
    open && activeId > 0,
  );

  const {
    editorReady,
    updateMetadata,
    deleteDocument,
    handleEditorValueChange,
    handleEditorReady,
    resetEditor,
    commitPendingBody,
    handleCopyAsMarkdown,
    handleUploadImage,
  } = useDocumentEditorActions(doc);

  const commitTitleIfChanged = () => {
    if (!doc || !titleRef.current) return;
    const nextTitle = (titleRef.current.textContent ?? "").trim();
    if (nextTitle !== "" && nextTitle !== doc.title) {
      updateMetadata.mutate({ documentId: doc.id, title: nextTitle });
    } else if (nextTitle === "") {
      titleRef.current.textContent = doc.title;
    }
  };

  const handleDrawerOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) {
      commitTitleIfChanged();
      commitPendingBody();
      resetEditor();
    }
    onOpenChange(nextOpen);
  };

  const initialBody = useMemo(
    () => (doc && doc.kind === "markdown" ? resolveDocumentInitialBody(doc) : []),
    [doc],
  );

  const handleToggleOutdated = () => {
    if (!doc) return;
    updateMetadata.mutate({
      documentId: doc.id,
      isOutdated: !doc.isOutdated,
    });
  };

  const handleDelete = () => {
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
        <DrawerContent className="md:min-w-3xl p-0 overflow-x-visible box-border rounded-lg data-[vaul-drawer-direction=bottom]:h-[calc(100dvh-var(--header-height))] data-[vaul-drawer-direction=bottom]:max-h-dvh">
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

              {doc && doc.kind === "markdown" && (
                <Tooltip>
                  <TooltipTrigger asChild>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label="Open full screen"
                      asChild
                      onClick={() => {
                        commitTitleIfChanged();
                        commitPendingBody();
                      }}
                    >
                      <Link
                        to="/document/$documentId"
                        params={{ documentId: String(doc.id) }}
                      >
                        <Maximize2Icon className="size-4" />
                      </Link>
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>Open full screen</TooltipContent>
                </Tooltip>
              )}
            </div>

            {doc && (
              <div className="flex items-center gap-1">
                <Button
                  type="button"
                  variant={doc.isOutdated ? "secondary" : "ghost"}
                  size="sm"
                  onClick={handleToggleOutdated}
                  disabled={updateMetadata.isPending}
                  className={cn(
                    "h-7 gap-1.5 px-2 text-xs",
                    doc.isOutdated && stageBadgeClass("amber"),
                  )}
                >
                  <ArchiveIcon className="size-3.5" />
                  {doc.isOutdated ? "Outdated" : "Mark outdated"}
                </Button>

                {doc.kind === "markdown" && (
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        aria-label="Copy as Markdown"
                        disabled={!editorReady}
                        onClick={() => void handleCopyAsMarkdown()}
                      >
                        <CopyIcon className="size-4" />
                      </Button>
                    </TooltipTrigger>
                    <TooltipContent>Copy as Markdown</TooltipContent>
                  </Tooltip>
                )}

                <Tooltip>
                  <TooltipTrigger asChild>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label={
                        doc.kind === "pdf" ? "Download PDF" : "Download Markdown"
                      }
                      onClick={() => triggerDocumentDownload(doc.id)}
                    >
                      <DownloadIcon className="size-4" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>
                    {doc.kind === "pdf" ? "Download PDF" : "Download .md"}
                  </TooltipContent>
                </Tooltip>

                <Tooltip>
                  <TooltipTrigger asChild>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label="Delete document"
                      className="text-muted-foreground hover:text-destructive"
                      onClick={() => setDeleteOpen(true)}
                    >
                      <Trash2Icon className="size-4" />
                    </Button>
                  </TooltipTrigger>
                  <TooltipContent>Delete document</TooltipContent>
                </Tooltip>
              </div>
            )}
          </div>

          <div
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
            ) : isError || !doc ? (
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
                  <EditableHeader
                    ref={titleRef}
                    value={doc.title}
                    placeholder="Untitled Document"
                    onBlur={commitTitleIfChanged}
                  />

                  <div className="flex flex-wrap items-center gap-2">
                    {doc.isOutdated && (
                      <Badge
                        variant="secondary"
                        className={stageBadgeClass("amber")}
                      >
                        Outdated
                      </Badge>
                    )}

                    <DocumentTagPicker
                      projectId={doc.project}
                      selectedTags={doc.tags}
                      onChangeTagIds={(tagIds) =>
                        updateMetadata.mutate({
                          documentId: doc.id,
                          tagIds,
                        })
                      }
                    />
                  </div>

                  <div className="flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
                    <span>{doc.fileName || (doc.kind === "pdf" ? "document.pdf" : "document.md")}</span>
                    <span>•</span>
                    <span>{formatFileSize(doc.fileSize)}</span>
                    <span>•</span>
                    <RelativeTimeWithTooltip
                      className="text-xs"
                      date={doc.timeModified}
                      label="Updated"
                    />
                  </div>
                </div>

                <Separator />

                {doc.kind === "pdf" ? (
                  <div className="flex flex-col items-center justify-center gap-4 px-6 py-12 text-center">
                    <div className="flex size-12 items-center justify-center rounded-full border bg-muted/50 text-muted-foreground">
                      <FileIcon className="size-6" />
                    </div>
                    <div className="space-y-1">
                      <p className="font-medium text-foreground">
                        {doc.fileName || `${doc.title}.pdf`}
                      </p>
                      <p className="text-sm text-muted-foreground">
                        PDF files cannot be previewed in-app. Download the file to
                        view it locally.
                      </p>
                    </div>
                    <div className="flex flex-wrap items-center justify-center gap-2">
                      <Button
                        type="button"
                        onClick={() => triggerDocumentDownload(doc.id)}
                      >
                        <DownloadIcon className="size-4" />
                        Download PDF ({formatFileSize(doc.fileSize)})
                      </Button>
                      <Button
                        type="button"
                        variant="outline"
                        className="text-destructive hover:text-destructive"
                        onClick={() => setDeleteOpen(true)}
                      >
                        <Trash2Icon className="size-4" />
                        Delete
                      </Button>
                    </div>
                  </div>
                ) : (
                  <div data-vaul-no-drag>
                    <RichEditor
                      key={`${doc.id}-${open}`}
                      onUploadImage={handleUploadImage}
                      onDebounceChange={handleEditorValueChange}
                      onEditorReady={handleEditorReady}
                      debounceDuration={300}
                      initialValue={initialBody}
                    />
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
