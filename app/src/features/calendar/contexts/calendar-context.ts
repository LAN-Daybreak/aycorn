import { createContext, useContext } from "react";

export type CalendarContextValue = {
  selectedDate: Date;
  setSelectedDate: (date: Date | undefined) => void;
  badgeVariant: "dot" | "colored";
  setBadgeVariant: (variant: "dot" | "colored") => void;
  use24HourFormat: boolean;
  toggleTimeFormat: () => void;
};

export const CalendarContext = createContext<CalendarContextValue | null>(null);

export function useCalendar(): CalendarContextValue {
  const context = useContext(CalendarContext);
  if (!context) {
    throw new Error("useCalendar must be used within a CalendarProvider.");
  }
  return context;
}
