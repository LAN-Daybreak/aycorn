import type {
  BulkResult,
  ChecklistTask,
  ProjectDetails,
  Task,
  TaskWithProject,
} from "@/types/types";
import { useMutation, useQueryClient, type QueryClient } from "@tanstack/react-query";
import {
  isUnchangedBy,
  toWireChanges,
} from "@/features/task/shared/shared-task-type";
import { ASSIGNEES_QUERY_KEY } from "@/features/task/queries/useAssigneesQuery";
import { parseTaskBody } from "@/queries/useTaskQuery";
import { apiJson } from "@/utils/api";
import type { Value } from "platejs";
import { toast } from "sonner";

const saveTask = async <T,>(isNewTask: boolean, task: Task): Promise<T> => {
  // General PUT omits Body so callers without loaded body never clobber it.
  const { Body, ...rest } = task;
  const payload = isNewTask ? { ...rest, Body: JSON.stringify(Body) } : rest;
  const result = await apiJson<T>("/api/task", {
    method: isNewTask ? "POST" : "PUT",
    body: payload,
    errorMessage: "Failed to save task",
  });
  if (!isNewTask && result !== true) {
    throw new Error("Task not saved");
  }
  return result;
};

const invalidateQueries = (queryClient: QueryClient, projectId: number | null) => {
  queryClient.invalidateQueries({
    queryKey: projectId === null ? ["projectDetails"] : ["projectDetails", projectId],
  });
  queryClient.invalidateQueries({ queryKey: ["upcomingTasks"] });
  queryClient.invalidateQueries({ queryKey: ASSIGNEES_QUERY_KEY });
  queryClient.invalidateQueries({ queryKey: ["taskFacets"] });
};

const patchUpcomingCaches = (
  queryClient: QueryClient,
  ids: Set<number>,
  changes: Partial<Task>,
) => {
  const safeChanges = { ...changes };
  delete safeChanges.Body;
  const previous = queryClient.getQueriesData<TaskWithProject[]>({ queryKey: ["upcomingTasks"] });
  queryClient.setQueriesData<TaskWithProject[]>(
    { queryKey: ["upcomingTasks"] },
    (old) => old?.map((t) => (ids.has(t.ID) ? { ...t, ...safeChanges } : t)),
  );
  return previous;
};

// Matches all filtered ["projectDetails", projectId, ...] caches by prefix.
// When projectId is null (e.g. /upcoming), ["projectDetails", null] matches nothing
// and is intentionally a no-op; onSettled invalidates all ["projectDetails"] caches.
const patchDetailsCaches = (
  queryClient: QueryClient,
  projectId: number | null,
  updater: (old: ProjectDetails) => ProjectDetails,
) => {
  if (projectId === null) return undefined;
  const filter = { queryKey: ["projectDetails", projectId] };
  const previous = queryClient.getQueriesData<ProjectDetails>(filter);
  queryClient.setQueriesData<ProjectDetails>(filter, (old) => (old ? updater(old) : old));
  return previous;
};

type CacheSnapshot = ReturnType<QueryClient["getQueriesData"]>;

const restoreCaches = (queryClient: QueryClient, previous: CacheSnapshot | undefined) => {
  previous?.forEach(([key, data]) => queryClient.setQueryData(key, data));
};

