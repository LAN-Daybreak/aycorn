import { useId, useState, type KeyboardEvent } from "react";
import { Link } from "@tanstack/react-router";
import {
  ArrowRight,
  ChevronDown,
  ChevronRight,
  ExternalLink,
  GitBranch,
  Link2,
} from "lucide-react";
import { formatDistanceToNow } from "date-fns";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import type { Task } from "@/types/types";
import {
  resolveLinkedTask,
  type ReviewTreeNode,
  type Source,
  type TaskLink,
} from "@/features/reviews/review-queue";
import { ReviewDetails } from "@/features/reviews/review-row/review-details";
import { StackTrigger } from "@/features/reviews/review-row/stack-trigger";
import { toneText } from "@/features/reviews/review-row/tone-classes";

const MAX_INDENT = 2;

// The elbow reaches up through the 8px gap above the card; the bridge carries
// the line past this item (and its own stack) to the next sibling's elbow.
const connectorClasses = cn(
  "before:pointer-events-none before:absolute before:top-3.5 before:bottom-0 before:-left-[18px] before:w-0 before:border-l-[1.5px] before:border-(--stack-line) last:before:hidden",
  "after:pointer-events-none after:absolute after:-top-2 after:-left-[18px] after:h-[31px] after:w-[18px] after:rounded-bl-[9px] after:border-b-[1.5px] after:border-l-[1.5px] after:border-(--stack-line)",
);

