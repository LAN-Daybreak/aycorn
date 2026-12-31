import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { Link2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  resolveLinkedTask,
  type TaskLink,
} from "@/features/reviews/review-queue";
import type { Task } from "@/types/types";

export function TaskLinkControl({
  tasks,
  tasksLoading,
  link,
  change,
  number,
}: {
  tasks: Map<number, Task>;
  tasksLoading: boolean;
  link?: TaskLink | null;
  change: (link: TaskLink | null | undefined) => boolean;
  number: number;
}) {
  const [open, setOpen] = useState(false);
  const task = resolveLinkedTask(link, tasks);
  const label = task ? `#${link!.id} ${task.Name || "Untitled task"}` : "";

  return link ? (
    <span className="inline-flex min-w-0 max-w-full items-center gap-1 rounded-md bg-muted pl-2 text-xs">
      <Link2 className="size-3.5 shrink-0 text-muted-foreground" />
      {task ? (
        <Tooltip>
          <TooltipTrigger asChild>
            <Link
              className="max-w-56 truncate hover:underline"
              to="/task/$taskId"
              params={{ taskId: String(link.id) }}
            >
              {label}
            </Link>
          </TooltipTrigger>
          <TooltipContent>{label}</TooltipContent>
        </Tooltip>
      ) : tasksLoading ? (
        <span className="text-muted-foreground">Task #{link.id}</span>
      ) : (
        <span>Task #{link.id} unavailable</span>
      )}
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        className="size-6"
        aria-label={`Unlink task #${link.id}`}
        onClick={() => change(null)}
      >
        <X className="size-3.5" />
      </Button>
    </span>
  ) : (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 gap-1.5 px-2 text-xs"
          aria-label={`Link task to PR #${number}`}
        >
          <Link2 className="size-3.5" />
          Link task
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className="w-72 p-0">
        <Command>
          <CommandInput placeholder="Search project tasks…" />
          <CommandList>
            <CommandEmpty>No matching tasks</CommandEmpty>
            {open &&
              Array.from(tasks.values(), (t) => (
                <CommandItem
                  key={t.ID}
                  value={`#${t.ID} ${t.Name}`}
                  onSelect={() => {
                    if (
                      change({ id: t.ID, createdAt: t.TimeCreated ?? null })
                    ) {
                      setOpen(false);
                    }
                  }}
                >
                  <span className="text-muted-foreground">#{t.ID}</span>{" "}
                  {t.Name || "Untitled task"}
                </CommandItem>
              ))}
          </CommandList>
        </Command>
        <p className="border-t p-2 text-xs text-muted-foreground">
          Links stay in this browser. Linking keeps the PR visible after it
          closes.
        </p>
      </PopoverContent>
    </Popover>
  );
}
