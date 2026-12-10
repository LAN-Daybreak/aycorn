import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  Check,
  GripVertical,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  LIST_SORT_FIELDS,
  LIST_SORT_LABELS,
  selectListSortField,
  type ListSortField,
  type ListSortState,
} from "@/features/projects/details/views/listView/list-sort";
import { cn } from "@/lib/utils";

type Props = {
  sort: ListSortState;
  onSortChange: (next: ListSortState) => void;
  showChecklist: boolean;
};

export function ListSortDropdown({
  sort,
  onSortChange,
  showChecklist,
}: Props) {
  const fields: ListSortField[] = showChecklist
    ? [...LIST_SORT_FIELDS]
    : LIST_SORT_FIELDS.filter((f) => f !== "checklist");

  const ActiveIcon =
    sort === null
      ? ArrowUpDown
      : sort.direction === "asc"
        ? ArrowUp
        : ArrowDown;

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant={sort ? "secondary" : "outline"}
          aria-label={
            sort
              ? `Sorted by ${LIST_SORT_LABELS[sort.field]} (${sort.direction === "asc" ? "ascending" : "descending"})`
              : "Sort tasks"
          }
          className="gap-1.5 shrink-0"
        >
          <ActiveIcon className="size-4" />
          <span className="hidden sm:inline">
            {sort ? LIST_SORT_LABELS[sort.field] : "Sort"}
          </span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-48">
        <DropdownMenuLabel className="text-xs font-normal text-muted-foreground">
          Sort by
        </DropdownMenuLabel>
        <DropdownMenuItem
          onClick={() => onSortChange(null)}
          className={cn(
            "flex items-center justify-between gap-2",
            sort === null && "bg-accent",
          )}
        >
          <span className="flex items-center gap-2">
            <GripVertical className="size-3.5 text-muted-foreground" />
            Manual order
          </span>
          {sort === null && <Check className="size-3.5" />}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        {fields.map((field) => {
          const isActive = sort?.field === field;
          return (
            <DropdownMenuItem
              key={field}
              onClick={() => onSortChange(selectListSortField(sort, field))}
              className={cn(
                "flex items-center justify-between gap-2",
                isActive && "bg-accent",
              )}
            >
              <span>{LIST_SORT_LABELS[field]}</span>
              {isActive &&
                (sort.direction === "asc" ? (
                  <ArrowUp className="size-3.5 text-muted-foreground" />
                ) : (
                  <ArrowDown className="size-3.5 text-muted-foreground" />
                ))}
            </DropdownMenuItem>
          );
        })}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
