import {
  type ReactNode,
  useCallback,
  useMemo,
  useState,
} from "react";
import { toast } from "sonner";
import type { Task } from "@/types/types";
import { CalendarProvider } from "@/features/calendar/contexts/calendar-provider";
import { CalendarHostProvider } from "@/features/calendar/contexts/calendar-host-provider";
import { DragDropContext } from "@/features/calendar/contexts/dnd-context";
import {
  useCalendarHost,
  type CalendarHost,
} from "@/features/calendar/contexts/calendar-host-context";
import { useTaskMutation } from "@/queries/useTaskMutation";
import { toApiDate } from "@/utils/date";

const calculateNewDates = (
  event: Task,
  targetDate: Date,
  hour?: number,
  minute?: number,
) => {
  const originalStart = new Date(event.TimePlannedStart ?? event.TimeCreated);
  const originalEnd = new Date(
    event.TimePlannedEnd ?? event.TimePlannedStart ?? event.TimeCreated,
  );
  const duration = originalEnd.getTime() - originalStart.getTime();

  const newStart = new Date(targetDate);
  if (hour !== undefined) {
    newStart.setHours(hour, minute || 0, 0, 0);
  } else {
    newStart.setHours(originalStart.getHours(), originalStart.getMinutes(), 0, 0);
  }

  return {
    originalStart,
    newStart,
    newEnd: new Date(newStart.getTime() + duration),
  };
};

function DndProvider({ children }: { children: ReactNode }) {
  const { projectId } = useCalendarHost();
  const { update } = useTaskMutation(projectId);
  const [draggedEvent, setDraggedEvent] = useState<Task | null>(null);

  const startDrag = useCallback((event: Task) => setDraggedEvent(event), []);
  const endDrag = useCallback(() => setDraggedEvent(null), []);

  const handleEventDrop = useCallback(
    (targetDate: Date, hour?: number, minute?: number) => {
      if (!draggedEvent) return;

      const { originalStart, newStart, newEnd } = calculateNewDates(
        draggedEvent,
        targetDate,
        hour,
        minute,
      );
      endDrag();
      if (originalStart.getTime() === newStart.getTime()) return;

      update.mutate(
        {
          ...draggedEvent,
          TimePlannedStart: toApiDate(newStart),
          TimePlannedEnd: toApiDate(newEnd),
        },
        {
          onSuccess: () => toast.success("Task updated successfully"),
          onError: () => toast.error("Failed to update task"),
        },
      );
    },
    [draggedEvent, endDrag, update],
  );

  const contextValue = useMemo(
    () => ({
      draggedEvent,
      isDragging: draggedEvent !== null,
      startDrag,
      endDrag,
      handleEventDrop,
    }),
    [draggedEvent, startDrag, endDrag, handleEventDrop],
  );

  return (
    <DragDropContext.Provider value={contextValue}>
      {children}
    </DragDropContext.Provider>
  );
}

/** Composes CalendarProvider + CalendarHostProvider + DndProvider without remounting host state. */
export function CalendarWorkspaceProvider({
  children,
  ...host
}: CalendarHost & { children: ReactNode }) {
  return (
    <CalendarProvider>
      <CalendarHostProvider {...host}>
        <DndProvider>{children}</DndProvider>
      </CalendarHostProvider>
    </CalendarProvider>
  );
}