export function useTaskMutation(projectId: number | null) {
  const queryClient = useQueryClient();
  const detailsKey = ["projectDetails", projectId];

  const update = useMutation({
    mutationFn: (task: Task) => saveTask<boolean>(false, task),
    onMutate: async (task: Task) => {
      await queryClient.cancelQueries({ queryKey: detailsKey });
      await queryClient.cancelQueries({ queryKey: ["upcomingTasks"] });
      const previousUpcoming = patchUpcomingCaches(queryClient, new Set([task.ID]), task);
      const previous = patchDetailsCaches(queryClient, projectId, (old) => {
        const oldTask = old.Tasks.find((t) => t.ID === task.ID);
        let checklists = old.Checklists;

        if (oldTask && oldTask.Checklist !== task.Checklist) {
          const isDone = old.Stages.find((s) => s.ID === task.Stage)?.Type === "done";
          checklists = old.Checklists.map((c) => {
            if (c.ID === oldTask.Checklist) {
              const total = c.TotalCount - 1;
              const done = isDone ? c.DoneCount - 1 : c.DoneCount;
              return {
                ...c,
                TotalCount: total,
                DoneCount: done,
                Status: total === 0 ? "unused" : done === total ? "done" : "doing",
                StageCounts: c.StageCounts
                  .map((sc) => (sc.StageID === task.Stage ? { ...sc, Count: sc.Count - 1 } : sc))
                  .filter((sc) => sc.Count > 0),
              };
            }
            if (c.ID === task.Checklist) {
              const total = c.TotalCount + 1;
              const done = isDone ? c.DoneCount + 1 : c.DoneCount;
              const existing = c.StageCounts.find((sc) => sc.StageID === task.Stage);
              return {
                ...c,
                TotalCount: total,
                DoneCount: done,
                Status: done === total ? "done" : "doing",
                StageCounts: existing
                  ? c.StageCounts.map((sc) => (sc.StageID === task.Stage ? { ...sc, Count: sc.Count + 1 } : sc))
                  : [...c.StageCounts, { StageID: task.Stage, Count: 1 }],
              };
            }
            return c;
          });
        }

        return {
          ...old,
          Tasks: old.Tasks.map((t) => (t.ID === task.ID ? { ...t, ...task } : t)),
          Checklists: checklists,
        };
      });
      return { previous, previousUpcoming };
    },
    onError: (_err, _task, context) => {
      restoreCaches(queryClient, context?.previous);
      restoreCaches(queryClient, context?.previousUpcoming);
      toast.error("Failed to save task");
    },
    onSettled: () => invalidateQueries(queryClient, projectId),
  });

  const create = useMutation({
    mutationFn: async (task: Task): Promise<ChecklistTask> => {
      const created = await saveTask<ChecklistTask>(true, task);
      return { ...created, Body: parseTaskBody(created.Body) };
    },
    onSuccess: () => invalidateQueries(queryClient, projectId),
  });

  const deleteTask = useMutation({
    mutationFn: (taskId: number) => apiJson(`/api/task/${taskId}`, { method: "DELETE" }),
    onSuccess: () => invalidateQueries(queryClient, projectId),
  });

  const bulkUpdate = useMutation({
    mutationFn: async ({ tasks, changes }: { tasks: Task[]; changes: Partial<Task> }) => {
      const targets = tasks.filter((t) => !isUnchangedBy(t, changes));
      if (targets.length === 0) return { success: 0, failed: 0, skipped: 0 } as BulkResult;
      return apiJson<BulkResult>("/api/task/bulk", {
        method: "PUT",
        body: { ids: targets.map((t) => t.ID), changes: toWireChanges(changes) },
        errorMessage: "Failed to update tasks",
      });
    },
    onMutate: async ({ tasks, changes }: { tasks: Task[]; changes: Partial<Task> }) => {
      await queryClient.cancelQueries({ queryKey: detailsKey });
      await queryClient.cancelQueries({ queryKey: ["upcomingTasks"] });
      const ids = new Set(tasks.map((t) => t.ID));
      const previousUpcoming = patchUpcomingCaches(queryClient, ids, changes);
      const previous = patchDetailsCaches(queryClient, projectId, (old) => ({
        ...old,
        Tasks: old.Tasks.map((t) => (ids.has(t.ID) ? { ...t, ...changes } : t)),
      }));
      return { previous, previousUpcoming };
    },
    onError: (_err, _vars, context) => {
      restoreCaches(queryClient, context?.previous);
      restoreCaches(queryClient, context?.previousUpcoming);
    },
    onSettled: () => invalidateQueries(queryClient, projectId),
  });

  const updateBody = useMutation({
    mutationFn: ({ taskId, body }: { taskId: number; body: Value }) =>
      apiJson(`/api/task/body/${taskId}`, { method: "PUT", body, errorMessage: "Failed to save task body" }),
    onSuccess: (_data, { taskId, body }) => {
      queryClient.setQueryData(["taskBody", taskId], body);
    },
  });

  const bulkDelete = useMutation({
    mutationFn: (taskIds: number[]) =>
      apiJson<BulkResult>("/api/task/bulk/delete", { method: "POST", body: taskIds, errorMessage: "Failed to delete tasks" }),
    onSuccess: () => invalidateQueries(queryClient, projectId),
  });

  return { update, updateBody, create, deleteTask, bulkUpdate, bulkDelete };
}
