import { Link } from "@tanstack/react-router";
import { Badge } from "@/components/ui/badge";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import type { DocumentLinkedTask } from "@/features/documents/document-types";

/**
 * Compact linked-task ticket pills rendered beside document tags:
 * - 1 task: clickable `#<id>` pill with `#<id> — <Task Name>` tooltip
 * - >1 tasks: clickable `#<firstId>` pill + `+<N>` badge with tooltip listing all tasks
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
    <span className="inline-flex items-center gap-1">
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
        <TooltipContent>
          #{first.id} — {first.name || "Untitled Task"}
        </TooltipContent>
      </Tooltip>

      {restCount > 0 && (
        <Tooltip>
          <TooltipTrigger asChild>
            <span tabIndex={0} className="inline-flex items-center rounded-full">
              <Badge variant="outline" className="font-mono text-xs">
                +{restCount}
              </Badge>
            </span>
          </TooltipTrigger>
          <TooltipContent className="max-w-xs">
            <ul className="flex flex-col gap-0.5 text-xs">
              {linkedTasks.map((t) => (
                <li key={t.id} className="truncate">
                  <span className="font-mono">#{t.id}</span> —{" "}
                  {t.name || "Untitled Task"}
                </li>
              ))}
            </ul>
          </TooltipContent>
        </Tooltip>
      )}
    </span>
  );
}
