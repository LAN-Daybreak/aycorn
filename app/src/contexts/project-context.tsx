/* eslint-disable react-refresh/only-export-components */
import { createContext, useMemo, useState } from "react";
import type {
  ChecklistDetails,
  ChecklistTask,
  Project,
  Stage,
  Workflow,
} from "@/types/types";

export type ProjectContextType = {
  Project: Project;
  SetProject: (project: Project) => void;
  Workflow: Workflow;
  SetWorkflow: (workflow: Workflow) => void;
  Stages: Stage[];
  SetStages: (stages: Stage[]) => void;
  Tasks: ChecklistTask[];
  SetTasks: (tasks: ChecklistTask[]) => void;
  Checklists: ChecklistDetails[];
  SetChecklists: (checklists: ChecklistDetails[]) => void;
};

export const defaultProjectContextValue: ProjectContextType = {
  SetProject: () => {},
  Project: {
    ID: 0,
    Name: "",
    Icon: "folder",
    Color: "gray",
    WorkflowName: "",
    Pinned: false,
    Archived: false,
    Folder: 0,
    Workflow: 0,
    TaskCount: 0,
    DoneTaskCount: 0,
    TimeCreated: "",
    TimeModified: "",
  },
  SetWorkflow: () => {},
  Workflow: {
    ID: 0,
    Name: "",
    Description: "",
    TimeCreated: "",
    TimeModified: "",
  },
  SetStages: () => {},
  Stages: [],
  SetTasks: () => {},
  Tasks: [],
  SetChecklists: () => {},
  Checklists: [],
};

export const ProjectContext = createContext<ProjectContextType>(
  defaultProjectContextValue,
);

export function ProjectProvider({
  defaultState = defaultProjectContextValue.Project,
  children,
}: {
  defaultState?: Project;
  children: React.ReactNode;
}) {
  const [prevDefault, setPrevDefault] = useState(defaultState);
  const [Project, SetProject] = useState<Project>(defaultState);
  if (defaultState !== prevDefault) {
    setPrevDefault(defaultState);
    if (defaultState.ID !== 0 && defaultState !== Project) {
      SetProject(defaultState);
    }
  }
  const [Workflow, SetWorkflow] = useState<Workflow>(
    defaultProjectContextValue.Workflow,
  );
  const [Stages, SetStages] = useState<Stage[]>([]);
  const [Checklists, SetChecklists] = useState<ChecklistDetails[]>([]);
  const [Tasks, SetTasks] = useState<ChecklistTask[]>([]);

  const value = useMemo(
    () => ({
      Project,
      SetProject,
      Workflow,
      SetWorkflow,
      Stages,
      SetStages,
      Tasks,
      SetTasks,
      Checklists,
      SetChecklists,
    }),
    [Project, Workflow, Stages, Tasks, Checklists],
  );

  return (
    <ProjectContext.Provider value={value}>{children}</ProjectContext.Provider>
  );
}
