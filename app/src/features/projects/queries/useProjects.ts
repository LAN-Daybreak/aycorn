import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import type {
  BulkResult,
  Project,
  ProjectDetails,
  ProjectFolder,
} from "@/types/types";
import { AUTH_ME_QUERY_KEY } from "@/features/auth/auth-session";
import type { TaskFilterState } from "@/features/task-filters/task-filters";
import { appendTaskFilterParams } from "@/features/task-filters/date-params";
import { apiArray, apiJson } from "@/utils/api";
import {
  useOrderedGroupMutation,
  useOrderedGroupQuery,
} from "@/utils/useOrderedGroup";

const putProjectsPinned = (ids: number[], pinned: boolean) =>
  apiJson<BulkResult>("/api/project/bulk/pinned", {
    method: "PUT",
    body: { ids, pinned },
    errorMessage: "Failed to update projects",
  });

const putProjectsArchived = (ids: number[], archived: boolean) =>
  apiJson<BulkResult>("/api/project/bulk/archived", {
    method: "PUT",
    body: { ids, archived },
    errorMessage: "Failed to update projects",
  });

export function useAllProjectsQuery(
  archived?: boolean,
  { enabled = true }: { enabled?: boolean } = {},
) {
  return useQuery<Project[]>({
    enabled,
    queryKey: ["allProjects", archived ?? "all"],
    queryFn: () =>
      apiArray<Project>(
        `/api/project${archived === undefined ? "" : `?archived=${archived}`}`,
      ),
  });
}

export function usePinnedProjectsQuery() {
  const queryClient = useQueryClient();
  return useQuery<Project[]>({
    queryKey: ["pinnedProjects"],
    // The sidebar can render once more while logout clears the query cache.
    enabled: () => queryClient.getQueryData(AUTH_ME_QUERY_KEY) !== null,
    queryFn: () => apiArray<Project>("/api/project/pinned"),
  });
}

export function useProjectDetailsQuery(
  projectId: number,
  filters: TaskFilterState,
  enabled: boolean,
  plannedFilterApplies = true,
) {
  return useQuery<ProjectDetails>({
    queryKey: ["projectDetails", projectId, filters, plannedFilterApplies],
    enabled,
    queryFn: ({ signal }) => {
      const url = new URL(`/api/project/${projectId}`, window.location.origin);
      appendTaskFilterParams(url, filters, {
        includeSearch: true,
        plannedFilterApplies,
      });
      return apiJson<ProjectDetails>(url.toString(), { signal });
    },
  });
}

export function useProjectMutation(projectId: number) {
  const queryClient = useQueryClient();

  const onSuccess = () => {
    queryClient.invalidateQueries({ queryKey: ["projectDetails", projectId] });
    queryClient.invalidateQueries({ queryKey: ["pinnedProjects"] });
    queryClient.invalidateQueries({ queryKey: ["allProjects"] });
  };

  const updateProject = useMutation({
    mutationFn: (project: Project) =>
      apiJson(`/api/project/${project.ID}`, { method: "PUT", body: project }),
    onSuccess,
  });

  const setPinned = useMutation({
    mutationFn: (pinned: boolean) => putProjectsPinned([projectId], pinned),
    onSuccess,
  });

  const setArchived = useMutation({
    mutationFn: (archived: boolean) => putProjectsArchived([projectId], archived),
    onSuccess,
  });

  const deleteProject = useMutation({
    mutationFn: (id: number) => apiJson(`/api/project/${id}`, { method: "DELETE" }),
    onSuccess,
  });

  const reorderTasks = useMutation({
    mutationFn: (ids: number[]) =>
      apiJson<Record<string, number>>(`/api/project/${projectId}/tasks/order`, {
        method: "PUT",
        body: { ids },
        errorMessage: "Failed to reorder tasks",
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["projectDetails", projectId] });
    },
    onError: (err) => {
      toast.error(err.message || "Failed to reorder tasks");
    },
  });

  return { updateProject, setPinned, setArchived, deleteProject, reorderTasks };
}

export function useAllProjectsMutation() {
  const queryClient = useQueryClient();

  const onSuccess = () => {
    queryClient.invalidateQueries({ queryKey: ["allProjects"] });
    queryClient.invalidateQueries({ queryKey: ["pinnedProjects"] });
  };

  const createProject = useMutation({
    mutationFn: (body: { workflowId: number; folder?: number }) =>
      apiJson<number>("/api/project", {
        method: "POST",
        body,
        errorMessage: "Failed to create project",
      }),
    onSuccess,
  });

  const bulkSetPinned = useMutation({
    mutationFn: ({ ids, pinned }: { ids: number[]; pinned: boolean }) =>
      putProjectsPinned(ids, pinned),
    onSuccess,
  });

  const bulkSetArchived = useMutation({
    mutationFn: ({ ids, archived }: { ids: number[]; archived: boolean }) =>
      putProjectsArchived(ids, archived),
    onSuccess,
  });

  const bulkSetFolder = useMutation({
    mutationFn: (body: { ids: number[]; folder: number }) =>
      apiJson<BulkResult>("/api/project/bulk/folder", {
        method: "PUT",
        body,
        errorMessage: "Failed to move projects",
      }),
    onSuccess,
  });

  const bulkUpdateProjects = useMutation({
    mutationFn: (body: {
      ids: number[];
      changes: Partial<Pick<Project, "Icon" | "Color">>;
    }) =>
      apiJson<BulkResult>("/api/project/bulk", {
        method: "PUT",
        body,
        errorMessage: "Failed to update projects",
      }),
    onSuccess,
  });

  const duplicateProjectConfig = useMutation({
    mutationFn: (projectId: number) =>
      apiJson<{ id: number }>(`/api/project/${projectId}/duplicate`, {
        method: "POST",
        errorMessage: "Failed to duplicate project",
      }),
    onSuccess,
  });

  const reorderPinnedProjects = useMutation({
    mutationFn: (ids: number[]) =>
      apiJson<BulkResult>("/api/project/pinned/order", {
        method: "PUT",
        body: { ids },
        errorMessage: "Failed to reorder pinned projects",
      }),
    onSuccess,
  });

  const bulkDelete = useMutation({
    mutationFn: (ids: number[]) =>
      apiJson<BulkResult>("/api/project/bulk/delete", {
        method: "POST",
        body: ids,
        errorMessage: "Failed to delete projects",
      }),
    onSuccess,
  });

  return {
    createProject,
    bulkSetPinned,
    bulkSetArchived,
    bulkSetFolder,
    bulkUpdateProjects,
    duplicateProjectConfig,
    reorderPinnedProjects,
    bulkDelete,
  };
}

export function useProjectFoldersQuery() {
  return useOrderedGroupQuery<ProjectFolder>(
    "projectFolders",
    "/api/project-folder",
  );
}

export function useProjectFolderMutation() {
  const { create, update, remove, reorder } =
    useOrderedGroupMutation<ProjectFolder>(
      "/api/project-folder",
      "transferFolderId",
      ["projectFolders", "allProjects"],
    );

  return {
    createFolder: create,
    updateFolder: update,
    deleteFolder: {
      ...remove,
      mutate: (
        { id, transferFolderId }: { id: number; transferFolderId?: number },
        options?: Parameters<typeof remove.mutate>[1],
      ) => remove.mutate({ id, transferId: transferFolderId }, options),
    },
    reorderFolders: reorder,
  };
}
