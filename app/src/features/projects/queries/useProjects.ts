import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import type {
  BulkResult,
  Project,
  ProjectDetails,
  ProjectFolder,
  ProjectWorkflowSettings,
} from "@/types/types";
import {
  AUTH_ME_QUERY_KEY,
  getAuthEpoch,
  isAuthSessionCurrent,
} from "@/features/auth/auth-session";
import { documentKeys } from "@/features/documents/queries/useDocumentsQuery";
import { clearProjectReviewStorage } from "@/features/reviews/review-queue";
import { ASSIGNEES_QUERY_KEY } from "@/features/task/queries/useAssigneesQuery";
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
  filters: TaskFilterState | null,
  enabled: boolean,
  plannedFilterApplies = true,
) {
  return useQuery<ProjectDetails>({
    queryKey: ["projectDetails", projectId, filters, plannedFilterApplies],
    enabled,
    // Keep the mounted search field (and its focus) during filter changes.
    // Never carry results across projects or into/out of the task-free view.
    placeholderData: (previous, query) =>
      filters && query?.queryKey[2] && previous?.Project.ID === projectId
        ? previous
        : undefined,
    queryFn: async ({ signal }) => {
      if (!filters) {
        // Documents needs only the project header. Keep a distinct cache
        // entry so its task picker still requests the complete task list.
        const header = await apiJson<ProjectWorkflowSettings>(
          `/api/project/${projectId}/settings/workflow`,
          { signal },
        );
        return { ...header, Checklists: [], Tasks: [], TaskLinks: [] };
      }
      const url = new URL(`/api/project/${projectId}`, window.location.origin);
      appendTaskFilterParams(url, filters, {
        includeSearch: true,
        plannedFilterApplies,
      });
      return apiJson<ProjectDetails>(url.toString(), { signal });
    },
  });
}

type ProjectDeletionSummary = Pick<Project, "Name" | "TaskCount"> & {
  ChecklistCount: number;
  DocumentCount: number;
};

export function useProjectDeletionSummaryQuery(projectId: number) {
  return useQuery({
    queryKey: ["projectDeletionSummary", projectId],
    queryFn: async ({ signal }) => {
      const summary = await apiJson<ProjectDeletionSummary>(
        `/api/project/${projectId}/deletion-summary`,
        { signal },
      );
      if (
        typeof summary?.Name !== "string" ||
        ![summary.TaskCount, summary.ChecklistCount, summary.DocumentCount].every(
          (count) => Number.isSafeInteger(count) && count >= 0,
        )
      ) {
        throw new Error("Invalid project totals.");
      }
      return summary;
    },
    // This query mounts only with the dialog. Reopening needs a fresh snapshot.
    gcTime: 0,
    retry: false,
  });
}

export function useDeleteProjectMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    // Never queue a destructive action to run later on reconnect.
    networkMode: "always",
    onMutate: () => getAuthEpoch(),
    mutationFn: async ({ projectId }: { projectId: number; name: string }) => {
      const deleted = await apiJson<boolean>(`/api/project/${projectId}`, {
        method: "DELETE",
        errorMessage: "Failed to delete project.",
      });
      if (deleted !== true) throw new Error("Project no longer exists.");
    },
    onSuccess: (_, { projectId, name }, epoch) => {
      if (!isAuthSessionCurrent(queryClient, epoch)) return;
      clearProjectReviewStorage([projectId]);
      // Refetching the active project while navigating away would produce a 404.
      for (const queryKey of [
        ["projectDetails", projectId],
        ["projectWorkflowSettings", projectId],
        ["projectChecklists", projectId],
        ["projectTaskTypes", projectId],
        ["taskFacets", projectId],
        documentKeys.allForProject(projectId),
        documentKeys.graphForProject(projectId),
        documentKeys.searchForProject(projectId),
        documentKeys.tags(projectId),
      ]) {
        queryClient.removeQueries({ queryKey });
      }
      for (const queryKey of [
        ["allProjects"],
        ["pinnedProjects"],
        ["allWorkflows"],
        ["upcomingTasks"],
        ["taskFacets", null],
        ["allTasksForRelationship"],
        ASSIGNEES_QUERY_KEY,
      ]) {
        void queryClient.invalidateQueries({ queryKey });
      }
      toast(`Deleted "${name}".`);
    },
    onError: (error) => toast.error(error.message || "Failed to delete project."),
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

  return { updateProject, setPinned, setArchived, reorderTasks };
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
    onMutate: () => getAuthEpoch(),
    mutationFn: (ids: number[]) =>
      apiJson<BulkResult>("/api/project/bulk/delete", {
        method: "POST",
        body: ids,
        errorMessage: "Failed to delete projects",
      }),
    onSuccess: (result, ids, epoch) => {
      if (!isAuthSessionCurrent(queryClient, epoch)) return;
      if (result.failed === 0) {
        clearProjectReviewStorage(ids);
      }
      onSuccess();
    },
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
