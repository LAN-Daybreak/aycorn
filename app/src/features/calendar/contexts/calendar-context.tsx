import type React from "react";
import { createContext, useCallback, useContext, useMemo, useState } from "react";
import { useLocalStorage } from "@/hooks/useLocalStorage";

interface ICalendarContext {
  selectedDate: Date;
  setSelectedDate: (date: Date | undefined) => void;
  badgeVariant: "dot" | "colored";
  setBadgeVariant: (variant: "dot" | "colored") => void;
  use24HourFormat: boolean;
  toggleTimeFormat: () => void;
}

interface CalendarSettings {
  badgeVariant: "dot" | "colored";
  use24HourFormat: boolean;
}

const DEFAULT_SETTINGS: CalendarSettings = {
  badgeVariant: "colored",
  use24HourFormat: true,
};

const CalendarContext = createContext<ICalendarContext | null>(null);

export function CalendarProvider({
  children,
  badge = "colored",
}: {
  children: React.ReactNode;
  badge?: "dot" | "colored";
}) {
  const [settings, setSettings] = useLocalStorage<CalendarSettings>(
    "calendar-settings",
    { ...DEFAULT_SETTINGS, badgeVariant: badge },
  );
  const [selectedDate, setSelectedDateState] = useState(() => new Date());

  const setBadgeVariant = useCallback(
    (badgeVariant: "dot" | "colored") =>
      setSettings((prev) => ({ ...prev, badgeVariant })),
    [setSettings],
  );

  const toggleTimeFormat = useCallback(
    () => setSettings((prev) => ({ ...prev, use24HourFormat: !prev.use24HourFormat })),
    [setSettings],
  );

  const setSelectedDate = useCallback((date: Date | undefined) => {
    if (date) setSelectedDateState(date);
  }, []);

  const value = useMemo<ICalendarContext>(
    () => ({
      selectedDate,
      setSelectedDate,
      badgeVariant: settings.badgeVariant ?? DEFAULT_SETTINGS.badgeVariant,
      setBadgeVariant,
      use24HourFormat: settings.use24HourFormat ?? DEFAULT_SETTINGS.use24HourFormat,
      toggleTimeFormat,
    }),
    [selectedDate, setSelectedDate, settings.badgeVariant, settings.use24HourFormat, setBadgeVariant, toggleTimeFormat],
  );

  return <CalendarContext.Provider value={value}>{children}</CalendarContext.Provider>;
}

export function useCalendar(): ICalendarContext {
  const context = useContext(CalendarContext);
  if (!context) {
    throw new Error("useCalendar must be used within a CalendarProvider.");
  }
  return context;
}
