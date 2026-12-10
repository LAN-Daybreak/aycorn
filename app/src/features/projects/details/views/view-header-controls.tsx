import { LandPlot } from "lucide-react";
import { Button } from "@/components/ui/button";
import { TaskProvider } from "@/contexts/task-context";
import ChecklistsSideDrawer from "@/features/checklists/sidedrawer/checklists-side-drawer";
import { NewTaskEditorDrawer } from "@/features/task/new-task-editor-drawer";
import { ProjectFiltersDrawer } from "@/features/projects/details/filters/project-filters-drawer";
import { TaskSearch } from "@/features/projects/details/filters/task-search";

export function ViewHeaderControls({
  setTaskDrawerOpen,
  leadingControls,
  children,
}: {
  setTaskDrawerOpen: (open: boolean) => void;
  leadingControls?: React.ReactNode;
  children?: React.ReactNode;
}) {
  return (
    <div className="flex gap-2 flex-col sm:flex-row">
      <div className="flex gap-2 flex-1">
        <TaskSearch />
        <ProjectFiltersDrawer />
        {leadingControls}
      </div>
      <div className="flex gap-2 justify-between sm:justify-start">
        <ChecklistsSideDrawer>
          <Button variant="outline">
            <LandPlot />
            Checklists
          </Button>
        </ChecklistsSideDrawer>
        <TaskProvider>
          <NewTaskEditorDrawer setTaskDrawerOpen={setTaskDrawerOpen} />
        </TaskProvider>
        {children}
      </div>
    </div>
  );
}
