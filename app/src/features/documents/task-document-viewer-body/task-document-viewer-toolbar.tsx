import {
  ChevronDownIcon,
  FileIcon,
  FileTextIcon,
  Link2Icon,
  Maximize2Icon,
  PlusIcon,
  XIcon,
} from "lucide-react";
import { TruncatedText } from "@/components/truncated-text";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import type {
  DocumentDetail,
  DocumentKind,
  DocumentSummary,
} from "@/features/documents/document-types";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

const kindIcon = (kind: DocumentKind | undefined) =>
  kind === "pdf" ? (
    <FileIcon className="size-3.5 shrink-0 text-muted-foreground" />
  ) : (
    <FileTextIcon className="size-3.5 shrink-0" />
  );

/**
 * Top bar of the linked-document viewer: a switcher between the task's linked
 * documents, plus insert-link, copy-link, full-screen and close actions.
 */
export function TaskDocumentViewerToolbar({
  doc,
  documentId,
  linkedDocuments,
  openingFullScreen,
  onSwitchDocument,
  onInsertLink,
  onCopyLink,
  onOpenFullScreen,
  onClose,
}: {
  doc: DocumentDetail | undefined;
  documentId: number;
  linkedDocuments: DocumentSummary[];
  openingFullScreen: boolean;
  onSwitchDocument: (documentId: number) => void;
  onInsertLink?: () => void;
  onCopyLink: () => void;
  onOpenFullScreen: () => void;
  onClose: () => void;
}) {
  return (
    <div className="flex shrink-0 items-center justify-between gap-2 border-b px-3 py-2 sm:px-4">
      <div className="flex min-w-0 items-center gap-1.5">
        {linkedDocuments.length > 1 ? (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                type="button"
                variant="outline"
                size="sm"
                aria-label="Switch linked document"
                className="max-w-56 gap-1.5"
              >
                {kindIcon(doc?.kind)}
                <TruncatedText text={doc?.title ?? ""} fallback="Switch document" />
                <ChevronDownIcon className="size-3.5 shrink-0 text-muted-foreground" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="start" className="w-64">
              {linkedDocuments.map((item) => (
                <DropdownMenuItem
                  key={item.id}
                  onSelect={() => onSwitchDocument(item.id)}
                  className={cn(
                    "flex items-center gap-2",
                    item.id === documentId && "bg-accent font-medium",
                  )}
                >
                  {kindIcon(item.kind)}
                  <TruncatedText
                    text={item.title}
                    fallback="Untitled Document"
                    className="flex-1"
                  />
                  {item.isOutdated && (
                    <Badge
                      variant="secondary"
                      className={cn("text-[10px]", stageBadgeClass("amber"))}
                    >
                      Outdated
                    </Badge>
                  )}
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        ) : (
          <span className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
            {kindIcon(doc?.kind)}
            Linked Document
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
                onClick={onInsertLink}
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
                onClick={onCopyLink}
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
                onClick={onOpenFullScreen}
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
              onClick={onClose}
            >
              <XIcon className="size-4" />
            </Button>
          </TooltipTrigger>
          <TooltipContent>Close</TooltipContent>
        </Tooltip>
      </div>
    </div>
  );
}
