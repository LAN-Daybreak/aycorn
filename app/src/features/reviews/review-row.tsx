import { useId, useState, type KeyboardEvent } from "react";
import { Link } from "@tanstack/react-router";
import {
  ArrowRight,
  ChevronDown,
  ChevronRight,
  CircleCheck,
  CircleX,
  Clock3,
  ExternalLink,
  GitBranch,
  GitMerge,
  Link2,
  MessagesSquare,
  X,
} from "lucide-react";
import { formatDistanceToNow } from "date-fns";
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
import { cn } from "@/lib/utils";
import type { Task } from "@/types/types";
import type { ReviewItem } from "@/features/reviews/review-queue";

function TaskLinkControl({
  tasks,
  taskId,
  change,
  number,
}: {
  tasks: Map<number, Task>;
  taskId?: number;
  change: (taskId?: number) => void;
  number: number;
}) {
  const [open, setOpen] = useState(false);
  const task = taskId && tasks.get(taskId);
  return taskId ? (
    <span className="inline-flex min-w-0 max-w-full items-center gap-1 rounded-md bg-muted pl-2 text-xs">
      <Link2 className="size-3.5 shrink-0 text-muted-foreground" />
      {task ? (
        <Link
          className="max-w-56 truncate hover:underline"
          to="/task/$taskId"
          params={{ taskId: String(taskId) }}
        >
          #{taskId} {task.Name || "Untitled task"}
        </Link>
      ) : (
        <span>Task #{taskId} unavailable</span>
      )}
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        className="size-6"
        aria-label={`Unlink task #${taskId}`}
        onClick={() => change()}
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
                    change(t.ID);
                    setOpen(false);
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

function StatusBadge({ item }: { item: ReviewItem }) {
  const { pr, status } = item;
  const isDestructive =
    status.label === "Fix checks" || status.label === "Resolve conflicts";
  const isReady = status.label === "Ready to verify";
  const isMerged = pr.state === "MERGED";

  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center gap-1.5 text-xs font-medium whitespace-nowrap",
        isDestructive
          ? "text-destructive"
          : status.needsMe
            ? "text-primary"
            : isReady
              ? "text-success"
              : "text-muted-foreground",
      )}
    >
      {isDestructive ? (
        <CircleX className="size-3.5" />
      ) : isReady ? (
        <CircleCheck className="size-3.5" />
      ) : isMerged ? (
        <GitMerge className="size-3.5" />
      ) : status.needsMe ? (
        <span
          aria-hidden="true"
          className="size-1.5 rounded-full bg-current"
        />
      ) : null}
      {status.label}
    </span>
  );
}

