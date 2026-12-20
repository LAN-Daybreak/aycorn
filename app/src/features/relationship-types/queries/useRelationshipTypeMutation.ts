import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  AUTH_ME_QUERY_KEY,
  getAuthEpoch,
  isAuthSessionCurrent,
} from "@/features/auth/auth-session";
import { BEHAVIOR_COLOR } from "@/features/relationship-types/behavior-constants";
import type { BulkResult, TaskRelationshipType } from "@/types/types";
import { apiJson, apiVoid } from "@/utils/api";

export function useRelationshipTypeMutation() {
  const queryClient = useQueryClient();

  const invalidateLinks = () => {
    queryClient.invalidateQueries({ queryKey: ["projectDetails"] });
    queryClient.invalidateQueries({ queryKey: ["taskRelationships"] });
  };

  const invalidate = () => {
    if (queryClient.getQueryData(AUTH_ME_QUERY_KEY) === null) {
      return;
    }
    queryClient.invalidateQueries({ queryKey: ["taskRelationshipTypes"] });
    invalidateLinks();
  };

  // Patches the confirmed change into every cached list (across search/behavior
  // filter variants) instead of invalidating, so editing one row doesn't
  // refetch and re-render the whole table.
  const patchType = (
    id: number,
    patch: Partial<TaskRelationshipType>,
    authEpoch: number | undefined,
  ) => {
    if (authEpoch === undefined || !isAuthSessionCurrent(queryClient, authEpoch)) {
      return;
    }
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
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    onSuccess: (_data, type, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) return;
      invalidateLinks();
      patchType(
        type.ID,
        {
          FromName: type.FromName,
          ToName: type.ToName,
          Behavior: type.Behavior,
          Icon: type.Icon,
          Color: BEHAVIOR_COLOR[type.Behavior] ?? "gray",
        },
        context?.authEpoch,
      );
    },
  });

  const updateRelationshipTypeIcon = useMutation({
    mutationFn: ({ id, icon }: { id: number; icon: string }) =>
      apiVoid(`/api/task-relationship-type/${id}/icon`, { method: "PATCH", body: { icon } }),
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    onSuccess: (_data, { id, icon }, context) =>
      patchType(id, { Icon: icon }, context?.authEpoch),
  });

  const updateRelationshipTypeNames = useMutation({
    mutationFn: ({ id, fromName, toName }: { id: number; fromName: string; toName: string }) =>
      apiVoid(`/api/task-relationship-type/${id}/names`, { method: "PATCH", body: { fromName, toName } }),
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    onSuccess: (_data, { id, fromName, toName }, context) =>
      patchType(id, { FromName: fromName, ToName: toName }, context?.authEpoch),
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
