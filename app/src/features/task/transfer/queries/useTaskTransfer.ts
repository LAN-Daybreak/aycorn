import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type {
  BulkDuplicateResult,
  BulkResult,
  ChecklistDetails,
} from "@/types/types";
import { apiArray, apiJson } from "@/utils/api";

export function useProjectChecklistsQuery(
  projectId: number,
  { enabled = true }: { enabled?: boolean } = {},
) {
  return useQuery<ChecklistDetails[]>({
    queryKey: ["projectChecklists", projectId],
    queryFn: () =>
      apiArray<ChecklistDetails>(`/api/project/checklist/${projectId}`),
    enabled: enabled && projectId !== 0,
  });
}

type MoveTasksInput = {
  ids: number[];
  checklist: number;
  stage?: number;
};

type CopyTasksInput = {
  ids: number[];
  checklist?: number;
  stage?: number;
  copyRelationships: boolean;
};

export function useTaskTransferMutation() {
  const queryClient = useQueryClient();

  const invalidate = (ids: number[]) => {
    queryClient.invalidateQueries({ queryKey: ["projectDetails"] });
    queryClient.invalidateQueries({ queryKey: ["projectTaskTypes"] });
    queryClient.invalidateQueries({ queryKey: ["upcomingTasks"] });
    queryClient.invalidateQueries({ queryKey: ["taskFacets"] });
    queryClient.invalidateQueries({ queryKey: ["projectChecklists"] });
    queryClient.invalidateQueries({ queryKey: ["allTasksForRelationship"] });
    queryClient.invalidateQueries({ queryKey: ["documents"] });
    queryClient.invalidateQueries({ queryKey: ["document"] });
    queryClient.invalidateQueries({ queryKey: ["taskDocuments"] });
    for (const id of ids) {
      queryClient.invalidateQueries({ queryKey: ["task", id] });
      queryClient.invalidateQueries({ queryKey: ["taskRelationships", id] });
    }
  };

  const moveTasks = useMutation({
    mutationFn: (input: MoveTasksInput) =>
      apiJson<BulkResult>("/api/task/bulk/move", {
        method: "POST",
        body: input,
        errorMessage: "Failed to move tasks",
      }),
    onSuccess: (_result, { ids }) => invalidate(ids),
  });

  const copyTasks = useMutation({
    mutationFn: (input: CopyTasksInput) =>
      apiJson<BulkDuplicateResult>("/api/task/bulk/copy", {
        method: "POST",
        body: input,
        errorMessage: "Failed to copy tasks",
      }),
    onSuccess: (_result, { ids }) => invalidate(ids),
  });

  return { moveTasks, copyTasks };
}
