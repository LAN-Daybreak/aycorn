import { useCallback, useContext, useEffect, useMemo, useState } from "react";
import { formatDate } from "date-fns";
import {
  CalendarDaysIcon,
  CalendarIcon,
  LayoutDashboardIcon,
  Plus,
  Rows3Icon,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ProjectContext } from "@/contexts/project-context";
import { TaskProvider } from "@/contexts/task-context";
import { useTaskFilters } from "@/features/task-filters/hooks/useTaskFilters";
import { useProjectDetailsQuery } from "@/features/projects/queries/useProjects";
import { ProjectFiltersContext } from "@/features/projects/details/filters/project-filters-context";
import { ProjectContentHeader } from "@/features/projects/details/project-details-content-header";
import { ListView } from "@/features/projects/details/views/listView/list-view";
import { KanbanView } from "@/features/projects/details/views/kanbanView/kanban-view";
import { MonthView } from "@/features/projects/details/views/calendarViews/month-view";
import { WeekView } from "@/features/projects/details/views/calendarViews/week-view";
import { CalendarWorkspaceProvider } from "@/features/calendar/contexts/dnd-context";
import { NewTaskEditorDrawer } from "@/features/task/new-task-editor-drawer";
import { BulkActionsToolbar } from "@/features/task/bulk-actions-toolbar";
import { useSharedSelection } from "@/hooks/useSelection";

export function ProjectDetails({
  view,
  setView,
  projectId,
}: {
  view: string;
  setView: (view: string) => void;
  projectId: number;
}) {
  const [newTaskOpen, setNewTaskOpen] = useState(false);
  const { SetProject, SetWorkflow, SetStages, SetChecklists, SetTasks, Tasks } =
    useContext(ProjectContext);
  const filtersApi = useTaskFilters(`project.${projectId}`);
  // The calendar views already group by planned date, so the planned filter
  // stays editable in the drawer but is not applied while they are open.
  const plannedFilterApplies = view !== "month" && view !== "week";
  const selection = useSharedSelection();
  const selectedTasks = useMemo(
    () => Tasks.filter((t) => selection.selectedIds.has(t.ID.toString())),
    [Tasks, selection.selectedIds],
  );
  const { isPending, data, isFetching } = useProjectDetailsQuery(
    projectId,
    filtersApi.filters,
    !newTaskOpen,
    plannedFilterApplies,
  );

  useEffect(() => {
    if (data && !isPending && !isFetching) {
      SetTasks(data.Tasks);
      SetChecklists(data.Checklists);
      SetProject(data.Project);
      SetWorkflow(data.Workflow);
      SetStages(data.Stages);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data, isFetching, isPending, projectId]);

  const renderDayCreate = useCallback(
    (date: Date) => (
      <TaskProvider>
        <NewTaskEditorDrawer date={date} setTaskDrawerOpen={setNewTaskOpen}>
          <Button
            variant="ghost"
            className="border h-6 w-6 opacity-0 group-hover:opacity-100 focus-visible:opacity-100 transition-opacity duration-200 rounded-lg"
            size="icon-sm"
            aria-label={`Add task on ${formatDate(date, "MMMM d, yyyy")}`}
          >
            <Plus className="size-4" />
          </Button>
        </NewTaskEditorDrawer>
      </TaskProvider>
    ),
    [],
  );

  return (
    <ProjectFiltersContext.Provider
      value={{ ...filtersApi, plannedFilterApplies }}
    >
      <div className="flex flex-col gap-4 grow min-h-0 overflow-visible">
        <ProjectContentHeader />

        <div className="flex grow flex-col gap-4 overflow-visible min-h-0">
          <CalendarWorkspaceProvider
            projectId={projectId}
            renderDayCreate={renderDayCreate}
          >
            <Tabs value={view} onValueChange={setView} className="h-full">
              <TabsList>
                <TabsTrigger value="list">
                  <Rows3Icon />
                  List
                </TabsTrigger>
                <TabsTrigger value="kanban">
                  <LayoutDashboardIcon />
                  Kanban
                </TabsTrigger>
                <TabsTrigger value="month">
                  <CalendarDaysIcon />
                  Month
                </TabsTrigger>
                <TabsTrigger value="week">
                  <CalendarIcon />
                  Week
                </TabsTrigger>
              </TabsList>

              <TabsContent
                value="list"
                className="h-full overflow-visible min-h-0"
              >
                <ListView setTaskDrawerOpen={setNewTaskOpen} />
              </TabsContent>
              <TabsContent
                value="kanban"
                className="h-full overflow-visible min-h-0"
              >
                <KanbanView setTaskDrawerOpen={setNewTaskOpen} />
              </TabsContent>
              <TabsContent
                value="month"
                className="h-full overflow-visible min-h-0"
              >
                <MonthView setTaskDrawerOpen={setNewTaskOpen} />
              </TabsContent>
              <TabsContent
                value="week"
                className="h-full overflow-visible min-h-0"
              >
                <WeekView setTaskDrawerOpen={setNewTaskOpen} />
              </TabsContent>
            </Tabs>
          </CalendarWorkspaceProvider>
        </div>

        <BulkActionsToolbar
          selectedTasks={selectedTasks}
          onClear={selection.clearSelection}
          projectId={projectId}
        />
      </div>
    </ProjectFiltersContext.Provider>
  );
}
