import { ViewHeaderControls } from "@/features/projects/details/views/view-header-controls";
import { DateNavigator } from "@/features/calendar/header/date-navigator";
import type { TCalendarView } from "@/features/calendar/interfaces";

export function CalendarViewHeader({
  setTaskDrawerOpen,
  view,
}: {
  setTaskDrawerOpen: (open: boolean) => void;
  view: TCalendarView;
}) {
  return (
    <div className="flex flex-col gap-4">
      <ViewHeaderControls setTaskDrawerOpen={setTaskDrawerOpen} />
      <DateNavigator view={view} />
    </div>
  );
}
