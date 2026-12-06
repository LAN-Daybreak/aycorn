import { useMutation, useQueryClient } from "@tanstack/react-query";
import { BEHAVIOR_COLOR } from "@/features/relationship-types/behavior-constants";
import type { BulkResult, TaskRelationshipType } from "@/types/types";
import { apiJson, apiVoid } from "@/utils/api";

export function useRelationshipTypeMutation() {
  const queryClient = useQueryClient();

  const invalidate = () => {
    queryClient.invalidateQueries({ queryKey: ["taskRelationshipTypes"] });
  };

  const patchType = (id: number, patch: Partial<TaskRelationshipType>) => {
    queryClient.setQueriesData<TaskRelationshipType[]>(
      { queryKey: ["taskRelationshipTypes"] },
      (old) => old?.map((t) => (t.ID === id ? { ...t, ...patch } : t)),
    );
  };

  const createRelationshipType = useMutation({
    mutationFn: (body: { fromName: string; toName: string; behavior: string; icon: string }) =>
      apiJson<{ id: number }>("/api/task-relationship-type", { method: "POST", body }),
    onSuccess: invalidate,
  });

  const updateRelationshipType = useMutation({
    mutationFn: (type: Pick<TaskRelationshipType, "ID" | "FromName" | "ToName" | "Behavior" | "Icon">) =>
      apiVoid(`/api/task-relationship-type/${type.ID}`, {
        method: "PUT",
        body: { fromName: type.FromName, toName: type.ToName, behavior: type.Behavior, icon: type.Icon },
      }),
    onSuccess: (_data, type) =>
      patchType(type.ID, {
        FromName: type.FromName,
        ToName: type.ToName,
        Behavior: type.Behavior,
        Icon: type.Icon,
        Color: BEHAVIOR_COLOR[type.Behavior] ?? "gray",
      }),
  });

  const updateRelationshipTypeIcon = useMutation({
    mutationFn: ({ id, icon }: { id: number; icon: string }) =>
      apiVoid(`/api/task-relationship-type/${id}/icon`, { method: "PATCH", body: { icon } }),
    onSuccess: (_data, { id, icon }) => patchType(id, { Icon: icon }),
  });

  const updateRelationshipTypeNames = useMutation({
    mutationFn: ({ id, fromName, toName }: { id: number; fromName: string; toName: string }) =>
      apiVoid(`/api/task-relationship-type/${id}/names`, { method: "PATCH", body: { fromName, toName } }),
    onSuccess: (_data, { id, fromName, toName }) => patchType(id, { FromName: fromName, ToName: toName }),
  });

  const deleteRelationshipType = useMutation({
    mutationFn: (id: number) => apiVoid(`/api/task-relationship-type/${id}`, { method: "DELETE" }),
    onSuccess: invalidate,
  });

  const bulkUpdateBehavior = useMutation({
    mutationFn: (body: { ids: number[]; behavior: string }) =>
      apiJson<BulkResult>("/api/task-relationship-type/bulk/behavior", { method: "PUT", body }),
    onSuccess: invalidate,
  });

  const bulkDeleteRelationshipTypes = useMutation({
    mutationFn: (ids: number[]) =>
      apiJson<BulkResult>("/api/task-relationship-type/bulk/delete", { method: "POST", body: ids }),
    onSuccess: invalidate,
  });

  return {
    createRelationshipType,
    updateRelationshipType,
    updateRelationshipTypeIcon,
    updateRelationshipTypeNames,
    deleteRelationshipType,
    bulkUpdateBehavior,
    bulkDeleteRelationshipTypes,
  };
}
