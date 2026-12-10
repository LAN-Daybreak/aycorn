import { RotateCcw } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  cycleListSort,
  LIST_SORT_LABELS,
  type ListSortField,
  type ListSortState,
} from "@/features/projects/details/views/listView/list-sort";
import { ColumnSortButton } from "@/features/projects/details/views/listView/list-view/list-column-header/column-sort-button";

type Props = {
  sort: ListSortState;
  onSortChange: (next: ListSortState) => void;
  showChecklist: boolean;
};

export function ListColumnHeader({
  sort,
  onSortChange,
  showChecklist,
}: Props) {
  const handleToggle = (field: ListSortField) => {
    onSortChange(cycleListSort(sort, field));
  };

  return (
    <div className="flex flex-col gap-1">
      <div className="hidden sm:flex items-center gap-2 border-b border-border px-2 py-1.5 text-xs select-none">
        {sort === null && <div className="w-5 shrink-0" aria-hidden="true" />}
        <div className="flex items-center gap-1 shrink-0">
          <ColumnSortButton
            field="status"
            sort={sort}
            onToggle={handleToggle}
          />
          <ColumnSortButton
            field="priority"
            sort={sort}
            onToggle={handleToggle}
          />
        </div>
        <div className="flex-1 min-w-0 flex items-center gap-2">
          <ColumnSortButton field="name" sort={sort} onToggle={handleToggle} />
          <ColumnSortButton
            field="assignee"
            sort={sort}
            onToggle={handleToggle}
            className="hidden md:inline-flex"
          />
          <ColumnSortButton
            field="planned"
            sort={sort}
            onToggle={handleToggle}
            className="hidden lg:inline-flex"
          />
        </div>
        <div className="flex items-center justify-end gap-1 shrink-0 pr-5">
          <ColumnSortButton field="type" sort={sort} onToggle={handleToggle} />
          {showChecklist && (
            <ColumnSortButton
              field="checklist"
              sort={sort}
              onToggle={handleToggle}
            />
          )}
        </div>
      </div>

      {sort !== null && (
        <div className="flex items-center justify-between gap-2 rounded-md bg-muted/50 px-3 py-1.5 text-xs text-muted-foreground">
          <span>
            Sorted by{" "}
            <strong className="font-medium text-foreground">
              {LIST_SORT_LABELS[sort.field]}
            </strong>{" "}
            ({sort.direction === "asc" ? "ascending" : "descending"}). Manual
            reordering is disabled while sorted.
          </span>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-6 px-2 text-xs gap-1 shrink-0"
            onClick={() => onSortChange(null)}
          >
            <RotateCcw className="size-3" />
            Manual order
          </Button>
        </div>
      )}
    </div>
  );
}
