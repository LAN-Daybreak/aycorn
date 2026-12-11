import { useState } from "react";
import { Check, Plus, TagIcon, Trash2 } from "lucide-react";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { DocumentTagBadge } from "@/features/documents/document-tag-badge";
import type { DocumentTag } from "@/features/documents/document-types";
import { useDocumentTagMutations } from "@/features/documents/queries/useDocumentMutations";
import { useProjectDocumentTagsQuery } from "@/features/documents/queries/useDocumentsQuery";
import {
  STAGE_COLORS,
  stageSwatchClass,
  type StageColor,
} from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

export function DocumentTagPicker({
  projectId,
  selectedTags,
  busy,
  onChangeTagIds,
}: {
  projectId: number;
  selectedTags: DocumentTag[];
  /** A tag change is saving; toggles wait so they build on the saved tags. */
  busy: boolean;
  onChangeTagIds: (tagIds: number[]) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [newColor, setNewColor] = useState<StageColor>("blue");
  const [deletingTag, setDeletingTag] = useState<DocumentTag | null>(null);

  const { data: projectTags = [] } = useProjectDocumentTagsQuery(projectId);
  const { createTag, deleteTag } = useDocumentTagMutations(projectId);

  const selectedIds = new Set(selectedTags.map((t) => t.id));
  const trimmedQuery = query.trim();
  const ql = trimmedQuery.toLowerCase();

  const filteredTags = ql
    ? projectTags.filter((t) => t.name.toLowerCase().includes(ql))
    : projectTags;

  const exactMatchExists =
    ql !== "" && projectTags.some((t) => t.name.toLowerCase() === ql);

  const toggleTag = (tagId: number) => {
    if (busy) return;
    const next = new Set(selectedIds);
    if (next.has(tagId)) {
      next.delete(tagId);
    } else {
      next.add(tagId);
    }
    onChangeTagIds(Array.from(next));
  };

  const handleCreateTag = async () => {
    if (!trimmedQuery || exactMatchExists || createTag.isPending || busy) {
      return;
    }
    try {
      const created = await createTag.mutateAsync({
        name: trimmedQuery,
        color: newColor,
      });
      const next = new Set(selectedIds);
      next.add(created.id);
      onChangeTagIds(Array.from(next));
      setQuery("");
    } catch {
      // Mutation onError handles toast.
    }
  };

  return (
    <>
      <div className="flex flex-wrap items-center gap-1.5">
        {selectedTags.map((tag) => (
          <DocumentTagBadge
            key={tag.id}
            tag={tag}
            onRemove={() => toggleTag(tag.id)}
          />
        ))}

        <Popover
          open={open}
          onOpenChange={(nextOpen) => {
            setOpen(nextOpen);
            if (!nextOpen) setQuery("");
          }}
        >
          <PopoverTrigger asChild>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-6 gap-1 rounded-full px-2 text-xs text-muted-foreground"
            >
              <TagIcon className="size-3" />
              {selectedTags.length === 0 ? "Add tags" : "Tag"}
            </Button>
          </PopoverTrigger>
          <PopoverContent
            className="w-72 p-0"
            align="start"
            data-vaul-no-drag
          >
            <Command shouldFilter={false}>
              <CommandInput
                placeholder="Search or create tag..."
                value={query}
                onValueChange={setQuery}
                onKeyDown={(e) => {
                  // Enter selects the highlighted tag; it creates one only
                  // when nothing matches.
                  if (
                    e.key === "Enter" &&
                    filteredTags.length === 0 &&
                    trimmedQuery &&
                    !exactMatchExists
                  ) {
                    e.preventDefault();
                    void handleCreateTag();
                  }
                }}
              />
              <CommandList
                className="max-h-60 overflow-y-auto"
                onWheel={(e) => e.stopPropagation()}
              >
                {filteredTags.length === 0 && !trimmedQuery && (
                  <CommandEmpty>No tags yet. Type a name to create one.</CommandEmpty>
                )}

                {filteredTags.length > 0 && (
                  <CommandGroup heading="Project tags">
                    {filteredTags.map((tag) => {
                      const isSelected = selectedIds.has(tag.id);
                      return (
                        <CommandItem
                          key={tag.id}
                          value={String(tag.id)}
                          disabled={busy}
                          onSelect={() => toggleTag(tag.id)}
                          className="group flex items-center gap-2"
                        >
                          <Check
                            className={cn(
                              "size-4 shrink-0",
                              isSelected ? "opacity-100" : "opacity-0",
                            )}
                          />
                          <span
                            className={cn(
                              "size-2.5 rounded-full shrink-0",
                              stageSwatchClass(tag.color),
                            )}
                          />
                          <span className="flex-1 truncate">{tag.name}</span>
                          <button
                            type="button"
                            aria-label={`Delete tag ${tag.name}`}
                            onClick={(e) => {
                              e.stopPropagation();
                              setDeletingTag(tag);
                            }}
                            className="rounded p-1 text-muted-foreground opacity-0 transition-opacity hover:bg-destructive/10 hover:text-destructive group-hover:opacity-100 focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                          >
                            <Trash2 className="size-3.5" />
                          </button>
                        </CommandItem>
                      );
                    })}
                  </CommandGroup>
                )}

                {trimmedQuery !== "" && !exactMatchExists && (
                  <CommandGroup heading="Create tag">
                    <div className="space-y-2 px-2 py-1.5">
                      <div
                        className="flex flex-wrap gap-1.5"
                        role="radiogroup"
                        aria-label="New tag color"
                      >
                        {STAGE_COLORS.map((color) => (
                          <button
                            key={color}
                            type="button"
                            role="radio"
                            aria-checked={newColor === color}
                            aria-label={`Color ${color}`}
                            onClick={() => setNewColor(color)}
                            className={cn(
                              "size-4 rounded-full transition-transform focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                              stageSwatchClass(color),
                              newColor === color
                                ? "scale-110 ring-2 ring-foreground ring-offset-2 ring-offset-background"
                                : "opacity-80 hover:opacity-100",
                            )}
                          />
                        ))}
                      </div>
                      <Button
                        type="button"
                        size="sm"
                        className="w-full justify-start gap-1.5"
                        disabled={createTag.isPending || busy}
                        onClick={() => void handleCreateTag()}
                      >
                        <Plus className="size-3.5" />
                        Create &ldquo;{trimmedQuery}&rdquo;
                      </Button>
                    </div>
                  </CommandGroup>
                )}
              </CommandList>
            </Command>
          </PopoverContent>
        </Popover>
      </div>

      <ConfirmDeleteDialog
        open={deletingTag !== null}
        onOpenChange={(isOpen) => {
          if (!isOpen) setDeletingTag(null);
        }}
        title={deletingTag ? `Delete tag "${deletingTag.name}"?` : "Delete tag?"}
        description="This removes the tag from all documents in this project."
        busy={deleteTag.isPending}
        onConfirm={() => {
          if (!deletingTag) return;
          const idToDelete = deletingTag.id;
          deleteTag.mutate(idToDelete, {
            onSuccess: () => setDeletingTag(null),
          });
        }}
      />
    </>
  );
}
