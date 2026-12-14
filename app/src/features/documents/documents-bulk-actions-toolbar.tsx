import { useState } from "react";
import { ArchiveIcon, CheckCircle2Icon, TagIcon } from "lucide-react";
import { BulkActionsToolbarBase } from "@/components/bulk-actions-toolbar-base";
import { Button } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import type {
  DocumentSummary,
  DocumentTag,
} from "@/features/documents/document-types";
import { useDocumentMutations } from "@/features/documents/queries/useDocumentMutations";
import { stageSwatchClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

export function DocumentsBulkActionsToolbar({
  projectId,
  selectedDocuments,
  tags,
  onClear,
}: {
  projectId: number;
  selectedDocuments: DocumentSummary[];
  tags: DocumentTag[];
  onClear: () => void;
}) {
  const [tagPopoverOpen, setTagPopoverOpen] = useState(false);
  const { bulkDelete, bulkSetOutdated, bulkUpdateTags } =
    useDocumentMutations(projectId);

  const ids = selectedDocuments.map((d) => d.id);
  const allOutdated =
    selectedDocuments.length > 0 && selectedDocuments.every((d) => d.isOutdated);

  const busy =
    bulkDelete.isPending ||
    bulkSetOutdated.isPending ||
    bulkUpdateTags.isPending;

  return (
    <BulkActionsToolbarBase
      count={selectedDocuments.length}
      onClear={onClear}
      delete={{
        title: `Delete ${selectedDocuments.length} document${selectedDocuments.length === 1 ? "" : "s"}?`,
        description:
          "Selected documents and their embedded images will be permanently deleted.",
        busy: bulkDelete.isPending,
        onConfirm: () => {
          bulkDelete.mutate(ids, { onSuccess: onClear });
        },
      }}
    >
      <Button
        type="button"
        variant="ghost"
        size="sm"
        disabled={busy}
        onClick={() =>
          bulkSetOutdated.mutate(
            { ids, isOutdated: !allOutdated },
            { onSuccess: onClear },
          )
        }
      >
        {allOutdated ? (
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
      </Button>

      <Popover open={tagPopoverOpen} onOpenChange={setTagPopoverOpen}>
        <PopoverTrigger asChild>
          <Button type="button" variant="ghost" size="sm" disabled={busy}>
            <TagIcon className="size-4" />
            Tags
          </Button>
        </PopoverTrigger>
        <PopoverContent className="w-64 p-2" align="center">
          {tags.length === 0 ? (
            <p className="px-2 py-3 text-center text-xs text-muted-foreground">
              No project tags yet. Create a tag from any document.
            </p>
          ) : (
            <div className="flex max-h-60 flex-col gap-1 overflow-y-auto">
              {tags.map((tag) => {
                const countWithTag = selectedDocuments.filter((d) =>
                  d.tags.some((t) => t.id === tag.id),
                ).length;
                const allHave = countWithTag === selectedDocuments.length;
                return (
                  <div
                    key={tag.id}
                    className="flex items-center justify-between gap-2 rounded-md px-2 py-1 text-sm hover:bg-accent"
                  >
                    <span className="flex min-w-0 items-center gap-2">
                      <span
                        className={cn(
                          "size-2.5 shrink-0 rounded-full",
                          stageSwatchClass(tag.color),
                        )}
                      />
                      <span className="truncate">{tag.name}</span>
                    </span>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      className="h-6 px-2 text-xs"
                      disabled={bulkUpdateTags.isPending}
                      onClick={() =>
                        bulkUpdateTags.mutate(
                          allHave
                            ? { ids, removeTagIds: [tag.id] }
                            : { ids, addTagIds: [tag.id] },
                          {
                            onSuccess: () => setTagPopoverOpen(false),
                          },
                        )
                      }
                    >
                      {allHave ? "Remove" : "Add"}
                    </Button>
                  </div>
                );
              })}
            </div>
          )}
        </PopoverContent>
      </Popover>
    </BulkActionsToolbarBase>
  );
}
