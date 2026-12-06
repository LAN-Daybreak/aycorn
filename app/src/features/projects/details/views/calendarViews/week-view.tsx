import { Suspense, useContext, useMemo } from "react";
import { CalendarWeekView } from "@/features/calendar/views/weekView/calendar-week-view";
import { splitCalendarEvents } from "@/features/calendar/helpers";
import { CalendarViewHeader } from "./calendar-views-header";
import { WeekViewSkeleton } from "@/features/calendar/skeletons/week-view-skeleton";
import { ProjectContext } from "@/contexts/project-context";

export function WeekView({
  setTaskDrawerOpen,
}: {
  setTaskDrawerOpen: (open: boolean) => void;
}) {
  const { Tasks } = useContext(ProjectContext);
  const { singleDayEvents, multiDayEvents } = useMemo(
    () => splitCalendarEvents(Tasks),
    [Tasks],
  );

  return (
    <div className="flex flex-col gap-2">
      <CalendarViewHeader setTaskDrawerOpen={setTaskDrawerOpen} view="week" />

      <div className="div flex gap-2 w-full h-full">
        <Suspense fallback={<WeekViewSkeleton />}>
          <CalendarWeekView
            singleDayEvents={singleDayEvents}
            multiDayEvents={multiDayEvents}
          />
        </Suspense>
      </div>
    </div>
  );
}
