import type React from "react";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Separator } from "@/components/ui/separator";
import { ChevronDown, LandPlotIcon, User } from "lucide-react";
import { cn } from "@/lib/utils";
import {
  EditableTaskName,
  type EditableTaskNameHandle,
} from "@/features/task/header/editable-task-name";
import { SelectTaskPriority } from "@/features/task/properties/select-task-priority";
import { SelectTaskType } from "@/features/task/properties/select-task-type";
import { SelectTaskStage } from "@/features/stage/select-task-stage";
import { SelectChecklist } from "@/features/task/properties/select-checklist";
import { TaskAssignee } from "@/features/task/properties/task-assignee";
import { TaskProperty } from "@/features/task/properties/task-property";
import RelativePlannedDateBadge from "@/features/task/properties/relative-planned-date-badge";
import { DatePickerInput } from "@/components/DatePickerInput";
import { TaskRelationshipsCard } from "@/features/task/relationships/task-relationships-card";
import { TaskRelationshipBadges } from "@/features/task/relationships/task-relationship-badges";
import type { ChecklistTask, Stage, Task } from "@/types/types";

type Props = {
  task: ChecklistTask;
  stage?: Stage;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onTaskChange: (task: Task) => void;
  nameRef?: React.Ref<EditableTaskNameHandle>;
  headerActions?: React.ReactNode;
  leadingBadges?: React.ReactNode;
  headerClassName?: string;
  badgesClassName?: string;
  contentClassName?: string;
};

export function TaskPropertiesCollapsible({
  task,
  stage,
  open,
  onOpenChange,
  onTaskChange,
  nameRef,
  headerActions,
  leadingBadges,
  headerClassName,
  badgesClassName,
  contentClassName,
}: Props) {
  return (
    <Collapsible open={open} onOpenChange={onOpenChange}>
      <div className={cn("flex items-start gap-1", headerClassName)}>
        <EditableTaskName ref={nameRef} onChange={onTaskChange} />
        <CollapsibleTrigger asChild>
          <Button variant="ghost" size="icon" className="shrink-0 self-start">
            <ChevronDown
              className={cn(
                "transition-transform duration-200",
                open && "rotate-180",
              )}
            />
          </Button>
        </CollapsibleTrigger>
        {headerActions}
      </div>

      {!open && (
        <div className={cn("flex flex-wrap items-center gap-1.5 pb-2", badgesClassName)}>
          {leadingBadges}
          <Badge variant="secondary">
            <LandPlotIcon className="size-2" />
            {task.ChecklistName}
          </Badge>
          <Badge
            variant={task.Assignee !== "" ? "secondary" : "outline"}
            className={task.Assignee !== "" ? "" : "text-muted-foreground"}
          >
            <User className="size-2" />
            {task.Assignee !== "" ? task.Assignee : "—"}
          </Badge>
          <RelativePlannedDateBadge
            start={task.TimePlannedStart}
            end={task.TimePlannedEnd}
            overdue={
              task.TimePlannedStart !== null &&
              new Date(task.TimePlannedEnd ?? task.TimePlannedStart) < new Date() &&
              stage?.Type !== "done"
            }
          />
          <Separator orientation="vertical" className="h-4! sm:mx-2" />
          <TaskRelationshipBadges taskId={task.ID} />
        </div>
      )}

      <CollapsibleContent
        className={cn(
          "border pl-3 p-2 sm:p-5 rounded-lg overflow-hidden data-[state=open]:animate-collapsible-down data-[state=closed]:animate-collapsible-up",
          contentClassName,
        )}
      >
        <section className="flex flex-col gap-2">
          <TaskProperty label="Priority" htmlFor="priority">
            <SelectTaskPriority onChange={onTaskChange} />
          </TaskProperty>
          <TaskProperty label="Type" htmlFor="type">
            <SelectTaskType onChange={onTaskChange} />
          </TaskProperty>
          <TaskProperty label="Stage" htmlFor="stage">
            <SelectTaskStage onChange={onTaskChange} />
          </TaskProperty>
          <TaskProperty label="Checklist" htmlFor="checklist">
            <SelectChecklist onChange={onTaskChange} />
          </TaskProperty>
          <TaskProperty label="Assignee" htmlFor="assignee">
            <TaskAssignee onChange={onTaskChange} />
          </TaskProperty>
          <TaskProperty label="Date" htmlFor="date">
            <DatePickerInput onChange={onTaskChange} />
          </TaskProperty>

          <Separator orientation="horizontal" className="my-2" />

          <TaskRelationshipsCard />
        </section>
      </CollapsibleContent>
    </Collapsible>
  );
}
