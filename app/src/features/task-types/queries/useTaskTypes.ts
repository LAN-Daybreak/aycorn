import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type {
  BulkResult,
  TaskType,
  TaskTypeCategory,
  TaskTypeGlobal,
} from "@/types/types";
import { apiArray, apiJson } from "@/utils/api";
import {
  useOrderedGroupMutation,
  useOrderedGroupQuery,
} from "@/utils/useOrderedGroup";

export type TaskTypeUsageFilter = "all" | "in-use" | "unused";

export function useTaskTypesQuery(filter: TaskTypeUsageFilter = "all") {
  return useQuery<TaskTypeGlobal[]>({
    queryKey: ["taskTypes", filter],
    queryFn: () =>
      apiArray<TaskTypeGlobal>(
        filter !== "all" ? `/api/task-type?filter=${filter}` : "/api/task-type",
      ),
  });
}

export function useProjectTaskTypesQuery(projectId: number) {
  return useQuery<TaskType[]>({
    queryKey: ["projectTaskTypes", projectId],
    queryFn: () =>
      apiArray<TaskType>(`/api/project/${projectId}/task-types/in-use`),
    enabled: projectId > 0,
  });
}

type TaskTypeChanges = Partial<Pick<TaskType, "Icon" | "Color" | "Category">>;

export function useTaskTypeMutation() {
  const queryClient = useQueryClient();
  const onSuccess = () => {
    queryClient.invalidateQueries({ queryKey: ["taskTypes"] });
    queryClient.invalidateQueries({ queryKey: ["projectTaskTypes"] });
  };

  const createTaskType = useMutation({
    mutationFn: (tt: Partial<TaskType>) =>
      apiJson<TaskType>("/api/task-type", { method: "POST", body: tt }),
    onSuccess,
  });

  const updateTaskType = useMutation({
    mutationFn: (tt: TaskType) =>
      apiJson<boolean>(`/api/task-type/${tt.ID}`, { method: "PUT", body: tt }),
    onSuccess,
  });

  const deleteTaskType = useMutation({
    mutationFn: ({ id, transferTypeId }: { id: number; transferTypeId: number }) =>
      apiJson<boolean>(`/api/task-type/${id}`, {
        method: "DELETE",
        body: { transferTypeId },
      }),
    onSuccess,
  });

  const bulkUpdateTaskTypes = useMutation({
    mutationFn: (body: { ids: number[]; changes: TaskTypeChanges }) =>
      apiJson<BulkResult>("/api/task-type/bulk", { method: "PUT", body }),
    onSuccess,
  });

  const bulkDeleteTaskTypes = useMutation({
    mutationFn: (body: { ids: number[]; taskMappings: Record<number, number> }) =>
      apiJson<BulkResult>("/api/task-type/bulk/delete", {
        method: "POST",
        body,
      }),
    onSuccess,
  });

  return {
    createTaskType,
    updateTaskType,
    deleteTaskType,
    bulkUpdateTaskTypes,
    bulkDeleteTaskTypes,
  };
}

export function useTaskTypeCategoriesQuery() {
  return useOrderedGroupQuery<TaskTypeCategory>(
    "taskTypeCategories",
    "/api/task-type-category",
  );
}

export function useTaskTypeCategoryMutation() {
  const { create, update, remove, reorder } =
    useOrderedGroupMutation<TaskTypeCategory>(
      "/api/task-type-category",
      "transferCategoryId",
      ["taskTypeCategories", "taskTypes"],
    );

  return {
    createCategory: create,
    updateCategory: update,
    deleteCategory: {
      ...remove,
      mutate: (
        { id, transferCategoryId }: { id: number; transferCategoryId?: number },
        options?: Parameters<typeof remove.mutate>[1],
      ) => remove.mutate({ id, transferId: transferCategoryId }, options),
    },
    reorderCategories: reorder,
  };
}
