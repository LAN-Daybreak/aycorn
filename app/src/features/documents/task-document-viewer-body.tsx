import {
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
  type Ref,
} from "react";
import { useNavigate } from "@tanstack/react-router";
import {
  ChevronDownIcon,
  FileIcon,
  FileTextIcon,
  Link2Icon,
  Maximize2Icon,
  PlusIcon,
  XIcon,
} from "lucide-react";
import { toast } from "sonner";
import { EditableHeader } from "@/components/EditableHeader";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  buildDocumentLinkHref,
  buildDocumentSectionLabel,
  scrollToDocumentHeading,
} from "@/features/documents/document-headings";
import { DocumentLinkContext } from "@/features/documents/document-link-context";
import { DocumentPdfPlaceholder } from "@/features/documents/document-pdf-placeholder";
import { DocumentTagPicker } from "@/features/documents/document-tag-picker";
import type { DocumentSummary } from "@/features/documents/document-types";
import { useDocumentQuery } from "@/features/documents/queries/useDocumentsQuery";
import {
  resolveDocumentInitialBody,
  useDocumentEditorActions,
} from "@/features/documents/use-document-editor-actions";
import { RichEditor } from "@/features/editor/rich-editor";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";
import { copyToClipboard } from "@/utils/clipboard";

export type TaskDocumentViewerHandle = {
  flushPendingSaves: () => Promise<void>;
};

/**
 * Shared document viewer/editor rendered inside either the full-screen task
 * split pane or the drawer's centered modal.
 */
