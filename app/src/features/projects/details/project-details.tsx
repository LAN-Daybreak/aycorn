import {
  lazy,
  Suspense,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react";
import { formatDate } from "date-fns";
import {
  CalendarDaysIcon,
  CalendarIcon,
  FileTextIcon,
  LayoutDashboardIcon,
  Plus,
  Rows3Icon,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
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
import { CalendarWorkspaceProvider } from "@/features/calendar/contexts/calendar-workspace-provider";
import { NewTaskEditorDrawer } from "@/features/task/new-task-editor-drawer";
import { BulkActionsToolbar } from "@/features/task/bulk-actions-toolbar";
import { useDebounce } from "@/hooks/use-debounce";
import { useSharedSelection } from "@/hooks/useSelection";
import { cn } from "@/lib/utils";

const DocumentsView = lazy(() =>
  import("@/features/documents/documents-view").then(({ DocumentsView }) => ({
    default: DocumentsView,
  })),
);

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
  const debouncedSearch = useDebounce(filtersApi.filters.search, 200);
  const isDocumentsView = view === "documents";
  // The calendar views already group by planned date, so the planned filter
  // stays editable in the drawer but is not applied while they are open.
  const plannedFilterApplies = view !== "month" && view !== "week";
  const selection = useSharedSelection();
  const clearSelection = selection.clearSelection;

  useEffect(() => {
    clearSelection();
  }, [isDocumentsView, clearSelection]);

  const handleSelectView = useCallback(
    (nextView: string) => {
      if (nextView === view) return;
      clearSelection();
      setView(nextView);
    },
    [clearSelection, setView, view],
  );

  const selectedTasks = useMemo(
    () =>
      isDocumentsView
        ? []
        : Tasks.filter((t) => selection.selectedIds.has(t.ID.toString())),
    [Tasks, isDocumentsView, selection.selectedIds],
  );
  const { isPending, data, isFetching } = useProjectDetailsQuery(
    projectId,
    { ...filtersApi.filters, search: debouncedSearch },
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
            <Tabs
              value={isDocumentsView ? "" : view}
              onValueChange={handleSelectView}
              className="h-full"
            >
              <div className="flex flex-wrap items-center gap-2">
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

                <button
                  type="button"
                  aria-pressed={isDocumentsView}
                  onClick={() => handleSelectView("documents")}
                  className={cn(
                    "inline-flex h-9 items-center justify-center gap-1.5 rounded-full border px-3.5 text-sm font-medium whitespace-nowrap transition-[color,box-shadow,background-color] focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:border-ring",
                    isDocumentsView
                      ? "border-border bg-background text-foreground shadow-xs dark:border-input dark:bg-input/30"
                      : "border-transparent bg-muted text-muted-foreground hover:text-foreground",
                  )}
                >
                  <FileTextIcon className="size-4 shrink-0" />
                  Documents
                </button>
              </div>

              {isDocumentsView ? (
                <div className="flex-1 min-h-0 overflow-visible pt-2">
                  <Suspense
                    fallback={
                      <Skeleton
                        role="status"
                        aria-label="Loading documents"
                        className="h-48 w-full"
                      />
                    }
                  >
                    <DocumentsView projectId={projectId} />
                  </Suspense>
                </div>
              ) : (
                <>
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
                </>
              )}
            </Tabs>
          </CalendarWorkspaceProvider>
        </div>

        {!isDocumentsView && (
          <BulkActionsToolbar
            selectedTasks={selectedTasks}
            onClear={selection.clearSelection}
            projectId={projectId}
          />
        )}
      </div>
    </ProjectFiltersContext.Provider>
  );
}
