import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { BulkResult, ProjectWorkflowSettings } from "@/types/types";
import { apiJson } from "@/utils/api";

// staleTime is opt-in (default 0) so settings views always fetch fresh stage
// counts unless a caller explicitly requests caching (e.g. hover prefetch).
export function useProjectWorkflowSettingsQuery(
  projectId: number,
  { enabled = true, staleTime = 0 }: { enabled?: boolean; staleTime?: number } = {},
) {
  return useQuery<ProjectWorkflowSettings>({
    queryKey: ["projectWorkflowSettings", projectId],
    queryFn: () =>
      apiJson<ProjectWorkflowSettings>(`/api/project/${projectId}/settings/workflow`),
    enabled,
    staleTime,
  });
}

type SwitchWorkflowInput = {
  workflowId: number;
  stageMappings: Record<string, number>;
};

export function useProjectWorkflowMutation(projectId: number) {
  const queryClient = useQueryClient();

  const switchWorkflow = useMutation<BulkResult, Error, SwitchWorkflowInput>({
    mutationFn: (body) =>
      apiJson<BulkResult>(`/api/project/${projectId}/settings/workflow`, {
        method: "PUT",
        body,
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["projectWorkflowSettings", projectId] });
      queryClient.invalidateQueries({ queryKey: ["projectDetails", projectId] });
      queryClient.invalidateQueries({ queryKey: ["pinnedProjects"] });
      queryClient.invalidateQueries({ queryKey: ["allProjects"] });
      queryClient.invalidateQueries({ queryKey: ["allWorkflows"] });
    },
  });

  return { switchWorkflow };
}
