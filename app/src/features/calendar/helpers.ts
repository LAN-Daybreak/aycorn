import {
  addDays,
  addMonths,
  addWeeks,
  addYears,
  differenceInDays,
  differenceInMinutes,
  eachDayOfInterval,
  endOfMonth,
  format,
  isSameDay,
  isValid,
  parseISO,
  startOfDay,
  startOfMonth,
  subDays,
  subMonths,
  subWeeks,
  subYears,
} from "date-fns";
import type { ICalendarCell, TCalendarView } from "@/features/calendar/interfaces";
import {
  getTaskStartDate,
  getTaskEndDate,
} from "@/features/calendar/interfaces";
import type { ChecklistTask, Task } from "@/types/types";

export const splitCalendarEvents = <T extends Task>(tasks: T[]) => {
  const singleDayEvents: T[] = [];
  const multiDayEvents: T[] = [];
  for (const task of tasks) {
    if (task.TimePlannedStart === null) continue;
    const start = parseISO(task.TimePlannedStart);
    const end = parseISO(task.TimePlannedEnd ?? task.TimePlannedStart);
    (isSameDay(start, end) ? singleDayEvents : multiDayEvents).push(task);
  }
  return { singleDayEvents, multiDayEvents };
};

export function navigateDate(
  date: Date,
  view: TCalendarView,
  direction: "previous" | "next",
): Date {
  const operations: Record<TCalendarView, (d: Date, n: number) => Date> = {
    month: direction === "next" ? addMonths : subMonths,
    week: direction === "next" ? addWeeks : subWeeks,
    day: direction === "next" ? addDays : subDays,
    year: direction === "next" ? addYears : subYears,
    agenda: direction === "next" ? addMonths : subMonths,
  };
  return operations[view](date, 1);
}

export function groupEvents(dayEvents: ChecklistTask[]): ChecklistTask[][] {
  const sortedEvents = dayEvents.sort(
    (a, b) =>
      parseISO(getTaskStartDate(a)).getTime() -
      parseISO(getTaskStartDate(b)).getTime(),
  );
  const groups: ChecklistTask[][] = [];

  for (const event of sortedEvents) {
    const eventStart = parseISO(getTaskStartDate(event));
    let placed = false;

    for (const group of groups) {
      const lastEventEnd = parseISO(getTaskEndDate(group[group.length - 1]));
      if (eventStart >= lastEventEnd) {
        group.push(event);
        placed = true;
        break;
      }
    }

    if (!placed) groups.push([event]);
  }

  return groups;
}

export function getEventBlockStyle(
  event: ChecklistTask,
  day: Date,
  groupIndex: number,
  groupSize: number,
) {
  const startDate = parseISO(getTaskStartDate(event));
  const dayStart = startOfDay(day);
  const eventStart = startDate < dayStart ? dayStart : startDate;
  const startMinutes = differenceInMinutes(eventStart, dayStart);

  const top = (startMinutes / 1440) * 100;
  const width = 100 / groupSize;
  const left = groupIndex * width;

  return { top: `${top}%`, width: `${width}%`, left: `${left}%` };
}

export function getCalendarCells(selectedDate: Date): ICalendarCell[] {
  const year = selectedDate.getFullYear();
  const month = selectedDate.getMonth();

  const daysInMonth = endOfMonth(selectedDate).getDate();
  const firstDayOfMonth = startOfMonth(selectedDate).getDay();
  const daysInPrevMonth = endOfMonth(new Date(year, month - 1)).getDate();
  const totalDays = firstDayOfMonth + daysInMonth;

  const prevMonthCells = Array.from({ length: firstDayOfMonth }, (_, i) => ({
    day: daysInPrevMonth - firstDayOfMonth + i + 1,
    currentMonth: false,
    date: new Date(year, month - 1, daysInPrevMonth - firstDayOfMonth + i + 1),
  }));

  const currentMonthCells = Array.from({ length: daysInMonth }, (_, i) => ({
    day: i + 1,
    currentMonth: true,
    date: new Date(year, month, i + 1),
  }));

  const nextMonthCells = Array.from(
    { length: (7 - (totalDays % 7)) % 7 },
    (_, i) => ({
      day: i + 1,
      currentMonth: false,
      date: new Date(year, month + 1, i + 1),
    }),
  );

  return [...prevMonthCells, ...currentMonthCells, ...nextMonthCells];
}

