import type { DateFilterMode, TaskFilterState } from "@/features/task-filters/task-filters";
import { parseApiDate, toApiDate, toApiDayEnd } from "@/utils/date";

const setRangeStart = (url: URL, key: string, value: string | undefined) => {
  if (value) url.searchParams.set(key, toApiDate(parseApiDate(value)));
};

// Date-only bounds include the full end day (23:59:59.999) so tasks planned or
// completed later on the selected end date still match; explicit times stay exact.
const setRangeEnd = (
  url: URL,
  key: string,
  value: string | undefined,
  hasTime: boolean | undefined,
) => {
  if (!value) return;
  const date = parseApiDate(value);
  url.searchParams.set(key, hasTime ? toApiDate(date) : toApiDayEnd(date));
};

const setPresence = (url: URL, key: string, mode: DateFilterMode | undefined) => {
  const resolved = mode ?? "all";
  if (resolved === "all") return false;
  url.searchParams.set(key, resolved === "none" ? "none" : "any");
  return resolved === "with";
};

export const appendTaskFilterParams = (
  url: URL,
  filters: Omit<TaskFilterState, "search"> & { search?: string },
  options?: { includeSearch?: boolean; includeProject?: boolean; plannedFilterApplies?: boolean },
) => {
  const { includeSearch = false, includeProject = false, plannedFilterApplies = true } = options ?? {};
  if (includeSearch && filters.search !== undefined) {
    url.searchParams.set("search", filters.search);
  }
  if (includeProject) {
    filters.project.forEach((id) => url.searchParams.append("project", String(id)));
  }
  filters.checklist.forEach((id) => url.searchParams.append("checklist", String(id)));
  filters.type.forEach((id) => url.searchParams.append("typeId", String(id)));
  filters.stage.forEach((id) => url.searchParams.append("stage", String(id)));
  filters.priority.forEach((p) => url.searchParams.append("priority", p));
  filters.assignee.forEach((a) => url.searchParams.append("assignee", a));

  const {
    plannedMode,
    completedMode,
    plannedFrom,
    plannedTo,
    plannedToHasTime,
    completedFrom,
    completedTo,
    completedToHasTime,
  } = filters.dates ?? {};

  if (plannedFilterApplies && setPresence(url, "plannedPresence", plannedMode)) {
    setRangeStart(url, "plannedFrom", plannedFrom);
    setRangeEnd(url, "plannedTo", plannedTo, plannedToHasTime);
  }
  if (setPresence(url, "completedPresence", completedMode)) {
    setRangeStart(url, "completedFrom", completedFrom);
    setRangeEnd(url, "completedTo", completedTo, completedToHasTime);
  }
};
