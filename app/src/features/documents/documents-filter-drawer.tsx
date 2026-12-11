import { SlidersHorizontal } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { MultiSelectCombobox } from "@/components/ui/multi-select-combobox";
import { Switch } from "@/components/ui/switch";
import {
  countActiveDocumentFilters,
  EMPTY_DOCUMENT_FILTERS,
  type DocumentFilters,
  type DocumentKind,
  type DocumentLinkedFilter,
  type DocumentTag,
} from "@/features/documents/document-types";
import { stageSwatchClass } from "@/features/stage/stage-palette";
import { FilterDrawerFrame } from "@/features/task-filters/filter-drawer-frame";
import { cn } from "@/lib/utils";

const KIND_OPTIONS: { value: "" | DocumentKind; label: string }[] = [
  { value: "", label: "All" },
  { value: "markdown", label: "Markdown (.md)" },
  { value: "pdf", label: "PDF (.pdf)" },
];

const LINKED_OPTIONS: { value: DocumentLinkedFilter; label: string }[] = [
  { value: "all", label: "All" },
  { value: "linked", label: "Linked to tasks" },
  { value: "unlinked", label: "Unlinked" },
];

export function DocumentsFilterDrawer({
  filters,
  onChange,
  tags,
}: {
  filters: DocumentFilters;
  onChange: (next: DocumentFilters) => void;
  tags: DocumentTag[];
}) {
  const activeCount = countActiveDocumentFilters(filters);

  const toggleTagId = (key: string | number) => {
    const id = Number(key);
    const exists = filters.tagIds.includes(id);
    onChange({
      ...filters,
      tagIds: exists
        ? filters.tagIds.filter((t) => t !== id)
        : [...filters.tagIds, id],
    });
  };

  return (
    <FilterDrawerFrame
      activeCount={activeCount}
      onReset={() =>
        onChange({
          ...EMPTY_DOCUMENT_FILTERS,
          search: filters.search,
        })
      }
      trigger={
        <Button type="button" variant="outline" className="gap-1.5">
          <SlidersHorizontal className="size-4" />
          Filters
          {activeCount > 0 && (
            <Badge variant="secondary" className="ml-0.5 px-1.5 text-xs">
              {activeCount}
            </Badge>
          )}
        </Button>
      }
    >
      <div className="flex flex-col gap-5 pb-4">
        <div className="space-y-2">
          <Label className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
            Tags
          </Label>
          <MultiSelectCombobox
            label="Tags"
            icon="tag"
            options={tags.map((tag) => ({
              key: tag.id,
              label: tag.name,
              lead: (
                <span
                  className={cn(
                    "size-2.5 rounded-full shrink-0",
                    stageSwatchClass(tag.color),
                  )}
                />
              ),
            }))}
            selected={filters.tagIds}
            onToggle={toggleTagId}
            onClear={() => onChange({ ...filters, tagIds: [] })}
          />
        </div>

        <div className="space-y-2">
          <Label className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
            Document type
          </Label>
          <div className="flex flex-wrap gap-1.5">
            {KIND_OPTIONS.map((option) => {
              const active = filters.kind === option.value;
              return (
                <Button
                  key={option.label}
                  type="button"
                  size="sm"
                  variant={active ? "default" : "outline"}
                  aria-pressed={active}
                  onClick={() => onChange({ ...filters, kind: option.value })}
                >
                  {option.label}
                </Button>
              );
            })}
          </div>
        </div>

        <div className="space-y-2">
          <Label className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
            Task links
          </Label>
          <div className="flex flex-wrap gap-1.5">
            {LINKED_OPTIONS.map((option) => {
              const active = filters.linked === option.value;
              return (
                <Button
                  key={option.value}
                  type="button"
                  size="sm"
                  variant={active ? "default" : "outline"}
                  aria-pressed={active}
                  onClick={() => onChange({ ...filters, linked: option.value })}
                >
                  {option.label}
                </Button>
              );
            })}
          </div>
        </div>

        <div className="flex items-center justify-between gap-3 rounded-md border p-3">
          <div className="space-y-0.5">
            <Label htmlFor="docs-show-outdated" className="text-sm font-medium">
              Show outdated
            </Label>
            <p className="text-xs text-muted-foreground">
              Outdated documents are hidden by default.
            </p>
          </div>
          <Switch
            id="docs-show-outdated"
            checked={filters.includeOutdated}
            onCheckedChange={(checked) =>
              onChange({ ...filters, includeOutdated: checked })
            }
          />
        </div>
      </div>
    </FilterDrawerFrame>
  );
}