export function ReviewRow({
  item,
  depth = 0,
  tasks,
  taskId,
  tracked,
  change,
  onMoveFocus,
}: {
  item: ReviewItem;
  depth?: number;
  tasks: Map<number, Task>;
  taskId?: number;
  tracked: boolean;
  change: (taskId?: number) => void;
  onMoveFocus?: (direction: -1 | 1, current: HTMLElement) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const detailsId = useId();
  const { repo, pr, status, parent } = item;
  const url = `https://github.com/${repo}/pull/${pr.number}`;
  const Check = status.failing
    ? CircleX
    : status.checkLabel === "Checks passed"
      ? CircleCheck
      : Clock3;
  const reviewed = status.reviewed?.commit?.oid;
  const linkedTask = taskId ? tasks.get(taskId) : undefined;
  const updatedLocale = new Date(pr.updatedAt).toLocaleString();
  const updatedAgo = formatDistanceToNow(new Date(pr.updatedAt), {
    addSuffix: true,
  });

  const handleRowKeyDown = (e: KeyboardEvent<HTMLAnchorElement>) => {
    if (e.key === " ") {
      e.preventDefault();
      setExpanded((prev) => !prev);
      return;
    }
    if (e.key === "ArrowDown" && onMoveFocus) {
      e.preventDefault();
      onMoveFocus(1, e.currentTarget);
      return;
    }
    if (e.key === "ArrowUp" && onMoveFocus) {
      e.preventDefault();
      onMoveFocus(-1, e.currentTarget);
    }
  };

  return (
    <li
      className={cn(
        "relative min-w-0 px-3 py-2.5 text-sm transition-colors hover:bg-muted/40 focus-within:bg-muted/40",
        depth === 1 && "pl-8 sm:pl-10",
        depth >= 2 && "pl-12 sm:pl-16",
      )}
    >
      {depth > 0 && (
        <span
          aria-hidden="true"
          className={cn(
            "pointer-events-none absolute top-0 h-5 w-3 rounded-bl-md border-b border-l border-border",
            depth === 1 ? "left-4 sm:left-5" : "left-8 sm:left-10",
          )}
        />
      )}

      <div className="flex min-w-0 items-start gap-2">
        <button
          type="button"
          aria-expanded={expanded}
          aria-controls={detailsId}
          aria-label={`${expanded ? "Collapse" : "Expand"} details for PR #${pr.number}`}
          onClick={() => setExpanded((prev) => !prev)}
          className="mt-0.5 inline-flex size-5 shrink-0 items-center justify-center rounded-sm text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {expanded ? (
            <ChevronDown className="size-3.5" />
          ) : (
            <ChevronRight className="size-3.5" />
          )}
        </button>

        <div className="min-w-0 flex-1 space-y-1.5">
          <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
            <h3 className="min-w-0 flex-1 font-medium leading-snug wrap-anywhere">
              <a
                href={url}
                target="_blank"
                rel="noreferrer"
                data-review-title=""
                onKeyDown={handleRowKeyDown}
                className="group/link inline rounded-sm hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <span>{pr.title}</span>
                <ExternalLink
                  aria-hidden="true"
                  className="ml-1 inline size-3 text-muted-foreground opacity-0 transition-opacity group-hover/link:opacity-100 group-focus-visible/link:opacity-100"
                />
              </a>
            </h3>
            <StatusBadge item={item} />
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

            <span className="tabular-nums">#{pr.number}</span>
            <span aria-hidden="true">·</span>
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
                  className="text-foreground/80 hover:text-foreground hover:underline"
                  href={`https://github.com/${repo}/pull/${parent}`}
                  target="_blank"
                  rel="noreferrer"
                >
                  Based on #{parent}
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

            {taskId !== undefined && (
              <>
                <span aria-hidden="true">·</span>
                {linkedTask ? (
                  <Link
                    className="inline-flex min-w-0 max-w-56 items-center gap-1 truncate text-primary hover:underline"
                    to="/task/$taskId"
                    params={{ taskId: String(taskId) }}
                  >
                    <Link2 className="size-3 shrink-0" />
                    <span className="truncate">
                      #{taskId} {linkedTask.Name || "Untitled task"}
                    </span>
                  </Link>
                ) : (
                  <span className="inline-flex items-center gap-1">
                    <Link2 className="size-3 shrink-0" />
                    Task #{taskId} unavailable
                  </span>
                )}
              </>
            )}
          </div>

          {expanded && (
            <div
              id={detailsId}
              className="mt-2 space-y-2.5 border-t border-border/70 pt-2.5 text-xs"
            >
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-muted-foreground">
                <span className="break-all font-mono text-foreground/85">
                  {pr.headRefName} → {pr.baseRefName}
                </span>
                <a
                  href={url + "/checks"}
                  target="_blank"
                  rel="noreferrer"
                  className={cn(
                    "inline-flex items-center gap-1 hover:underline",
                    status.failing && "text-destructive",
                  )}
                >
                  <Check className="size-3.5" />
                  {status.checkLabel}
                </a>
                <span>{status.reviewLabel}</span>
                {status.conflict && (
                  <span className="text-destructive">Conflicts</span>
                )}
                {status.oldApproval && (
                  <span>Approval on an earlier commit</span>
                )}
                {status.newHead && reviewed && (
                  <a
                    href={`https://github.com/${repo}/compare/${reviewed}...${pr.headRefOid}`}
                    className="text-primary hover:underline"
                    target="_blank"
                    rel="noreferrer"
                  >
                    Compare since your review
                  </a>
                )}
                {status.incomplete && (
                  <span>Partial data · verify on GitHub</span>
                )}
              </div>

              {!!status.threads.length && (
                <div className="space-y-1.5">
                  <p className="flex items-center gap-1.5 font-medium text-muted-foreground">
                    <MessagesSquare className="size-3.5" />
                    {status.threads.length} unresolved
                    {status.replies.length > 0 &&
                      ` · ${status.replies.length} with replies to you`}
                  </p>
                  <ul className="space-y-1.5 border-l border-border pl-3">
                    {status.threads.map((thread, i) => {
                      const last = thread.latest?.nodes[0];
                      const href = last?.url?.startsWith("https://github.com/")
                        ? last.url
                        : url;
                      return (
                        <li key={i} className="wrap-anywhere">
                          <a
                            href={href}
                            className="hover:underline"
                            target="_blank"
                            rel="noreferrer"
                          >
                            {last && (
                              <strong>
                                @{last.author?.login ?? "ghost"}{" "}
                                {status.replies.includes(thread)
                                  ? "replied to you"
                                  : "commented"}{" "}
                                ·{" "}
                              </strong>
                            )}
                            {thread.path}
                            {thread.isOutdated && " (outdated)"}
                          </a>
                        </li>
                      );
                    })}
                  </ul>
                </div>
              )}

              <div className="flex flex-wrap items-center gap-2 pt-0.5">
                <TaskLinkControl
                  tasks={tasks}
                  taskId={taskId}
                  change={change}
                  number={pr.number}
                />
                {tracked && !taskId && (
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    className="h-7 px-2 text-xs text-muted-foreground"
                    onClick={() => change()}
                  >
                    Stop tracking
                  </Button>
                )}
                <a
                  href={url}
                  target="_blank"
                  rel="noreferrer"
                  className="ml-auto inline-flex items-center gap-1 text-muted-foreground hover:text-foreground hover:underline"
                >
                  Open on GitHub
                  <ExternalLink className="size-3" />
                </a>
              </div>
            </div>
          )}
        </div>
      </div>
    </li>
  );
}
