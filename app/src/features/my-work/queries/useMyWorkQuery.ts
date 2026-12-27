import { useQuery } from "@tanstack/react-query";
import type { WorkItem } from "@/features/my-work/work-queue";
import { apiArray } from "@/utils/api";

export function useMyWorkQuery(assignee?: string) {
  return useQuery({
    queryKey: ["myWork", assignee],
    queryFn: ({ signal }) => {
      const params = assignee ? "?" + new URLSearchParams({ assignee }) : "";
      return apiArray<WorkItem>(`/api/tasks/my-work${params}`, { signal });
    },
    // This read-only view spans tasks, projects, stages and links. Drop the
    // snapshot on exit so navigating back from any editor reads fresh data.
    gcTime: 0,
  });
}
