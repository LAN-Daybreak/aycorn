import { ArrowLeftIcon, ArrowRightIcon } from "lucide-react";
import { TruncatedText } from "@/components/truncated-text";
import type { DocumentLinkNeighbor } from "@/features/documents/document-types";

/** Labelled row of neighbour chips; renders nothing when empty. */
export function InspectorNeighborGroup({
  label,
  items,
  arrow,
  onSelect,
}: {
  label: string;
  items: DocumentLinkNeighbor[];
  arrow?: "previous" | "next";
  onSelect: (docId: number) => void;
}) {
  if (items.length === 0) return null;
  return (
    <div className="space-y-1">
      <p className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
        {label}
      </p>
      <div className="flex flex-wrap gap-1">
        {items.map((item) => (
          <button
            key={item.linkId}
            type="button"
            onClick={() => onSelect(item.documentId)}
            className="inline-flex max-w-full items-center gap-1 rounded-md border bg-background px-1.5 py-0.5 text-xs text-foreground transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {arrow === "previous" && (
              <ArrowLeftIcon className="size-3 shrink-0 text-primary" />
            )}
            <TruncatedText
              text={item.title}
              fallback="Untitled Document"
              className="max-w-44"
            />
            {item.isOutdated && (
              <span className="text-[10px] text-muted-foreground">(old)</span>
            )}
            {arrow === "next" && (
              <ArrowRightIcon className="size-3 shrink-0 text-primary" />
            )}
          </button>
        ))}
      </div>
    </div>
  );
}
