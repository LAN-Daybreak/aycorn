import type { TaskFacets } from "@/types/types";
import { apiJson } from "@/utils/api";
import { useQuery } from "@tanstack/react-query";

export function useTaskFacetsQuery(projectId?: number) {
  return useQuery<TaskFacets>({
    queryKey: ["taskFacets", projectId ?? null],
    queryFn: () =>
      apiJson<TaskFacets>(projectId ? `/api/tasks/facets?project=${projectId}` : "/api/tasks/facets"),
  });
}
