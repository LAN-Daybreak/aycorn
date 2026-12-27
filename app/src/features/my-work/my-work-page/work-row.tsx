import { Link } from "@tanstack/react-router";
import { OctagonMinus } from "lucide-react";
import { RelativeTimeWithTooltip } from "@/components/relative-time-with-tooltip";
import { Badge } from "@/components/ui/badge";
import { Item, ItemContent } from "@/components/ui/item";
import type { WorkItem } from "@/features/my-work/work-queue";
import { ProjectIcon } from "@/features/projects/project-icon";
import { stageBulletClass } from "@/features/stage/stage-palette";
import TaskPriorityIcon from "@/features/task/properties/icons/TaskPriorityIcon";
import { TaskPlannedDates } from "@/features/task/properties/task-planned-dates";
import { priorityBadgeClass } from "@/features/task/properties/task-priority-palette";
import { cn } from "@/lib/utils";

const linkClass =
  "rounded-sm wrap-anywhere underline-offset-4 hover:underline focus-visible:ring-2 focus-visible:ring-ring";

export function WorkRow({ item }: { item: WorkItem }) {
  const project = item.Project;

  return (
    <Item
      role="listitem"
      size="sm"
      className="items-start rounded-none border-0 border-b border-border first:rounded-t-lg last:rounded-b-lg last:border-b-0 hover:bg-muted/40 focus-within:bg-muted/40"
    >
      <ItemContent className="min-w-0 basis-full gap-2 @2xl/main:grid @2xl/main:basis-72 @2xl/main:grid-cols-[5.5rem_minmax(0,1fr)] @2xl/main:items-start">
        <div className="flex flex-wrap items-start gap-2 @2xl/main:contents">
          {item.Priority && (
            <Badge
              variant="secondary"
              className={priorityBadgeClass(item.Priority)}
            >
              <TaskPriorityIcon variant={item.Priority} />
              {item.Priority}
            </Badge>
          )}
          <Link
            to="/task/$taskId"
            params={{ taskId: String(item.ID) }}
            className={cn(
              linkClass,
              "min-w-0 flex-1 basis-32 font-medium @2xl/main:col-start-2",
            )}
          >
            {item.Name || "Untitled task"}
          </Link>
        </div>
        <div className="col-start-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
          <Link
            to="/project/$projectId"
            params={{ projectId: String(project.ID) }}
            className={cn(
              linkClass,
              "inline-flex min-w-0 items-center gap-1.5",
            )}
          >
            <ProjectIcon project={project} className="size-3.5" />
            {project.Name || "Untitled project"}
          </Link>
          <span className="wrap-anywhere">
            <span aria-hidden="true" className="mr-2">
              /
            </span>
            {item.ChecklistName || "Untitled checklist"}
          </span>
          <span className="inline-flex min-w-0 items-center gap-1.5 wrap-anywhere">
            <span
              className={cn(
                "size-1.5 shrink-0 rounded-full",
                stageBulletClass(item.StageColor),
              )}
            />
            {item.StageName || "Untitled stage"}
          </span>
        </div>
        {item.Blockers.length > 0 && (
          <div className="col-start-2 flex flex-wrap items-baseline gap-x-2 gap-y-1 text-xs">
            <span className="inline-flex items-center gap-1 text-muted-foreground">
              <OctagonMinus className="size-3.5 text-destructive" />
              Blocked by
            </span>
            {item.Blockers.map((blocker) => (
              <Link
                key={blocker.ID}
                to="/task/$taskId"
                params={{ taskId: String(blocker.ID) }}
                className={cn(
                  linkClass,
                  "underline decoration-muted-foreground/50 hover:decoration-foreground",
                )}
              >
                {blocker.Name || `Task #${blocker.ID}`}
              </Link>
            ))}
          </div>
        )}
      </ItemContent>
      <div className="flex max-w-full flex-wrap items-center gap-2 @2xl/main:flex-col @2xl/main:items-end">
        <TaskPlannedDates
          start={item.TimePlannedStart}
          end={item.TimePlannedEnd}
          hasStartTime={item.HasTimePlannedStart}
          hasEndTime={item.HasTimePlannedEnd}
          className="max-w-full whitespace-normal"
        />
        {item.TimeCreated && (
          <RelativeTimeWithTooltip
            date={item.TimeCreated}
            label="Created"
            className="text-xs"
          />
        )}
      </div>
    </Item>
  );
}
