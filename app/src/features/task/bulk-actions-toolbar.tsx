import { MoreHorizontal } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { BulkActionsToolbarBase } from "@/components/bulk-actions-toolbar-base";
import { useTaskMutation } from "@/queries/useTaskMutation";
import type { Task } from "@/types/types";
import { SelectTaskStage } from "@/features/stage/select-task-stage";
import { SelectTaskType } from "@/features/task/properties/select-task-type";
import { SelectTaskPriority } from "@/features/task/properties/select-task-priority";
import { SelectChecklist } from "@/features/task/properties/select-checklist";
import { TaskAssignee } from "@/features/task/properties/task-assignee";
import { DateRangePicker } from "@/components/ui/date-range-picker";
import { AddRelationshipButton } from "@/features/task/relationships/bulk-add-relationship-button";
import { MoveCopyMenu } from "@/features/task/transfer/move-copy-menu";
import { pluralize } from "@/utils/pluralize";
import { bulkResultToast } from "@/utils/bulk-result-toast";
import {
  sharedTaskType,
  sharedTaskValue,
} from "@/features/task/shared/shared-task-type";

type Props = {
  selectedTasks: Task[];
  onClear: () => void;
  /** Present on project pages (enables stage/checklist controls); null on /upcoming. */
  projectId?: number | null;
  /** Clear selection after a bulk property update (used on /upcoming). */
  clearOnUpdate?: boolean;
};

export function BulkActionsToolbar({
  selectedTasks,
  onClear,
  projectId = null,
  clearOnUpdate = false,
}: Props) {
  const { bulkUpdate, bulkDelete } = useTaskMutation(projectId);

  const count = selectedTasks.length;
  const busy = bulkUpdate.isPending || bulkDelete.isPending;
  const isProjectScoped = projectId !== null;

  const applyChange = (changes: Partial<Task>, label: string) => {
    bulkUpdate.mutate(
      { tasks: selectedTasks, changes },
      {
        onSuccess: (result) => {
          if (clearOnUpdate) {
            bulkResultToast(result, `Updated ${pluralize(result.success, "task")}.`);
            onClear();
          } else if (result.success === 0) {
            toast("No tasks needed updating.");
          } else {
            toast(`Updated ${label} on ${pluralize(result.success, "task")}.`);
          }
        },
        onError: () => toast.error(`Failed updating ${label}.`),
      },
    );
  };

  const handleDelete = () =>
    bulkDelete.mutate(
      selectedTasks.map((t) => t.ID),
      {
        onSuccess: () => {
          toast(`Deleted ${pluralize(count, "task")}.`);
          onClear();
        },
        onError: () => toast.error("Failed deleting tasks."),
      },
    );

  const sharedStage = sharedTaskValue(selectedTasks, "Stage");
  const sharedType = sharedTaskType(selectedTasks);
  const sharedPriority = sharedTaskValue(selectedTasks, "Priority");
  const sharedChecklist = sharedTaskValue(selectedTasks, "Checklist");
  const sharedAssignees = sharedTaskValue(selectedTasks, "Assignees");
  const sharedStart = sharedTaskValue(selectedTasks, "TimePlannedStart");
  const sharedEnd = sharedTaskValue(selectedTasks, "TimePlannedEnd");
  const sharedHasFromTime =
    sharedTaskValue(selectedTasks, "HasTimePlannedStart") ?? false;
  const sharedHasToTime =
    sharedTaskValue(selectedTasks, "HasTimePlannedEnd") ?? false;

  return (
    <BulkActionsToolbarBase
      count={count}
      onClear={onClear}
      delete={{
        onConfirm: handleDelete,
        title: `Delete ${pluralize(count, "task")}?`,
        description: "This action cannot be undone.",
        busy: bulkDelete.isPending,
      }}
    >
      {isProjectScoped && (
        <div className="w-32">
          <SelectTaskStage
            value={sharedStage}
            onValueChange={(v) => applyChange({ Stage: v }, "stage")}
            placeholder="Stage"
          />
        </div>
      )}
      <div className="w-32">
        <SelectTaskPriority
          value={sharedPriority}
          onValueChange={(v) => applyChange({ Priority: v }, "priority")}
          placeholder={
            !isProjectScoped && sharedPriority === undefined ? "Mixed" : "Priority"
          }
        />
      </div>
      <div className="w-80">
        <DateRangePicker
          mode="datetime"
          from={sharedStart ?? null}
          to={sharedEnd ?? null}
          hasFromTime={sharedHasFromTime}
          hasToTime={sharedHasToTime}
          onRangeChange={(s, e, hasFrom, hasTo) =>
            applyChange(
              {
                TimePlannedStart: s,
                TimePlannedEnd: e,
                HasTimePlannedStart: hasFrom,
                HasTimePlannedEnd: hasTo,
              },
              "date",
            )
          }
          placeholder={
            !isProjectScoped && sharedStart === undefined ? "Mixed" : "Select Date"
          }
        />
      </div>

      <AddRelationshipButton taskIds={selectedTasks.map((t) => t.ID)} />

      <MoveCopyMenu
        tasks={selectedTasks}
        excludeProjectId={projectId ?? undefined}
        onDone={onClear}
        disabled={busy}
      />

      <Popover>
        <PopoverTrigger asChild>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="More properties"
            disabled={busy}
          >
            <MoreHorizontal />
          </Button>
        </PopoverTrigger>
        <PopoverContent
          className="w-72 flex flex-col gap-3"
          align="start"
          sideOffset={8}
        >
          <TaskAssignee
            value={sharedAssignees ?? []}
            isMixed={sharedAssignees === undefined}
            onValueChange={(v) => applyChange({ Assignees: v }, "assignees")}
            placeholder={sharedAssignees === undefined ? "Mixed" : "Assignees"}
          />
          <SelectTaskType
            value={sharedType}
            onValueChange={(v) => applyChange({ Type: v }, "type")}
            placeholder={
              !isProjectScoped && sharedType === undefined
                ? "Mixed types"
                : "Task Type"
            }
          />
          {isProjectScoped && (
            <SelectChecklist
              value={sharedChecklist}
              onValueChange={(v) => applyChange({ Checklist: v }, "checklist")}
              placeholder="Checklist"
            />
          )}
        </PopoverContent>
      </Popover>
    </BulkActionsToolbarBase>
  );
}
