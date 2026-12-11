import { FileIcon, FileTextIcon, XIcon } from "lucide-react";
import { TruncatedText } from "@/components/truncated-text";
import { Badge } from "@/components/ui/badge";
import type { DocumentLinkNeighbor } from "@/features/documents/document-types";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

/**
 * Neighbour chips that open the document; manual links get an unlink button,
 * auto-synced references are badged instead (they follow the content).
 */
export function LinkNeighborChips({
  items,
  unlinkBusy,
  onOpenDocument,
  onUnlink,
}: {
  items: DocumentLinkNeighbor[];
  unlinkBusy: boolean;
  onOpenDocument: (docId: number) => void;
  onUnlink: (item: DocumentLinkNeighbor) => void;
}) {
  return (
    <div className="flex flex-wrap gap-1.5">
      {items.map((item) => {
        const isAutoRef = item.linkType === "references";
        return (
          <div
            key={item.linkId}
            className="inline-flex max-w-full items-center gap-1 rounded-md border bg-background pl-2 pr-1 py-0.5 text-xs"
          >
            <button
              type="button"
              onClick={() => onOpenDocument(item.documentId)}
              className="inline-flex min-w-0 items-center gap-1 text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-xs"
            >
              {item.kind === "pdf" ? (
                <FileIcon className="size-3 shrink-0 text-muted-foreground" />
              ) : (
                <FileTextIcon className="size-3 shrink-0 text-muted-foreground" />
              )}
              <TruncatedText
                text={item.title}
                fallback="Untitled Document"
                className="max-w-44"
              />
            </button>

            {isAutoRef && (
              <Badge
                variant="secondary"
                className="px-1 py-0 text-[10px] font-normal text-muted-foreground"
              >
                auto
              </Badge>
            )}
            {item.isOutdated && (
              <Badge
                variant="secondary"
                className={cn(
                  "px-1 py-0 text-[10px]",
                  stageBadgeClass("amber"),
                )}
              >
                outdated
              </Badge>
            )}

            {!isAutoRef && (
              <button
                type="button"
                aria-label={`Unlink ${item.title}`}
                disabled={unlinkBusy}
                onClick={() => onUnlink(item)}
                className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <XIcon className="size-3" />
              </button>
            )}
          </div>
        );
      })}
    </div>
  );
}
