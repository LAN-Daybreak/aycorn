import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { Link2Icon, PlusIcon, XIcon } from "lucide-react";
import { TruncatedText } from "@/components/truncated-text";
import { Badge } from "@/components/ui/badge";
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
import { Skeleton } from "@/components/ui/skeleton";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import type { DocumentLinkedTask } from "@/features/documents/document-types";
import { useTaskDocumentMutations } from "@/features/documents/queries/useTaskDocumentMutations";
import { useProjectDetailsQuery } from "@/features/projects/queries/useProjects";
import { EMPTY_FILTERS } from "@/features/task-filters/task-filters";

/**
 * Displays tasks linked to a document with clickable links to `/task/$taskId`,
 * unlink controls, and a searchable same-project task linker.
 */
export function DocumentLinkedTasksSection({
  projectId,
  documentId,
  linkedTasks,
}: {
  projectId: number;
  documentId: number;
  linkedTasks: DocumentLinkedTask[];
}) {
  const [pickerOpen, setPickerOpen] = useState(false);
  const { linkDocument, unlinkDocument } = useTaskDocumentMutations(projectId);
  const { data: projectDetails, isPending } = useProjectDetailsQuery(
    projectId,
    EMPTY_FILTERS,
    pickerOpen && projectId > 0,
  );

  const linkedTaskIds = useMemo(
    () => new Set(linkedTasks.map((t) => t.id)),
    [linkedTasks],
  );

  const availableTasks = useMemo(
    () =>
      (projectDetails?.Tasks ?? []).filter((t) => !linkedTaskIds.has(t.ID)),
    [projectDetails?.Tasks, linkedTaskIds],
  );

  return (
    <div className="flex flex-wrap items-center gap-1.5">
      <span className="inline-flex items-center gap-1 text-xs font-medium text-muted-foreground mr-1">
        <Link2Icon className="size-3.5" />
        Tasks
      </span>

      {linkedTasks.map((task) => (
        <span
          key={task.id}
          className="inline-flex max-w-56 items-center gap-1 rounded-full border bg-secondary/60 pl-2 pr-1 py-0.5 text-xs"
        >
          <Tooltip>
            <TooltipTrigger asChild>
              <Link
                to="/task/$taskId"
                params={{ taskId: String(task.id) }}
                className="flex min-w-0 items-center gap-1 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-xs"
              >
                <span className="shrink-0 font-mono text-muted-foreground">
                  #{task.id}
                </span>
                <span className="truncate font-medium text-foreground">
                  {task.name || "Untitled Task"}
                </span>
              </Link>
            </TooltipTrigger>
            <TooltipContent>
              #{task.id} — {task.name || "Untitled Task"}
            </TooltipContent>
          </Tooltip>

          <button
            type="button"
            aria-label={`Unlink task #${task.id}`}
            disabled={unlinkDocument.isPending}
            onClick={() =>
              unlinkDocument.mutate({ taskId: task.id, documentId })
            }
            className="inline-flex size-4 shrink-0 items-center justify-center rounded-full text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <XIcon className="size-3" />
          </button>
        </span>
      ))}

      <Popover open={pickerOpen} onOpenChange={setPickerOpen}>
        <PopoverTrigger asChild>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-6 px-2 text-xs text-muted-foreground hover:text-foreground"
          >
            <PlusIcon className="size-3" />
            Link task
          </Button>
        </PopoverTrigger>
        <PopoverContent className="w-72 p-0" align="start">
          <Command>
            <CommandInput placeholder="Search project tasks..." />
            <CommandList className="max-h-60">
              {isPending ? (
                <div className="flex flex-col gap-2 p-2">
                  <Skeleton className="h-7 w-full" />
                  <Skeleton className="h-7 w-full" />
                </div>
              ) : (
                <>
                  <CommandEmpty>No linkable tasks found.</CommandEmpty>
                  <CommandGroup heading="Project tasks">
                    {availableTasks.map((task) => (
                      <CommandItem
                        key={task.ID}
                        value={`#${task.ID} ${task.Name}`}
                        onSelect={() => {
                          linkDocument.mutate({
                            taskId: task.ID,
                            documentId,
                          });
                          setPickerOpen(false);
                        }}
                        className="flex items-center gap-2"
                      >
                        <Badge
                          variant="outline"
                          className="shrink-0 font-mono text-[10px] px-1.5 py-0"
                        >
                          #{task.ID}
                        </Badge>
                        <TruncatedText
                          text={task.Name}
                          fallback="Untitled Task"
                          className="text-sm"
                        />
                      </CommandItem>
                    ))}
                  </CommandGroup>
                </>
              )}
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
    </div>
  );
}
