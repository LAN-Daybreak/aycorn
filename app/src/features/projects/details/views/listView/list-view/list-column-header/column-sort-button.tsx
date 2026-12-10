import { ArrowDown, ArrowUp, ArrowUpDown } from "lucide-react";
import {
  LIST_SORT_LABELS,
  type ListSortField,
  type ListSortState,
} from "@/features/projects/details/views/listView/list-sort";
import { cn } from "@/lib/utils";

type Props = {
  field: ListSortField;
  sort: ListSortState;
  onToggle: (field: ListSortField) => void;
  className?: string;
};

export function ColumnSortButton({ field, sort, onToggle, className }: Props) {
  const isActive = sort?.field === field;
  const label = LIST_SORT_LABELS[field];
  const stateLabel = isActive
    ? sort.direction === "asc"
      ? " (ascending)"
      : " (descending)"
    : "";

  return (
    <button
      type="button"
      onClick={() => onToggle(field)}
      aria-pressed={isActive}
      aria-label={`Sort by ${label}${stateLabel}`}
      className={cn(
        "group/col inline-flex items-center gap-1 rounded px-1.5 py-1 text-xs font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring",
        isActive
          ? "text-foreground bg-accent"
          : "text-muted-foreground hover:text-foreground hover:bg-muted/60",
        className,
      )}
    >
      <span>{label}</span>
      {isActive ? (
        sort.direction === "asc" ? (
          <ArrowUp className="size-3 shrink-0" />
        ) : (
          <ArrowDown className="size-3 shrink-0" />
        )
      ) : (
        <ArrowUpDown className="size-3 shrink-0 opacity-0 transition-opacity group-hover/col:opacity-70 group-focus-visible/col:opacity-70" />
      )}
    </button>
  );
}
