import { useState } from "react";
import { Link } from "@tanstack/react-router";
import {
  ArchiveIcon,
  CheckCircle2Icon,
  DownloadIcon,
  EllipsisIcon,
  FileIcon,
  FileTextIcon,
  Maximize2Icon,
  Trash2Icon,
} from "lucide-react";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { RelativeTimeWithTooltip } from "@/components/relative-time-with-tooltip";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemMedia,
} from "@/components/ui/item";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { DocumentLinkedTasksBadges } from "@/features/documents/document-linked-tasks-badges";
import { DocumentTagBadge } from "@/features/documents/document-tag-badge";
import {
  formatFileSize,
  triggerDocumentDownload,
  type DocumentSummary,
} from "@/features/documents/document-types";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { selectedItemClasses, useSharedSelection } from "@/hooks/useSelection";
import { cn } from "@/lib/utils";

export function DocumentsListRow({
  doc,
  onOpen,
  onToggleOutdated,
  onDelete,
  deleting = false,
}: {
  doc: DocumentSummary;
  onOpen: (doc: DocumentSummary) => void;
  onToggleOutdated: (doc: DocumentSummary) => void;
  onDelete: (doc: DocumentSummary) => void;
  deleting?: boolean;
}) {
  const [deleteOpen, setDeleteOpen] = useState(false);
  const selection = useSharedSelection();
  const idStr = String(doc.id);
  const isSelected = selection.selectedIds.has(idStr);
  const { className: itemClassName, ...itemProps } =
    selection.getItemProps(idStr);

  const toggleCheckbox = () => {
    selection.setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(idStr)) next.delete(idStr);
      else next.add(idStr);
      return next;
    });
  };

  return (
    <>
      <Item
        {...itemProps}
        className={cn(
          "px-2 py-2.5 gap-3 transition-colors hover:bg-accent/40",
          doc.isOutdated && "opacity-80",
          itemClassName,
          selectedItemClasses({ ring: false }),
        )}
      >
        <div
          className="flex shrink-0 items-center"
          onClick={(e) => e.stopPropagation()}
        >
          <Checkbox
            checked={isSelected}
            onCheckedChange={toggleCheckbox}
            aria-label={`Select ${doc.title}`}
          />
        </div>

        <div className="flex min-w-0 flex-1 items-center gap-3">
          <button
            type="button"
            onClick={() => onOpen(doc)}
            aria-label={`Open ${doc.title || "Untitled Document"}`}
            className="shrink-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-md"
          >
            <ItemMedia className="shrink-0">
              {doc.kind === "pdf" ? (
                <div className="flex size-8 items-center justify-center rounded-md border bg-muted/60 text-muted-foreground">
                  <FileIcon className="size-4" />
                </div>
              ) : (
                <div className="flex size-8 items-center justify-center rounded-md border bg-muted/60 text-foreground">
                  <FileTextIcon className="size-4" />
                </div>
              )}
            </ItemMedia>
          </button>

          <ItemContent className="min-w-0 flex-1 gap-1">
            <button
              type="button"
              onClick={() => onOpen(doc)}
              className="flex items-center gap-2 min-w-0 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-sm"
            >
              <Tooltip>
                <TooltipTrigger asChild>
                  <span className="truncate font-medium text-sm text-foreground">
                    {doc.title || "Untitled Document"}
                  </span>
                </TooltipTrigger>
                {doc.title && <TooltipContent>{doc.title}</TooltipContent>}
              </Tooltip>

              <Badge
                variant="outline"
                className="shrink-0 px-1.5 py-0 text-[10px] uppercase tracking-wider text-muted-foreground"
              >
                {doc.kind === "pdf" ? "PDF" : "MD"}
              </Badge>

              {doc.isOutdated && (
                <Badge
                  variant="secondary"
                  className={cn("shrink-0 text-xs", stageBadgeClass("amber"))}
                >
                  Outdated
                </Badge>
              )}
            </button>

            <ItemDescription className="line-clamp-none flex flex-wrap items-center gap-1.5">
              {doc.tags.map((tag) => (
                <DocumentTagBadge key={tag.id} tag={tag} />
              ))}
              <DocumentLinkedTasksBadges linkedTasks={doc.linkedTasks ?? []} />
              {doc.fileName && (
                <span className="truncate text-xs text-muted-foreground">
                  {doc.fileName} · {formatFileSize(doc.fileSize)}
                </span>
              )}
            </ItemDescription>
          </ItemContent>
        </div>

        <ItemActions className="shrink-0 items-center gap-2">
          <RelativeTimeWithTooltip
            className="hidden sm:inline-flex text-xs whitespace-nowrap"
            date={doc.timeModified}
          />

          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={`Actions for ${doc.title}`}
                onClick={(e) => e.stopPropagation()}
              >
                <EllipsisIcon className="size-4" />
              </Button>
            </DropdownMenuTrigger>
            {/* Portalled, but React still bubbles its clicks to the row's
                selection handler, which would clear a multi-selection. */}
            <DropdownMenuContent
              align="end"
              onClick={(e) => e.stopPropagation()}
            >
              {doc.kind === "markdown" && (
                <DropdownMenuItem asChild>
                  <Link
                    to="/document/$documentId"
                    params={{ documentId: String(doc.id) }}
                  >
                    <Maximize2Icon className="size-4" />
                    Open full screen
                  </Link>
                </DropdownMenuItem>
              )}
              <DropdownMenuItem onSelect={() => onToggleOutdated(doc)}>
                {doc.isOutdated ? (
                  <>
                    <CheckCircle2Icon className="size-4" />
                    Mark current
                  </>
                ) : (
                  <>
                    <ArchiveIcon className="size-4" />
                    Mark outdated
                  </>
                )}
              </DropdownMenuItem>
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
                Delete
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </ItemActions>
      </Item>

      <ConfirmDeleteDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={`Delete "${doc.title}"?`}
        description="This permanently deletes the document and any embedded images."
        busy={deleting}
        onConfirm={() => {
          onDelete(doc);
          setDeleteOpen(false);
        }}
      />
    </>
  );
}
