import { STAGE_COLORS, type StageColor } from "@/features/stage/stage-palette";
import type { Task } from "@/types/types";

export type TCalendarView = "day" | "week" | "month" | "year" | "agenda";
export type TEventColor = StageColor;

export interface ICalendarCell {
  day: number;
  currentMonth: boolean;
  date: Date;
}

const VALID_COLORS = new Set<string>(STAGE_COLORS);

export const getTaskColor = (task: Task): TEventColor => {
  const color = task.Type?.Color;
  return (VALID_COLORS.has(color) ? color : "gray") as TEventColor;
};

export const getTaskStartDate = (task: Task): string =>
  task.TimePlannedStart ?? task.TimeCreated;

export const getTaskEndDate = (task: Task): string =>
  task.TimePlannedEnd ?? task.TimePlannedStart ?? task.TimeCreated;
