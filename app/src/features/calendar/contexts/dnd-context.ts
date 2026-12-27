import { createContext, useContext } from "react";
import type { Task } from "@/types/types";

type DragDropContextType = {
  draggedEvent: Task | null;
  isDragging: boolean;
  startDrag: (event: Task) => void;
  endDrag: () => void;
  handleEventDrop: (date: Date, hour?: number, minute?: number) => void;
};

export const DragDropContext = createContext<DragDropContextType | undefined>(undefined);

export function useDragDrop() {
  const context = useContext(DragDropContext);
  if (!context) {
    throw new Error("useDragDrop must be used within a DndProvider");
  }
  return context;
}
