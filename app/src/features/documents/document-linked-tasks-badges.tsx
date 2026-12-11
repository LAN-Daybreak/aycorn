import { Link } from "@tanstack/react-router";
import { Badge } from "@/components/ui/badge";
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
import type { DocumentLinkedTask } from "@/features/documents/document-types";

const taskLabel = (task: DocumentLinkedTask) =>
  `#${task.id} — ${task.name || "Untitled Task"}`;

/**
 * Compact linked-task pills rendered beside document tags: a `#<id>` link to
 * the first task, plus a `+<N>` button opening a list of links to all of them.
 * Clicks stop propagating so they don't reach the row's open/select handlers.
 */
export function DocumentLinkedTasksBadges({
  linkedTasks,
}: {
  linkedTasks: DocumentLinkedTask[];
}) {
  if (linkedTasks.length === 0) return null;

  const first = linkedTasks[0];
  const restCount = linkedTasks.length - 1;

  return (
    <span className="relative z-10 inline-flex items-center gap-1">
      <Tooltip>
        <TooltipTrigger asChild>
          <Link
            to="/task/$taskId"
            params={{ taskId: String(first.id) }}
            onClick={(e) => e.stopPropagation()}
            className="inline-flex items-center rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <Badge
              variant="secondary"
              className="font-mono text-xs hover:bg-secondary/80"
            >
              #{first.id}
            </Badge>
          </Link>
        </TooltipTrigger>
        <TooltipContent>{taskLabel(first)}</TooltipContent>
      </Tooltip>

      {restCount > 0 && (
        <Popover>
          <PopoverTrigger asChild>
            <button
              type="button"
              aria-label={`Show all ${linkedTasks.length} linked tasks`}
              onClick={(e) => e.stopPropagation()}
              className="inline-flex items-center rounded-full focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Badge variant="outline" className="font-mono text-xs hover:bg-accent">
                +{restCount}
              </Badge>
            </button>
          </PopoverTrigger>
          <PopoverContent
            align="start"
            className="w-72 p-1"
            onClick={(e) => e.stopPropagation()}
          >
            <ul className="flex flex-col">
              {linkedTasks.map((task) => (
                <li key={task.id}>
                  <Link
                    to="/task/$taskId"
                    params={{ taskId: String(task.id) }}
                    className="block rounded-sm px-2 py-1.5 text-xs break-words hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  >
                    <span className="font-mono text-muted-foreground">
                      #{task.id}
                    </span>{" "}
                    {task.name || "Untitled Task"}
                  </Link>
                </li>
              ))}
            </ul>
          </PopoverContent>
        </Popover>
      )}
    </span>
  );
}