export function TaskDocumentViewerBody({
  ref,
  projectId,
  documentId,
  headingSlug,
  scrollNonce = 0,
  linkedDocuments,
  onSelectDocument,
  onInsertLink,
  onClose,
}: {
  ref?: Ref<TaskDocumentViewerHandle>;
  projectId: number;
  documentId: number;
  headingSlug: string | null;
  scrollNonce?: number;
  linkedDocuments: DocumentSummary[];
  onSelectDocument: (documentId: number) => void;
  onInsertLink?: (url: string, label: string) => void;
  onClose: () => void;
}) {
  const navigate = useNavigate();
  const titleRef = useRef<HTMLHeadingElement>(null);
  const scrollContainerRef = useRef<HTMLDivElement>(null);
  const [openingFullScreen, setOpeningFullScreen] = useState(false);

  const {
    data: doc,
    isPending,
    isError,
    refetch,
  } = useDocumentQuery(documentId, documentId > 0);

  const {
    editorReady,
    updateMetadata,
    handleEditorValueChange,
    handleEditorReady,
    resetEditor,
    commitTitle,
    flushPendingSaves,
    handleUploadImage,
  } = useDocumentEditorActions(doc, doc?.project ?? projectId);

  useImperativeHandle(
    ref,
    () => ({
      flushPendingSaves: async () => {
        await flushPendingSaves(titleRef.current);
      },
    }),
    [flushPendingSaves],
  );

  // Scroll to target heading once the markdown editor renders its headings.
  useEffect(() => {
    if (!headingSlug || !editorReady || doc?.kind !== "markdown") return;
    const container = scrollContainerRef.current;
    if (!container) return;

    let cancelled = false;
    const tryScroll = (attempt: number) => {
      if (cancelled) return;
      if (scrollToDocumentHeading(container, headingSlug)) return;
      if (attempt < 6) {
        window.setTimeout(() => tryScroll(attempt + 1), 60);
      }
    };
    const raf = window.requestAnimationFrame(() => tryScroll(0));
    return () => {
      cancelled = true;
      window.cancelAnimationFrame(raf);
    };
  }, [doc?.id, doc?.kind, editorReady, headingSlug, scrollNonce]);

  const initialBody = useMemo(
    () => (doc?.kind === "markdown" ? resolveDocumentInitialBody(doc) : []),
    [doc],
  );

  const handleSwitchDocument = async (nextId: number) => {
    if (nextId === documentId) return;
    await flushPendingSaves(titleRef.current);
    resetEditor();
    onSelectDocument(nextId);
  };

  const handleCloseClick = async () => {
    await flushPendingSaves(titleRef.current);
    resetEditor();
    onClose();
  };

  const handleOpenFullScreen = async () => {
    if (!doc) return;
    setOpeningFullScreen(true);
    try {
      await flushPendingSaves(titleRef.current);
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

  const handleInsertDocLink = () => {
    if (!doc || !onInsertLink) return;
    onInsertLink(
      buildDocumentLinkHref(doc.id),
      buildDocumentSectionLabel(doc.title),
    );
    toast("Inserted document link into task");
  };

  const viewerLinkContext = useMemo(
    () => ({
      activeDocumentId: doc?.id,
      activeDocumentTitle: doc?.title,
      onInsertSectionLink: onInsertLink
        ? (
            targetDocId: number,
            docTitle: string,
            headingText: string,
            slug: string,
          ) => {
            onInsertLink(
              buildDocumentLinkHref(targetDocId, slug),
              buildDocumentSectionLabel(docTitle, headingText),
            );
            toast("Inserted section link into task");
          }
        : undefined,
    }),
    [doc?.id, doc?.title, onInsertLink],
  );

  return (
    <div className="flex h-full min-h-0 flex-col bg-background">
      {/* Top action bar */}
      <div className="flex shrink-0 items-center justify-between gap-2 border-b px-3 py-2 sm:px-4">
        <div className="flex min-w-0 items-center gap-1.5">
          {linkedDocuments.length > 1 ? (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  className="max-w-56 gap-1.5"
                >
                  {doc?.kind === "pdf" ? (
                    <FileIcon className="size-3.5 shrink-0 text-muted-foreground" />
                  ) : (
                    <FileTextIcon className="size-3.5 shrink-0" />
                  )}
                  <span className="truncate">
                    {doc?.title || "Switch document"}
                  </span>
                  <ChevronDownIcon className="size-3.5 shrink-0 text-muted-foreground" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start" className="w-64">
                {linkedDocuments.map((item) => (
                  <DropdownMenuItem
                    key={item.id}
                    onSelect={() => void handleSwitchDocument(item.id)}
                    className={cn(
                      "flex items-center gap-2",
                      item.id === documentId && "bg-accent font-medium",
                    )}
                  >
                    {item.kind === "pdf" ? (
                      <FileIcon className="size-3.5 shrink-0 text-muted-foreground" />
                    ) : (
                      <FileTextIcon className="size-3.5 shrink-0" />
                    )}
                    <span className="truncate flex-1">
                      {item.title || "Untitled Document"}
                    </span>
                    {item.isOutdated && (
                      <Badge
                        variant="secondary"
                        className={cn(
                          "text-[10px]",
                          stageBadgeClass("amber"),
                        )}
                      >
                        Outdated
                      </Badge>
                    )}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuContent>
            </DropdownMenu>
          ) : (
            <span className="inline-flex min-w-0 items-center gap-1.5 text-xs font-medium text-muted-foreground">
              {doc?.kind === "pdf" ? (
                <FileIcon className="size-3.5 shrink-0" />
              ) : (
                <FileTextIcon className="size-3.5 shrink-0" />
              )}
              <span className="truncate">Linked Document</span>
            </span>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-1">
          {doc && onInsertLink && (
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="h-7 px-2 text-xs"
                  onClick={handleInsertDocLink}
                >
                  <PlusIcon className="size-3.5" />
                  Insert link
                </Button>
              </TooltipTrigger>
              <TooltipContent>
                Insert link to this document into the task description
              </TooltipContent>
            </Tooltip>
          )}

          {doc && (
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Copy document link"
                  onClick={() => void handleCopyLink()}
                >
                  <Link2Icon className="size-4" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>Copy link</TooltipContent>
            </Tooltip>
          )}

          {doc && (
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

          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="Close document"
                onClick={() => void handleCloseClick()}
              >
                <XIcon className="size-4" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Close</TooltipContent>
          </Tooltip>
        </div>
      </div>

      {/* Scrollable body */}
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
            <div className="space-y-2.5 px-4 pt-4 pb-3 sm:px-6">
              <EditableHeader
                ref={titleRef}
                value={doc.title}
                placeholder="Untitled Document"
                onBlur={() => commitTitle(titleRef.current)}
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
                  busy={updateMetadata.isPending}
                  onChangeTagIds={(tagIds) =>
                    updateMetadata.mutate({ documentId: doc.id, tagIds })
                  }
                />
              </div>
            </div>

            <Separator />

            {doc.kind === "pdf" ? (
              <DocumentPdfPlaceholder doc={doc} className="py-12" />
            ) : (
              <DocumentLinkContext.Provider value={viewerLinkContext}>
                <RichEditor
                  key={doc.id}
                  onUploadImage={handleUploadImage}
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
