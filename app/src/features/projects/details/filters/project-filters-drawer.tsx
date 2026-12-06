import { useContext } from "react";
import { FilterIcon } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ProjectContext } from "@/contexts/project-context";
import { FilterDrawerFrame } from "@/features/task-filters/filter-drawer-frame";
import { ChecklistSection } from "@/features/task-filters/sections/checklist-section";
import { TaskFilterSections } from "@/features/task-filters/task-filter-sections";
import { useTaskFacetsQuery } from "@/features/task-filters/queries/useTaskFacetsQuery";
import { useProjectTaskTypesQuery } from "@/features/task-types/queries/useTaskTypes";
import { useTaskTypeCategoriesQuery } from "@/features/task-types/queries/useTaskTypes";
import { useProjectFiltersContext } from "@/features/projects/details/filters/project-filters-context";

/**
 * The project page's filter drawer. Same sections as the upcoming page minus
 * the project picker — this drawer is already scoped to one project.
 */
export function ProjectFiltersDrawer() {
  const { Project, Stages } = useContext(ProjectContext);
  const api = useProjectFiltersContext();

  const { data: facets = { assignees: [], checklists: [] } } =
    useTaskFacetsQuery(Project.ID);
  const { data: taskTypes = [] } = useProjectTaskTypesQuery(Project.ID);
  const { data: taskTypeCategories = [] } = useTaskTypeCategoriesQuery();

  // A planned filter set while a calendar view is open isn't sent, so it
  // shouldn't be counted either.
  const activeCount = api.activeFilterCount(
    api.plannedFilterApplies ? undefined : { ignoreDateModes: ["plannedMode"] },
  );

  return (
    <FilterDrawerFrame
      trigger={
        <Button
          size="icon"
          variant="outline"
          aria-label="Filters"
          className="relative"
        >
          <FilterIcon />
          {activeCount > 0 && (
            <Badge
              variant="secondary"
              className="absolute -top-1.5 -right-1.5 size-5 justify-center rounded-full p-0 text-xs tabular-nums"
            >
              {activeCount}
            </Badge>
          )}
        </Button>
      }
      activeCount={activeCount}
      onReset={api.resetAll}
    >
      <div className="flex flex-col gap-6">
        <div className="flex flex-col gap-3">
          <ChecklistSection
            options={facets.checklists.map((c) => ({ key: c.id, label: c.name }))}
            selected={api.filters.checklist}
            onToggle={(k) => api.toggleFilter("checklist", k)}
            onClear={() => api.clearFilterDim("checklist")}
          />
        </div>
        <TaskFilterSections
          api={api}
          stages={Stages}
          taskTypes={taskTypes}
          taskTypeCategories={taskTypeCategories}
          assignees={facets.assignees}
        />
      </div>
    </FilterDrawerFrame>
  );
}
