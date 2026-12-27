import { useMemo, type ReactNode } from "react";
import {
  CalendarHostContext,
  type CalendarHost,
} from "@/features/calendar/contexts/calendar-host-context";

export function CalendarHostProvider({
  children,
  projectId,
  renderDayCreate,
  onCreateDrawerOpenChange,
  TaskScope,
}: CalendarHost & { children: ReactNode }) {
  const host = useMemo(
    () => ({ projectId, renderDayCreate, onCreateDrawerOpenChange, TaskScope }),
    [projectId, renderDayCreate, onCreateDrawerOpenChange, TaskScope],
  );
  return (
    <CalendarHostContext.Provider value={host}>
      {children}
    </CalendarHostContext.Provider>
  );
}
