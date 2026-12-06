import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import type {
  BulkDuplicateResult,
  BulkResult,
  Stage,
  StageType,
  Workflow,
  WorkflowSummary,
} from "@/types/types";
import { apiArray, apiJson } from "@/utils/api";

export function useAllWorkflowsQuery() {
  return useQuery<WorkflowSummary[]>({
    queryKey: ["allWorkflows"],
    queryFn: () => apiArray<WorkflowSummary>("/api/workflow"),
  });
}

export function useWorkflowDetailsQuery(
  workflowId: number,
  { enabled = true }: { enabled?: boolean } = {},
) {
  return useQuery<WorkflowSummary>({
    queryKey: ["workflowDetails", workflowId],
    queryFn: () => apiJson<WorkflowSummary>(`/api/workflow/${workflowId}`),
    enabled,
  });
}

export function useAllStagesQuery() {
  return useQuery<Stage[]>({
    queryKey: ["allStages"],
    queryFn: () => apiArray<Stage>("/api/stage"),
  });
}

export function useWorkflowMutation(workflowId?: number) {
  const queryClient = useQueryClient();
  const invalidateAll = () => {
    queryClient.invalidateQueries({ queryKey: ["allWorkflows"] });
  };

  const createWorkflow = useMutation({
    mutationFn: () =>
      apiJson<number>("/api/workflow", {
        method: "POST",
        errorMessage: "Failed to create workflow",
      }),
    onSuccess: invalidateAll,
  });

  const updateWorkflow = useMutation({
    mutationFn: (workflow: Workflow) =>
      apiJson(`/api/workflow/${workflow.ID}`, {
        method: "PUT",
        body: workflow,
        errorMessage: "Failed to update workflow",
      }),
    onSuccess: (_, workflow) => {
      invalidateAll();
      queryClient.invalidateQueries({ queryKey: ["workflowDetails", workflow.ID] });
    },
    onError: (err) => toast(err.message || "Failed to update workflow."),
  });

  const deleteWorkflow = useMutation({
    mutationFn: () =>
      apiJson(`/api/workflow/${workflowId}`, {
        method: "DELETE",
        errorMessage: "Failed to delete workflow",
      }),
    onSuccess: invalidateAll,
  });

  const bulkDeleteWorkflows = useMutation({
    mutationFn: (ids: number[]) =>
      apiJson<BulkResult>("/api/workflow/bulk/delete", {
        method: "POST",
        body: ids,
        errorMessage: "Failed to delete workflows",
      }),
    onSuccess: invalidateAll,
  });

  const bulkDuplicateWorkflows = useMutation({
    mutationFn: (ids: number[]) =>
      apiJson<BulkDuplicateResult>("/api/workflow/bulk/duplicate", {
        method: "POST",
        body: ids,
        errorMessage: "Failed to duplicate workflows",
      }),
    onSuccess: invalidateAll,
  });

  return {
    createWorkflow,
    updateWorkflow,
    deleteWorkflow,
    bulkDeleteWorkflows,
    bulkDuplicateWorkflows,
  };
}

export function useStageMutation(workflowId: number) {
  const queryClient = useQueryClient();
  const onSuccess = () => {
    queryClient.invalidateQueries({ queryKey: ["workflowDetails", workflowId] });
    queryClient.invalidateQueries({ queryKey: ["allWorkflows"] });
  };

  const createStage = useMutation({
    mutationFn: (type?: Exclude<StageType, "open">) =>
      apiJson<Stage>(`/api/workflow/${workflowId}/stage`, {
        method: "POST",
        body: type ? { type } : {},
        errorMessage: "Failed to add stage",
      }),
    onSuccess,
  });

  const updateStage = useMutation({
    mutationFn: (stage: Stage) =>
      apiJson(`/api/stage/${stage.ID}`, {
        method: "PUT",
        body: stage,
        errorMessage: "Failed to update stage",
      }),
    onSuccess,
  });

  const reorderStages = useMutation({
    mutationFn: (orderedStageIds: number[]) =>
      apiJson(`/api/workflow/${workflowId}/stages/order`, {
        method: "PUT",
        body: orderedStageIds,
        errorMessage: "Failed to reorder stages",
      }),
    onSuccess,
  });

  const bulkSetType = useMutation({
    mutationFn: (body: { ids: number[]; type: Exclude<StageType, "open"> }) =>
      apiJson<BulkResult>("/api/stage/bulk/type", {
        method: "PUT",
        body,
        errorMessage: "Failed to update stage types",
      }),
    onSuccess,
  });

  const bulkSetColor = useMutation({
    mutationFn: (body: { ids: number[]; color: string }) =>
      apiJson<BulkResult>("/api/stage/bulk/color", {
        method: "PUT",
        body,
        errorMessage: "Failed to update stage colors",
      }),
    onSuccess,
  });

  const bulkSetIcon = useMutation({
    mutationFn: (body: { ids: number[]; icon: string }) =>
      apiJson<BulkResult>("/api/stage/bulk/icon", {
        method: "PUT",
        body,
        errorMessage: "Failed to update stage icons",
      }),
    onSuccess,
  });

  const bulkMoveStages = useMutation({
    mutationFn: (body: { ids: number[]; beforeId: number | null }) =>
      apiJson<BulkResult>(`/api/workflow/${workflowId}/stages/move`, {
        method: "PUT",
        body,
        errorMessage: "Failed to move stages",
      }),
    onSuccess,
  });

  const bulkDeleteStages = useMutation({
    mutationFn: (body: { ids: number[]; taskMappings?: Record<number, number> }) =>
      apiJson<BulkResult>("/api/stage/bulk/delete", {
        method: "POST",
        body,
        errorMessage: "Failed to delete stages",
      }),
    onSuccess,
  });

  return {
    createStage,
    updateStage,
    reorderStages,
    bulkSetType,
    bulkSetColor,
    bulkSetIcon,
    bulkMoveStages,
    bulkDeleteStages,
  };
}
