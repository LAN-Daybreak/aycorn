import {
  CircleCheck,
  CircleX,
  Clock3,
  ExternalLink,
  MessagesSquare,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import type { Task } from "@/types/types";
import type { ReviewItem, TaskLink } from "@/features/reviews/review-queue";
import { TaskLinkControl } from "@/features/reviews/review-row/task-link-control";

export function ReviewDetails({
  id,
  item,
  url,
  showLabel,
  tasks,
  tasksLoading,
  link,
  tracked,
  change,
}: {
  id: string;
  item: ReviewItem;
  url: string;
  showLabel: boolean;
  tasks: Map<number, Task>;
  tasksLoading: boolean;
  link?: TaskLink | null;
  tracked: boolean;
  change: (link: TaskLink | null | undefined) => boolean;
}) {
  const { repo, pr, status } = item;
  const Check = status.failing
    ? CircleX
    : status.checkLabel === "Checks passed"
      ? CircleCheck
      : Clock3;
  const reviewed = status.reviewed?.commit?.oid;

  return (
    <div
      id={id}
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
        {showLabel && <span>{status.label}</span>}
        <span>{status.reviewLabel}</span>
        {status.conflict && <span className="text-destructive">Conflicts</span>}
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
          tasksLoading={tasksLoading}
          link={link}
          change={change}
          number={pr.number}
        />
        {tracked && !link && (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-7 px-2 text-xs text-muted-foreground"
            onClick={() => change(undefined)}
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
  );
}
