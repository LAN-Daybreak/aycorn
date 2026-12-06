import {
  createContext,
  type ReactNode,
  useCallback,
  useContext,
  useMemo,
  useState,
} from "react";
import { toast } from "sonner";
import type { Task } from "@/types/types";
import { CalendarProvider } from "@/features/calendar/contexts/calendar-context";
import {
  CalendarHostProvider,
  useCalendarHost,
  type CalendarHost,
} from "@/features/calendar/contexts/calendar-host-context";
import { useTaskMutation } from "@/queries/useTaskMutation";
import { toApiDate } from "@/utils/date";

interface DragDropContextType {
  draggedEvent: Task | null;
  isDragging: boolean;
  startDrag: (event: Task) => void;
  endDrag: () => void;
  handleEventDrop: (date: Date, hour?: number, minute?: number) => void;
}

const DragDropContext = createContext<DragDropContextType | undefined>(undefined);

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

export function DndProvider({ children }: { children: ReactNode }) {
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

export function useDragDrop() {
  const context = useContext(DragDropContext);
  if (!context) {
    throw new Error("useDragDrop must be used within a DragDropProvider");
  }
  return context;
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
