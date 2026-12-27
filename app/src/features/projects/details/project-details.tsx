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
  GitPullRequestIcon,
  LayoutDashboardIcon,
  Plus,
  Rows3Icon,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { ProjectContext } from "@/contexts/project-context";
import { TaskProvider } from "@/contexts/task-context";
import type { ProjectDetails as ProjectData } from "@/types/types";
import {
  ProjectFiltersContext,
  type ProjectFiltersAPI,
} from "@/features/projects/details/filters/project-filters-context";
import { ProjectContentHeader } from "@/features/projects/details/project-details-content-header";
import { ListView } from "@/features/projects/details/views/listView/list-view";
import { KanbanView } from "@/features/projects/details/views/kanbanView/kanban-view";
import { MonthView } from "@/features/projects/details/views/calendarViews/month-view";
import { WeekView } from "@/features/projects/details/views/calendarViews/week-view";
import { CalendarWorkspaceProvider } from "@/features/calendar/contexts/calendar-workspace-provider";
import { NewTaskEditorDrawer } from "@/features/task/new-task-editor-drawer";
import { BulkActionsToolbar } from "@/features/task/bulk-actions-toolbar";
import { useSharedSelection } from "@/hooks/useSelection";
import { cn } from "@/lib/utils";

const DocumentsView = lazy(() =>
  import("@/features/documents/documents-view").then(({ DocumentsView }) => ({
    default: DocumentsView,
  })),
);
const ReviewsView = lazy(() => import("@/features/reviews/reviews-view"));
const projectTools = [
  { value: "documents", label: "Documents", Icon: FileTextIcon },
  { value: "github", label: "GitHub Reviews", Icon: GitPullRequestIcon },
];

export function ProjectDetails({
  view,
  setView,
  projectId,
  filtersApi,
  data,
  isFetching,
}: {
  view: string;
  setView: (view: string) => void;
  projectId: number;
  filtersApi: ProjectFiltersAPI;
  data: ProjectData;
  isFetching: boolean;
}) {
  const [newTaskOpen, setNewTaskOpen] = useState(false);
  const { SetWorkflow, SetStages, SetChecklists, SetTasks, Tasks } =
    useContext(ProjectContext);
  const isTool = projectTools.some((tool) => tool.value === view);
  const selection = useSharedSelection();
  const clearSelection = selection.clearSelection;

  useEffect(() => {
    clearSelection();
  }, [isTool, clearSelection]);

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
      isTool
        ? []
        : Tasks.filter((t) => selection.selectedIds.has(t.ID.toString())),
    [Tasks, isTool, selection.selectedIds],
  );

  // Keep a newly-created task's drawer mounted during list invalidation.
  useEffect(() => {
    if (newTaskOpen || isFetching) return;
    SetTasks(data.Tasks);
    SetChecklists(data.Checklists);
    SetWorkflow(data.Workflow);
    SetStages(data.Stages);
  }, [
    data,
    isFetching,
    newTaskOpen,
    SetTasks,
    SetChecklists,
    SetWorkflow,
    SetStages,
  ]);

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
    <ProjectFiltersContext.Provider value={filtersApi}>
      <div className="flex flex-col gap-4 grow min-h-0 overflow-visible">
        <ProjectContentHeader />

        <div className="flex grow flex-col gap-4 overflow-visible min-h-0">
          <CalendarWorkspaceProvider
            projectId={projectId}
            renderDayCreate={renderDayCreate}
          >
            <Tabs
              value={isTool ? "" : view}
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

                {projectTools.map(({ value, label, Icon }) => (
                  <button
                    key={value}
                    type="button"
                    aria-pressed={view === value}
                    onClick={() => handleSelectView(value)}
                    className={cn(
                      "inline-flex h-9 items-center justify-center gap-1.5 rounded-full border px-3.5 text-sm font-medium whitespace-nowrap transition-[color,box-shadow,background-color] focus-visible:outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:border-ring",
                      view === value
                        ? "border-border bg-background text-foreground shadow-xs dark:border-input dark:bg-input/30"
                        : "border-transparent bg-muted text-muted-foreground hover:text-foreground",
                    )}
                  >
                    <Icon className="size-4 shrink-0" />
                    {label}
                  </button>
                ))}
              </div>

              {view === "github" ? (
                <div
                  data-no-drag-select
                  className="min-h-0 flex-1 overflow-y-auto pt-2"
                >
                  <Suspense
                    fallback={<p role="status">Loading GitHub reviews…</p>}
                  >
                    <ReviewsView projectId={projectId} />
                  </Suspense>
                </div>
              ) : view === "documents" ? (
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

        {!isTool && (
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
