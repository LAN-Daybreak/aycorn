import { useContext } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { ProjectContext } from "@/contexts/project-context";
import { TaskContext } from "@/contexts/task-context";
import type {
  BulkResult,
  TaskRelationship,
  TaskRelationshipsResult,
  TaskRelationshipType,
  TaskWithProject,
} from "@/types/types";
import { apiArray, apiJson, apiVoid } from "@/utils/api";

export type RelationshipBehaviorFilter = "all" | "blocking" | "subtask" | "link";

export function useAllTasksForRelationshipQuery(enabled: boolean) {
  return useQuery<TaskWithProject[]>({
    queryKey: ["allTasksForRelationship"],
    queryFn: () => apiArray<TaskWithProject>("/api/tasks"),
    enabled,
  });
}

export function useTaskRelationshipTypesQuery(
  search = "",
  behavior: RelationshipBehaviorFilter = "all",
) {
  return useQuery<TaskRelationshipType[]>({
    queryKey: ["taskRelationshipTypes", search, behavior],
    queryFn: () => {
      const params = new URLSearchParams();
      if (search) params.set("search", search);
      if (behavior !== "all") params.set("behavior", behavior);
      const qs = params.toString();
      return apiArray<TaskRelationshipType>(
        qs ? `/api/task-relationship-type?${qs}` : "/api/task-relationship-type",
      );
    },
  });
}

export function useTaskRelationshipsQuery(taskId: number) {
  return useQuery({
    queryKey: ["taskRelationships", taskId],
    queryFn: () =>
      apiJson<TaskRelationshipsResult>(`/api/task/relationships/${taskId}`),
    enabled: taskId !== 0,
    select: (result): TaskRelationship[] => result.Relationships,
  });
}

export function useSubtaskProgress(
  taskId: number,
): { done: number; total: number } | null {
  const summary = useContext(ProjectContext).TaskLinks.get(taskId);
  return summary?.total ? summary : null;
}

export function useUnresolvedBlockerCount(taskId: number) {
  return useContext(ProjectContext).TaskLinks.get(taskId)?.blockers ?? 0;
}

const useInvalidateRelationships = () => {
  const queryClient = useQueryClient();
  return (taskIds: number[]) => {
    queryClient.invalidateQueries({ queryKey: ["projectDetails"] });
    for (const id of taskIds) {
      queryClient.invalidateQueries({ queryKey: ["taskRelationships", id] });
    }
  };
};

export function useCreateTaskRelationshipMutation() {
  const invalidate = useInvalidateRelationships();
  return useMutation({
    mutationFn: (input: { fromTaskId: number; toTaskId: number; typeId: number }) =>
      apiVoid("/api/task-relationship", { method: "POST", body: input }),
    onSuccess: (_data, input) => invalidate([input.fromTaskId, input.toTaskId]),
    onError: (err) => toast.error(err.message || "Failed to add relationship."),
  });
}

export function useBulkCreateTaskRelationshipsMutation() {
  const invalidate = useInvalidateRelationships();
  return useMutation({
    mutationFn: (input: {
      typeId: number;
      direction: "from" | "to";
      targetTaskId: number;
      taskIds: number[];
    }) =>
      apiJson<BulkResult>("/api/task-relationship/bulk", {
        method: "POST",
        body: input,
      }),
    onSuccess: (_data, input) => invalidate([...input.taskIds, input.targetTaskId]),
    onError: (err) => toast.error(err.message || "Failed to add relationships."),
  });
}

export function useDeleteTaskRelationshipMutation() {
  const invalidate = useInvalidateRelationships();
  const { state: task } = useContext(TaskContext);

  return useMutation({
    mutationFn: (input: { relationshipId: number; otherTaskId: number }) =>
      apiVoid(`/api/task-relationship/${input.relationshipId}`, {
        method: "DELETE",
      }),
    onSuccess: (_data, input) => invalidate([task.ID, input.otherTaskId]),
    onError: (err) => toast.error(err.message || "Failed to remove relationship."),
  });
}
