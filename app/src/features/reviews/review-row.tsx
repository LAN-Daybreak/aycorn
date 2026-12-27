import { useState } from "react";
import { Link } from "@tanstack/react-router";
import {
  CircleCheck,
  CircleX,
  Clock3,
  ExternalLink,
  GitMerge,
  GitPullRequest,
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
import { cn } from "@/lib/utils";
import type { Task } from "@/types/types";
import type { Pull } from "./github";
import type { reviewStatus } from "./review-status";

export type ReviewItem = {
  repo: string;
  pr: Pull;
  status: ReturnType<typeof reviewStatus>;
  parent?: number;
};

function TaskLink({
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
      <Link2 className="size-3.5 shrink-0" />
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
        variant="ghost"
        size="icon-sm"
        aria-label={`Unlink task #${taskId}`}
        onClick={() => change()}
      >
        <X />
      </Button>
    </span>
  ) : (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          size="sm"
          variant="ghost"
          className="text-xs text-muted-foreground"
          aria-label={`Link task to PR #${number}`}
        >
          <Link2 />
          Link task
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-72 p-0">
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

export function ReviewRow({
  item,
  tasks,
  taskId,
  tracked,
  change,
}: {
  item: ReviewItem;
  tasks: Map<number, Task>;
  taskId?: number;
  tracked: boolean;
  change: (taskId?: number) => void;
}) {
  const { repo, pr, status, parent } = item;
  const url = `https://github.com/${repo}/pull/${pr.number}`;
  const Icon = pr.state === "MERGED" ? GitMerge : GitPullRequest;
  const Check = status.failing
    ? CircleX
    : status.checkLabel === "Checks passed"
      ? CircleCheck
      : Clock3;
  const reviewed = status.reviewed?.commit?.oid;
  return (
    <li className="flex min-w-0 items-start gap-3 p-4 text-sm">
      <Icon
        className={cn(
          "mt-1 hidden size-4 shrink-0 sm:block",
          status.needsMe ? "text-primary" : "text-muted-foreground",
        )}
      />
      <div className="min-w-0 flex-1 space-y-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="flex flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
            <span className="break-all font-medium">
              {repo} #{pr.number}
            </span>
            <span>@{pr.author?.login ?? "ghost"}</span>
            <time
              dateTime={pr.updatedAt}
              title={new Date(pr.updatedAt).toLocaleString()}
            >
              {formatDistanceToNow(new Date(pr.updatedAt), { addSuffix: true })}
            </time>
          </span>
          <span
            className={cn(
              "rounded-full px-2.5 py-1 text-xs font-medium",
              status.needsMe
                ? "bg-primary/10 text-primary"
                : status.label === "Ready to verify"
                  ? "bg-success/10 text-success"
                  : "bg-muted text-muted-foreground",
            )}
          >
            {status.label}
          </span>
        </div>
        <h3 className="font-semibold wrap-anywhere">
          <a
            href={url}
            target="_blank"
            rel="noreferrer"
            className="hover:underline"
          >
            {pr.title}{" "}
            <ExternalLink className="inline size-3.5 text-muted-foreground" />
          </a>
        </h3>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-xs text-muted-foreground">
          <span className="break-all font-mono">
            {pr.headRefName} → {pr.baseRefName}
          </span>
          {parent && (
            <a
              className="text-primary hover:underline"
              href={`https://github.com/${repo}/pull/${parent}`}
              target="_blank"
              rel="noreferrer"
            >
              Based on #{parent}
            </a>
          )}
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
          {status.oldApproval && <span>Approval on an earlier commit</span>}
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
          {status.incomplete && <span>Partial data · verify on GitHub</span>}
        </div>
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div className="min-w-0 flex-1 basis-48">
            {!!status.threads.length && (
              <details className="text-xs">
                <summary className="cursor-pointer py-2 text-muted-foreground hover:text-foreground">
                  <MessagesSquare className="mr-1 inline size-3.5" />{" "}
                  {status.threads.length} unresolved
                  {status.replies.length > 0 &&
                    ` · ${status.replies.length} with replies to you`}
                </summary>
                <ul className="space-y-2 border-l pl-3">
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
              </details>
            )}
          </div>
          <div className="flex max-w-full flex-wrap items-center gap-1">
            <TaskLink
              tasks={tasks}
              taskId={taskId}
              change={change}
              number={pr.number}
            />
            {tracked && !taskId && (
              <Button
                size="sm"
                variant="ghost"
                className="text-xs text-muted-foreground"
                onClick={() => change()}
              >
                Stop tracking
              </Button>
            )}
          </div>
        </div>
      </div>
    </li>
  );
}
