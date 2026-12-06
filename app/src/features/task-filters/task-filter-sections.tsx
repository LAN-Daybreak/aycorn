import { AssigneeSection } from "@/features/task-filters/sections/assignee-section";
import { DateFilterSection } from "@/features/task-filters/sections/date-filter-section";
import { PrioritySection } from "@/features/task-filters/sections/priority-section";
import { StatusSection } from "@/features/task-filters/sections/status-section";
import { TypeSection } from "@/features/task-filters/sections/type-section";
import type { useTaskFilters } from "@/features/task-filters/hooks/useTaskFilters";
import type {
  Stage,
  TaskType,
  TaskTypeCategory,
  WorkflowSummary,
} from "@/types/types";

type Props = {
  api: Pick<
    ReturnType<typeof useTaskFilters>,
    | "filters"
    | "toggleFilter"
    | "clearFilterDim"
    | "setDateFilter"
    | "setHasTimeFilter"
    | "setDateMode"
  >;
  stages: Stage[];
  workflows?: WorkflowSummary[];
  taskTypes: TaskType[];
  taskTypeCategories: TaskTypeCategory[];
  assignees: string[];
};

export function TaskFilterSections({
  api: {
    filters,
    toggleFilter: onToggle,
    clearFilterDim: onClearDim,
    setDateFilter: onSetDate,
    setHasTimeFilter: onSetHasTime,
    setDateMode: onSetDateMode,
  },
  stages,
  workflows,
  taskTypes,
  taskTypeCategories,
  assignees,
}: Props) {
  return (
    <>
      <div className="flex flex-col gap-3">
        <span className="text-sm text-muted-foreground">Task</span>
        <StatusSection
          stages={stages}
          workflows={workflows}
          selected={filters.stage}
          onToggle={(k) => onToggle("stage", k)}
          onClear={() => onClearDim("stage")}
        />
        <TypeSection
          taskTypes={taskTypes}
          categories={taskTypeCategories}
          selected={filters.type}
          onToggle={(k) => onToggle("type", k)}
          onClear={() => onClearDim("type")}
        />
        <AssigneeSection
          assignees={assignees}
          selected={filters.assignee}
          onToggle={(k) => onToggle("assignee", k)}
          onClear={() => onClearDim("assignee")}
        />
        <PrioritySection
          selected={filters.priority}
          onToggle={(k) => onToggle("priority", k)}
          onClear={() => onClearDim("priority")}
        />
      </div>

      <div className="flex flex-col gap-3">
        <span className="text-sm text-muted-foreground">Dates</span>
        <DateFilterSection
          label="Time Planned"
          modeKey="plannedMode"
          modeLabels={{
            all: "All Tasks (Planned & Not Planned)",
            none: "Not Planned",
            with: "Planned",
          }}
          fromKey="plannedFrom"
          toKey="plannedTo"
          hasFromTimeKey="plannedFromHasTime"
          hasToTimeKey="plannedToHasTime"
          mode="datetime"
          dates={filters.dates}
          onSet={onSetDate}
          onSetHasTime={onSetHasTime}
          onSetMode={onSetDateMode}
        />
        <DateFilterSection
          label="Time Completed"
          modeKey="completedMode"
          modeLabels={{
            all: "All Tasks (Completed & Not Completed)",
            none: "Not Completed",
            with: "Completed",
          }}
          fromKey="completedFrom"
          toKey="completedTo"
          hasFromTimeKey="completedFromHasTime"
          hasToTimeKey="completedToHasTime"
          mode="datetime"
          dates={filters.dates}
          onSet={onSetDate}
          onSetHasTime={onSetHasTime}
          onSetMode={onSetDateMode}
        />
      </div>
    </>
  );
}
