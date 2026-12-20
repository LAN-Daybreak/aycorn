import type { Dispatch, SetStateAction } from "react";
import { PlusIcon, SearchIcon, UploadIcon, XIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type {
  DocumentFilters,
  DocumentTag,
} from "@/features/documents/document-types";
import { DocumentsFilterDrawer } from "@/features/documents/documents-filter-drawer";

export function DocumentsViewToolbar({
  filters,
  onFiltersChange,
  tags,
  importing,
  creating,
  onImport,
  onCreate,
}: {
  filters: DocumentFilters;
  onFiltersChange: Dispatch<SetStateAction<DocumentFilters>>;
  tags: DocumentTag[];
  importing: boolean;
  creating: boolean;
  onImport: () => void;
  onCreate: () => void;
}) {
  return (
    <div className="flex flex-col gap-2 sm:flex-row">
      <div className="flex flex-1 items-center gap-2">
        <div className="relative flex-1 max-w-sm">
          <SearchIcon className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            type="search"
            value={filters.search}
            onChange={(e) =>
              onFiltersChange((prev) => ({ ...prev, search: e.target.value }))
            }
            placeholder="Search documents..."
            aria-label="Search documents"
            className="pl-8 pr-8"
          />
          {filters.search !== "" && (
            <button
              type="button"
              aria-label="Clear search"
              onClick={() => onFiltersChange((prev) => ({ ...prev, search: "" }))}
              className="absolute top-1/2 right-2 -translate-y-1/2 rounded p-0.5 text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <XIcon className="size-3.5" />
            </button>
          )}
        </div>

        <DocumentsFilterDrawer
          filters={filters}
          onChange={onFiltersChange}
          tags={tags}
        />
      </div>

      <div className="flex items-center justify-between gap-2 sm:justify-end">
        <Button
          type="button"
          variant="outline"
          disabled={importing}
          onClick={onImport}
        >
          <UploadIcon className="size-4" />
          Import
        </Button>
        <Button type="button" disabled={creating} onClick={onCreate}>
          <PlusIcon className="size-4" />
          New Document
        </Button>
      </div>
    </div>
  );
}
