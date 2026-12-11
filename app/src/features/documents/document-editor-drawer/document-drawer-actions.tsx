import { ArchiveIcon, CopyIcon, DownloadIcon, Trash2Icon } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  triggerDocumentDownload,
  type DocumentDetail,
} from "@/features/documents/document-types";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

export function DocumentDrawerActions({
  doc,
  editorReady,
  outdatedBusy,
  onToggleOutdated,
  onCopyAsMarkdown,
  onDelete,
}: {
  doc: DocumentDetail;
  editorReady: boolean;
  outdatedBusy: boolean;
  onToggleOutdated: () => void;
  onCopyAsMarkdown: () => void;
  onDelete: () => void;
}) {
  const downloadLabel = doc.kind === "pdf" ? "Download PDF" : "Download .md";

  return (
    <div className="flex items-center gap-1">
      <Button
        type="button"
        variant={doc.isOutdated ? "secondary" : "ghost"}
        size="sm"
        onClick={onToggleOutdated}
        disabled={outdatedBusy}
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
              onClick={onCopyAsMarkdown}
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
            aria-label={downloadLabel}
            onClick={() => triggerDocumentDownload(doc.id)}
          >
            <DownloadIcon className="size-4" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>{downloadLabel}</TooltipContent>
      </Tooltip>

      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Delete document"
            className="text-muted-foreground hover:text-destructive"
            onClick={onDelete}
          >
            <Trash2Icon className="size-4" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>Delete document</TooltipContent>
      </Tooltip>
    </div>
  );
}
