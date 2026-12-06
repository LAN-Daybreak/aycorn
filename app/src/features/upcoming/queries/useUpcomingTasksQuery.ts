import type { TaskWithProject } from "@/types/types";
import { useQuery } from "@tanstack/react-query";
import type { TaskFilterState } from "@/features/task-filters/task-filters";
import { appendTaskFilterParams } from "@/features/task-filters/date-params";
import { apiArray } from "@/utils/api";

export function useUpcomingTasksQuery(filters: TaskFilterState) {
  // Search is filtered client-side on /upcoming, so omit it from the query key and URL.
  const backendFilters: Omit<TaskFilterState, "search"> = {
    project: filters.project,
    checklist: filters.checklist,
    type: filters.type,
    stage: filters.stage,
    priority: filters.priority,
    assignee: filters.assignee,
    dates: filters.dates,
  };
  return useQuery<TaskWithProject[]>({
    queryKey: ["upcomingTasks", backendFilters],
    queryFn: () => {
      const url = new URL("/api/tasks", window.location.origin);
      appendTaskFilterParams(url, backendFilters, { includeProject: true });
      return apiArray<TaskWithProject>(url.toString());
    },
  });
}
