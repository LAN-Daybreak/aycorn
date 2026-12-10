import type { ChecklistTask, Priority, Stage, StageType } from "@/types/types";

export const LIST_SORT_FIELDS = [
  "status",
  "priority",
  "name",
  "assignee",
  "planned",
  "type",
  "checklist",
] as const;

export type ListSortField = (typeof LIST_SORT_FIELDS)[number];
export type SortDirection = "asc" | "desc";

export type ListSortState = {
  field: ListSortField;
  direction: SortDirection;
} | null;

export const LIST_SORT_LABELS: Record<ListSortField, string> = {
  status: "Status",
  priority: "Priority",
  name: "Title",
  assignee: "Assignee",
  planned: "Planned",
  type: "Type",
  checklist: "Checklist",
};

const PRIORITY_RANK: Record<Priority, number> = {
  Urgent: 0,
  High: 1,
  Medium: 2,
  Low: 3,
};

const STAGE_TYPE_RANK: Record<StageType, number> = {
  open: 0,
  todo: 1,
  doing: 2,
  done: 3,
};

const VALID_FIELDS = new Set<string>(LIST_SORT_FIELDS);

export const normalizeListSort = (raw: unknown): ListSortState => {
  if (!raw || typeof raw !== "object") return null;
  const candidate = raw as { field?: unknown; direction?: unknown };
  if (
    typeof candidate.field === "string" &&
    VALID_FIELDS.has(candidate.field) &&
    (candidate.direction === "asc" || candidate.direction === "desc")
  ) {
    return {
      field: candidate.field as ListSortField,
      direction: candidate.direction,
    };
  }
  return null;
};

/**
 * Cycles column sort: unsorted -> asc -> desc -> unsorted (manual order).
 */
export const cycleListSort = (
  current: ListSortState,
  field: ListSortField,
): ListSortState => {
  if (!current || current.field !== field) {
    return { field, direction: "asc" };
  }
  if (current.direction === "asc") {
    return { field, direction: "desc" };
  }
  return null;
};

/**
 * Selects a field from the sort dropdown: picks it ascending if inactive, or
 * flips direction if already active.
 */
export const selectListSortField = (
  current: ListSortState,
  field: ListSortField,
): ListSortState => {
  if (!current || current.field !== field) {
    return { field, direction: "asc" };
  }
  return {
    field,
    direction: current.direction === "asc" ? "desc" : "asc",
  };
};

const compareNullableText = (
  a: string,
  b: string,
  direction: SortDirection,
): number => {
  const aEmpty = a.trim() === "";
  const bEmpty = b.trim() === "";
  if (aEmpty && bEmpty) return 0;
  if (aEmpty) return 1;
  if (bEmpty) return -1;
  const cmp = a.localeCompare(b, undefined, { sensitivity: "base" });
  return direction === "asc" ? cmp : -cmp;
};

const compareNullableTimestamp = (
  a: string | null,
  b: string | null,
  direction: SortDirection,
): number => {
  if (!a && !b) return 0;
  if (!a) return 1;
  if (!b) return -1;
  const cmp = a.localeCompare(b);
  return direction === "asc" ? cmp : -cmp;
};

const compareTasksByField = (
  a: ChecklistTask,
  b: ChecklistTask,
  sort: NonNullable<ListSortState>,
  stagesById: Map<number, Stage>,
): number => {
  const dir = sort.direction === "asc" ? 1 : -1;

  switch (sort.field) {
    case "status": {
      const stageA = stagesById.get(a.Stage);
      const stageB = stagesById.get(b.Stage);
      const typeRankA = stageA ? STAGE_TYPE_RANK[stageA.Type] : 99;
      const typeRankB = stageB ? STAGE_TYPE_RANK[stageB.Type] : 99;
      if (typeRankA !== typeRankB) return (typeRankA - typeRankB) * dir;
      const posA = stageA?.Position ?? Number.MAX_SAFE_INTEGER;
      const posB = stageB?.Position ?? Number.MAX_SAFE_INTEGER;
      return (posA - posB) * dir;
    }
    case "priority": {
      const rankA = PRIORITY_RANK[a.Priority] ?? 99;
      const rankB = PRIORITY_RANK[b.Priority] ?? 99;
      return (rankA - rankB) * dir;
    }
    case "name":
      return compareNullableText(a.Name, b.Name, sort.direction);
    case "assignee":
      return compareNullableText(
        a.Assignees.join(", "),
        b.Assignees.join(", "),
        sort.direction,
      );
    case "planned": {
      const startCmp = compareNullableTimestamp(
        a.TimePlannedStart,
        b.TimePlannedStart,
        sort.direction,
      );
      if (startCmp !== 0) return startCmp;
      return compareNullableTimestamp(
        a.TimePlannedEnd,
        b.TimePlannedEnd,
        sort.direction,
      );
    }
    case "type":
      return compareNullableText(a.Type.Name, b.Type.Name, sort.direction);
    case "checklist":
      return compareNullableText(
        a.ChecklistName,
        b.ChecklistName,
        sort.direction,
      );
  }
};

export const sortListTasks = (
  tasks: ChecklistTask[],
  sort: ListSortState,
  stagesById: Map<number, Stage>,
): ChecklistTask[] => {
  if (!sort) return tasks;

  const manualIndex = new Map<number, number>(
    tasks.map((task, idx) => [task.ID, idx]),
  );

  return [...tasks].sort((a, b) => {
    const cmp = compareTasksByField(a, b, sort, stagesById);
    if (cmp !== 0) return cmp;
    return (manualIndex.get(a.ID) ?? 0) - (manualIndex.get(b.ID) ?? 0);
  });
};
