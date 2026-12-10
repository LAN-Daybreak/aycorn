/* eslint-disable react-refresh/only-export-components */
import { createContext, useState } from "react";
import type { ChecklistTask } from "@/types/types";
import { toApiDate } from "@/utils/date";

export type TaskContextType = {
  state: ChecklistTask;
  setState: (task: ChecklistTask) => void;
};

export const defaultTaskContextValue: TaskContextType = {
  state: {
    ID: 0,
    Name: "",
    Body: [],
    Checklist: 0,
    ChecklistName: "",
    TimeCompleted: null,
    TimeCreated: toApiDate(new Date()),
    TimeModified: toApiDate(new Date()),
    TimePlannedStart: null,
    TimePlannedEnd: null,
    HasTimePlannedStart: false,
    HasTimePlannedEnd: false,
    Assignees: [],
    Priority: "Medium",
    Type: {
      ID: 0,
      Name: "",
      Description: "",
      Icon: "square-check",
      Color: "gray",
      IsDefault: false,
      Category: 0,
    },
    Stage: 0,
  },
  setState: () => {},
};

export const TaskContext = createContext<TaskContextType>(
  defaultTaskContextValue,
);

export function TaskProvider({
  defaultState = defaultTaskContextValue.state,
  children,
}: {
  defaultState?: ChecklistTask;
  children: React.ReactNode;
}) {
  const [state, setState] = useState<ChecklistTask>(defaultState);

  return (
    <TaskContext.Provider value={{ state, setState }}>
      {children}
    </TaskContext.Provider>
  );
}
