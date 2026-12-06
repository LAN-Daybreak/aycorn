import { Switch } from "@/components/ui/switch";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { FilterDrawerFrame } from "@/features/task-filters/filter-drawer-frame";
import { ProjectSection } from "@/features/task-filters/sections/project-section";
import { ChecklistSection } from "@/features/task-filters/sections/checklist-section";
import { TaskFilterSections } from "@/features/task-filters/task-filter-sections";
import { useUpcomingFiltersContext } from "@/features/upcoming/upcoming-filters-context";
import type { MultiSelectOptionGroup } from "@/components/ui/multi-select-combobox";
import type {
  Project,
  Stage,
  TaskFacets,
  TaskTypeCategory,
  TaskTypeGlobal,
  WorkflowSummary,
} from "@/types/types";

type Props = {
  open: boolean;
  projects: Project[];
  stages: Stage[];
  workflows: WorkflowSummary[];
  taskTypes: TaskTypeGlobal[];
  taskTypeCategories: TaskTypeCategory[];
  facets: TaskFacets;
  onClose: () => void;
};

export function UpcomingFilterDrawer({
  open,
  projects,
  stages,
  workflows,
  taskTypes,
  taskTypeCategories,
  facets,
  onClose,
}: Props) {
  const api = useUpcomingFiltersContext();
  const checklistGroups: MultiSelectOptionGroup[] = projects
    .map((p) => ({
      label: p.Name,
      options: facets.checklists
        .filter((c) => c.projectId === p.ID)
        .map((c) => ({ key: c.id, label: c.name })),
    }))
    .filter((g) => g.options.length > 0);

  return (
    <FilterDrawerFrame
      open={open}
      onOpenChange={(v) => {
        if (!v) onClose();
      }}
      activeCount={api.activeFilterCount()}
      onReset={api.resetAll}
    >
      <div className="flex flex-col gap-6">
        <div className="flex flex-col gap-3">
          <span className="text-sm text-muted-foreground">Project</span>
          <ProjectSection
            projects={projects}
            selected={api.filters.project}
            onToggle={(k) => api.toggleFilter("project", k)}
            onClear={() => api.clearFilterDim("project")}
          />
          <ChecklistSection
            groups={checklistGroups}
            selected={api.filters.checklist}
            onToggle={(k) => api.toggleFilter("checklist", k)}
            onClear={() => api.clearFilterDim("checklist")}
          />
        </div>

        <TaskFilterSections
          api={api}
          stages={stages}
          workflows={workflows}
          taskTypes={taskTypes}
          taskTypeCategories={taskTypeCategories}
          assignees={facets.assignees}
        />
      </div>

      <Alert className="flex justify-between items-center">
        <div>
          <AlertTitle>Show empty groups</AlertTitle>
          <AlertDescription>
            Reveal groups that currently have no tasks
          </AlertDescription>
        </div>
        <Switch
          checked={api.view.showEmpty}
          onCheckedChange={api.setShowEmpty}
          onClick={(e) => e.stopPropagation()}
        />
      </Alert>
    </FilterDrawerFrame>
  );
}