export function calculateMonthEventPositions(
  multiDayEvents: ChecklistTask[],
  singleDayEvents: ChecklistTask[],
  selectedDate: Date,
): Record<string, number> {
  const monthStart = startOfMonth(selectedDate);
  const monthEnd = endOfMonth(selectedDate);

  const eventPositions: Record<string, number> = {};
  const occupiedPositions: Record<string, boolean[]> = {};

  eachDayOfInterval({ start: monthStart, end: monthEnd }).forEach((day) => {
    occupiedPositions[day.toISOString()] = [false, false, false];
  });

  const sortedEvents = [
    ...multiDayEvents.sort((a, b) => {
      const aDuration = differenceInDays(
        parseISO(getTaskEndDate(a)),
        parseISO(getTaskStartDate(a)),
      );
      const bDuration = differenceInDays(
        parseISO(getTaskEndDate(b)),
        parseISO(getTaskStartDate(b)),
      );
      return (
        bDuration - aDuration ||
        parseISO(getTaskStartDate(a)).getTime() -
          parseISO(getTaskStartDate(b)).getTime()
      );
    }),
    ...singleDayEvents.sort(
      (a, b) =>
        parseISO(getTaskStartDate(a)).getTime() -
        parseISO(getTaskStartDate(b)).getTime(),
    ),
  ];

  sortedEvents.forEach((event) => {
    const eventStart = parseISO(getTaskStartDate(event));
    const eventEnd = parseISO(getTaskEndDate(event));
    const eventDays = eachDayOfInterval({
      start: eventStart < monthStart ? monthStart : eventStart,
      end: eventEnd > monthEnd ? monthEnd : eventEnd,
    });

    let position = -1;
    for (let i = 0; i < 3; i++) {
      if (
        eventDays.every((day) => {
          const dayPositions = occupiedPositions[startOfDay(day).toISOString()];
          return dayPositions && !dayPositions[i];
        })
      ) {
        position = i;
        break;
      }
    }

    if (position !== -1) {
      eventDays.forEach((day) => {
        occupiedPositions[startOfDay(day).toISOString()][position] = true;
      });
      eventPositions[event.ID] = position;
    }
  });

  return eventPositions;
}

export function getMonthCellEvents(
  date: Date,
  events: ChecklistTask[],
  eventPositions: Record<string, number>,
) {
  const dayStart = startOfDay(date);
  return events
    .filter((event) => {
      const eventStart = parseISO(getTaskStartDate(event));
      const eventEnd = parseISO(getTaskEndDate(event));
      return (
        (dayStart >= eventStart && dayStart <= eventEnd) ||
        isSameDay(dayStart, eventStart) ||
        isSameDay(dayStart, eventEnd)
      );
    })
    .map((event) => ({
      ...event,
      position: eventPositions[event.ID] ?? -1,
      isMultiDay: getTaskStartDate(event) !== getTaskEndDate(event),
    }))
    .sort((a, b) => {
      if (a.isMultiDay && !b.isMultiDay) return -1;
      if (!a.isMultiDay && b.isMultiDay) return 1;
      return a.position - b.position;
    });
}

export function formatTime(
  date: Date | string,
  use24HourFormat: boolean,
): string {
  const parsedDate = typeof date === "string" ? parseISO(date) : date;
  if (!isValid(parsedDate)) return "";
  return format(parsedDate, use24HourFormat ? "HH" : "h a");
}
