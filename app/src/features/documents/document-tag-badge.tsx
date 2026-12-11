import { X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import type { DocumentTag } from "@/features/documents/document-types";
import {
  stageBadgeClass,
  stageSwatchClass,
} from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

export function DocumentTagBadge({
  tag,
  onRemove,
  className,
}: {
  tag: DocumentTag;
  onRemove?: () => void;
  className?: string;
}) {
  return (
    <Badge
      variant="secondary"
      className={cn(
        "gap-1.5 border border-transparent font-medium",
        stageBadgeClass(tag.color),
        onRemove && "pr-1",
        className,
      )}
    >
      <span
        className={cn("size-1.5 rounded-full shrink-0", stageSwatchClass(tag.color))}
        aria-hidden="true"
      />
      <span className="max-w-32 truncate">{tag.name}</span>
      {onRemove && (
        <button
          type="button"
          onClick={(e) => {
            e.stopPropagation();
            onRemove();
          }}
          aria-label={`Remove tag ${tag.name}`}
          className="rounded-full p-0.5 hover:bg-foreground/10 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <X className="size-3" />
        </button>
      )}
    </Badge>
  );
}
