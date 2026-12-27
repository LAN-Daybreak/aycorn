import { useCallback, useMemo, useState, type ReactNode } from "react";
import {
  CalendarContext,
  type CalendarContextValue,
} from "@/features/calendar/contexts/calendar-context";
import { useLocalStorage } from "@/hooks/useLocalStorage";

type CalendarSettings = {
  badgeVariant: "dot" | "colored";
  use24HourFormat: boolean;
};

const DEFAULT_SETTINGS: CalendarSettings = {
  badgeVariant: "colored",
  use24HourFormat: true,
};

export function CalendarProvider({
  children,
  badge = "colored",
}: {
  children: ReactNode;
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

  const value = useMemo<CalendarContextValue>(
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
