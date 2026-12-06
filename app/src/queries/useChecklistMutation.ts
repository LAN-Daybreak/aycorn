import { queryClient } from "@/main";
import {
  AUTH_ME_QUERY_KEY,
  getAuthEpoch,
  isAuthSessionCurrent,
} from "@/features/auth/auth-session";
import type { Checklist, ChecklistDetails, ProjectDetails } from "@/types/types";
import { apiJson } from "@/utils/api";
import { useMutation } from "@tanstack/react-query";

const invalidate = (projectId: number) => {
  if (queryClient.getQueryData(AUTH_ME_QUERY_KEY) === null) {
    return;
  }
  queryClient.invalidateQueries({ queryKey: ["projectDetails", projectId] });
};

export function useChecklistMutation(projectId: number) {
  const update = useMutation({
    mutationFn: (checklist: Checklist) => apiJson("/api/checklist", { method: "PUT", body: checklist }),
    onSuccess: () => invalidate(projectId),
  });

  const create = useMutation({
    mutationFn: (name: string = "") =>
      apiJson<Checklist>(`/api/checklist/${projectId}`, { method: "POST", body: { Name: name } }),
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    onSuccess: (newChecklist: Checklist, _name, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      // Prefix match: project details are cached per filter combination.
      queryClient.setQueriesData<ProjectDetails>({ queryKey: ["projectDetails", projectId] }, (old) => {
        if (!old) return old;
        const details: ChecklistDetails = {
          ...newChecklist,
          TotalCount: 0,
          DoneCount: 0,
          Status: "unused",
          StageCounts: [],
        };
        return { ...old, Checklists: [...old.Checklists, details] };
      });
      invalidate(projectId);
    },
  });

  const deleteChecklist = useMutation({
    mutationFn: ({ id, transferChecklistId }: { id: number; transferChecklistId: number }) =>
      apiJson(`/api/checklist/${id}`, { method: "DELETE", body: { transferChecklistId } }),
    onSuccess: () => invalidate(projectId),
  });

  return { update, create, deleteChecklist };
}
