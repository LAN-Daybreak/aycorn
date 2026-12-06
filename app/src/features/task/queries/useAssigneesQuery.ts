import { useQuery } from "@tanstack/react-query";

export const ASSIGNEES_QUERY_KEY = ["assignees"] as const;

type AssigneesResponse = {
  assignees: string[];
};

/**
 * Global assignee suggestions: the case-insensitively deduplicated union of
 * all user account names and distinct non-empty task assignees. Used by the
 * assignee picker; filter drawers intentionally keep using `useTaskFacetsQuery`.
 */
export function useAssigneesQuery() {
  return useQuery<string[]>({
    queryKey: ASSIGNEES_QUERY_KEY,
    queryFn: async () => {
      const res = await fetch("/api/assignees", {
        credentials: "same-origin",
      });
      if (!res.ok) {
        throw new Error((await res.text()) || "Failed to load assignees");
      }
      const data = (await res.json()) as AssigneesResponse;
      return data.assignees ?? [];
    },
  });
}