export function ReviewRow({
  node,
  tasks,
  tasksLoading,
  links,
  onTrack,
  onMoveFocus,
}: {
  node: ReviewTreeNode;
  tasks: Map<number, Task>;
  tasksLoading: boolean;
  links: Source["links"];
  onTrack: (number: number, link: TaskLink | null | undefined) => boolean;
  onMoveFocus: (direction: -1 | 1, current: HTMLElement) => void;
}) {
  const [detailsOpen, setDetailsOpen] = useState(false);
  const [stackOpen, setStackOpen] = useState(false);
  const detailsId = useId();
  const stackId = useId();
  const { item, depth, children, stack } = node;
  const { repo, pr, status, parent } = item;
  const url = `https://github.com/${repo}/pull/${pr.number}`;
  const link = links[pr.number] ?? null;
  const linkedTask = resolveLinkedTask(link, tasks);
  const linkedTaskLabel = linkedTask
    ? `#${link!.id} ${linkedTask.Name || "Untitled task"}`
    : "";
  const updatedLocale = new Date(pr.updatedAt).toLocaleString();
  const updatedAgo = formatDistanceToNow(new Date(pr.updatedAt), {
    addSuffix: true,
  });
  const showStack = stack !== null && stackOpen;
  const nestStack = depth < MAX_INDENT;

  const handleTitleKeyDown = (e: KeyboardEvent<HTMLAnchorElement>) => {
    if (e.key === " ") {
      e.preventDefault();
      setDetailsOpen((prev) => !prev);
      return;
    }
    if (e.key === "ArrowDown") {
      e.preventDefault();
      onMoveFocus(1, e.currentTarget);
      return;
    }
    if (e.key === "ArrowUp") {
      e.preventDefault();
      onMoveFocus(-1, e.currentTarget);
    }
  };

  const childRows = showStack
    ? children.map((child) => (
        <ReviewRow
          key={child.item.pr.number}
          node={child}
          tasks={tasks}
          tasksLoading={tasksLoading}
          links={links}
          onTrack={onTrack}
          onMoveFocus={onMoveFocus}
        />
      ))
    : null;

  return (
    <>
      <li className={cn("relative min-w-0", depth > 0 && connectorClasses)}>
        <article
          className={cn(
            "flex min-w-0 items-start gap-2 rounded-lg border bg-card px-3 py-2.5 text-sm text-card-foreground transition-colors",
            showStack
              ? "border-(--stack-card-accent)"
              : "border-border hover:border-foreground/25",
          )}
        >
          <button
            type="button"
            aria-expanded={detailsOpen}
            aria-controls={detailsId}
            aria-label={`${detailsOpen ? "Collapse" : "Expand"} details for PR #${pr.number}`}
            onClick={() => setDetailsOpen((prev) => !prev)}
            className="inline-flex size-5 shrink-0 items-center justify-center rounded-sm text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {detailsOpen ? (
              <ChevronDown className="size-3.5" />
            ) : (
              <ChevronRight className="size-3.5" />
            )}
          </button>

          <div className="min-w-0 flex-1 space-y-1.5">
            <div className="flex items-start justify-between gap-3">
              <h3 className="min-w-0 flex-1 font-medium leading-5 wrap-anywhere">
                <a
                  href={url}
                  target="_blank"
                  rel="noreferrer"
                  data-review-title=""
                  onKeyDown={handleTitleKeyDown}
                  className="group/link inline rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <span className="group-hover/link:underline">{pr.title}</span>{" "}
                  <span className="ml-0.5 text-xs font-normal whitespace-nowrap text-muted-foreground tabular-nums">
                    #{pr.number}
                  </span>
                  <ExternalLink
                    aria-hidden="true"
                    className="ml-1 inline size-3 text-muted-foreground opacity-0 transition-opacity group-hover/link:opacity-100 group-focus-visible/link:opacity-100"
                  />
                </a>
              </h3>
              {stack ? (
                <StackTrigger
                  number={pr.number}
                  stack={stack}
                  open={stackOpen}
                  controls={nestStack ? stackId : undefined}
                  onToggle={() => setStackOpen((prev) => !prev)}
                />
              ) : (
                <span
                  className={cn(
                    "shrink-0 text-xs leading-5 font-semibold whitespace-nowrap",
                    toneText[status.tone],
                  )}
                >
                  {status.shortLabel}
                </span>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
              <Tooltip>
                <TooltipTrigger asChild>
                  <span className="inline-flex min-w-0 max-w-full items-center gap-1 rounded bg-muted/70 px-1.5 py-0.5 font-mono text-[11px] text-foreground/85">
                    <GitBranch className="size-3 shrink-0 text-muted-foreground" />
                    <span className="max-w-36 truncate sm:max-w-52">
                      {pr.headRefName}
                    </span>
                    <ArrowRight
                      aria-hidden="true"
                      className="size-3 shrink-0 text-muted-foreground"
                    />
                    <span className="max-w-28 truncate sm:max-w-44">
                      {pr.baseRefName}
                    </span>
                  </span>
                </TooltipTrigger>
                <TooltipContent className="font-mono text-xs">
                  {pr.headRefName} → {pr.baseRefName}
                </TooltipContent>
              </Tooltip>

              <span>
                {pr.viewerDidAuthor ? "You" : `@${pr.author?.login ?? "ghost"}`}
              </span>
              <span aria-hidden="true">·</span>
              <Tooltip>
                <TooltipTrigger asChild>
                  <time dateTime={pr.updatedAt}>{updatedAgo}</time>
                </TooltipTrigger>
                <TooltipContent>{updatedLocale}</TooltipContent>
              </Tooltip>

              {parent !== undefined && (
                <>
                  <span aria-hidden="true">·</span>
                  <a
                    className="rounded-sm font-medium text-violet-600 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring dark:text-violet-400"
                    href={`https://github.com/${repo}/pull/${parent}`}
                    target="_blank"
                    rel="noreferrer"
                  >
                    Into #{parent}
                  </a>
                </>
              )}

              {status.secondaryNotes.map((note) => (
                <span key={note} className="inline-flex items-center gap-2">
                  <span aria-hidden="true">·</span>
                  <span
                    className={cn(
                      (note === "Conflicts" || note === "Checks failed") &&
                        "text-destructive",
                    )}
                  >
                    {note}
                  </span>
                </span>
              ))}

              {link && (
                <>
                  <span aria-hidden="true">·</span>
                  {linkedTask ? (
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <Link
                          className="inline-flex min-w-0 max-w-56 items-center gap-1 truncate text-primary hover:underline"
                          to="/task/$taskId"
                          params={{ taskId: String(link.id) }}
                        >
                          <Link2 className="size-3 shrink-0" />
                          <span className="truncate">{linkedTaskLabel}</span>
                        </Link>
                      </TooltipTrigger>
                      <TooltipContent>{linkedTaskLabel}</TooltipContent>
                    </Tooltip>
                  ) : tasksLoading ? (
                    <span className="inline-flex items-center gap-1 text-muted-foreground">
                      <Link2 className="size-3 shrink-0" />
                      Task #{link.id}
                    </span>
                  ) : (
                    <span className="inline-flex items-center gap-1">
                      <Link2 className="size-3 shrink-0" />
                      Task #{link.id} unavailable
                    </span>
                  )}
                </>
              )}
            </div>

            {detailsOpen && (
              <ReviewDetails
                id={detailsId}
                item={item}
                url={url}
                showLabel={stack !== null || status.label !== status.shortLabel}
                tasks={tasks}
                tasksLoading={tasksLoading}
                link={link}
                tracked={pr.number in links}
                change={(nextLink) => onTrack(pr.number, nextLink)}
              />
            )}
          </div>
        </article>

        {depth > 0 && (
          <span
            aria-hidden="true"
            className="pointer-events-none absolute top-[18.75px] -left-[3.5px] z-1 size-[7px] rounded-full bg-violet-600 dark:bg-violet-400"
          />
        )}

        {childRows && nestStack && (
          <ul id={stackId} className="mt-2 space-y-2 pl-8 sm:pl-9">
            {childRows}
          </ul>
        )}
      </li>
      {/* Past the indent cap, the stack continues in its parent's list. */}
      {!nestStack && childRows}
    </>
  );
}
