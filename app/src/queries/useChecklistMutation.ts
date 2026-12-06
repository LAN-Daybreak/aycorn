import { queryClient } from "@/main";
import type { Checklist, ChecklistDetails, ProjectDetails } from "@/types/types";
import { apiJson } from "@/utils/api";
import { useMutation } from "@tanstack/react-query";

const invalidate = (projectId: number) => {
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
    onSuccess: (newChecklist) => {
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
