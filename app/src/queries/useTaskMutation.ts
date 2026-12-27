import {
  AUTH_ME_QUERY_KEY,
  getAuthEpoch,
  isAuthSessionCurrent,
} from "@/features/auth/auth-session";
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
import { invalidateTaskLinkedDocuments } from "@/features/documents/queries/useDocumentsQuery";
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

const invalidateQueries = (
  queryClient: QueryClient,
  projectId: number | null,
  { linkedDocuments }: { linkedDocuments: boolean },
) => {
  if (queryClient.getQueryData(AUTH_ME_QUERY_KEY) === null) {
    return;
  }
  // Documents embed linked-task names; a brand-new task has no links yet.
  if (linkedDocuments) invalidateTaskLinkedDocuments(queryClient);
  // A cross-project surface has no single project to target, so every cached
  // project's details could be holding the task we just changed.
  queryClient.invalidateQueries({
    queryKey: projectId === null ? ["projectDetails"] : ["projectDetails", projectId],
  });
  queryClient.invalidateQueries({ queryKey: ["projectTaskTypes"] });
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

const restoreCaches = (
  queryClient: QueryClient,
  previous: CacheSnapshot | undefined,
  authEpoch: number | undefined,
) => {
  if (authEpoch === undefined || !isAuthSessionCurrent(queryClient, authEpoch)) {
    return;
  }
  previous?.forEach(([key, data]) => queryClient.setQueryData(key, data));
};

export function useTaskMutation(projectId: number | null, editorTaskId?: number) {
  const queryClient = useQueryClient();
  const detailsKey = ["projectDetails", projectId];

  const scope = editorTaskId ? { id: `task:${editorTaskId}` } : undefined;

  const update = useMutation({
    mutationKey: ["updateTask", editorTaskId],
    scope,
    networkMode: editorTaskId ? "always" : "online",
    mutationFn: (task: Task) => saveTask<boolean>(false, task),
    onMutate: async (task: Task) => {
      const authEpoch = getAuthEpoch();
      // The editor already shows the draft. An optimistic list update could
      // filter out its row and unmount the drawer before the PUT succeeds.
      if (editorTaskId) {
        return { previous: undefined, previousUpcoming: undefined, authEpoch };
      }
      await queryClient.cancelQueries({ queryKey: detailsKey });
      await queryClient.cancelQueries({ queryKey: ["upcomingTasks"] });
      if (!isAuthSessionCurrent(queryClient, authEpoch)) {
        return { previous: undefined, previousUpcoming: undefined, authEpoch };
      }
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
      return { previous, previousUpcoming, authEpoch };
    },
    onSuccess: (_, task, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) return;
      const key = ["task", task.ID];
      if (!queryClient.getQueryData(key)) return;
      void queryClient.cancelQueries({ queryKey: key });
      queryClient.setQueryData<TaskWithProject>(key, (old) =>
        old ? { ...old, ...task, Body: old.Body } : old,
      );
    },
    onError: (_err, _task, context) => {
      restoreCaches(queryClient, context?.previous, context?.authEpoch);
      restoreCaches(queryClient, context?.previousUpcoming, context?.authEpoch);
      toast.error("Failed to save task");
    },
    onSettled: (_data, _err, _task, context) => {
      if (context && !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      invalidateQueries(queryClient, projectId, { linkedDocuments: true });
    },
  });

  const create = useMutation({
    mutationFn: async (task: Task): Promise<ChecklistTask> => {
      const created = await saveTask<ChecklistTask>(true, task);
      return { ...created, Body: parseTaskBody(created.Body) };
    },
    onSuccess: () =>
      invalidateQueries(queryClient, projectId, { linkedDocuments: false }),
    onError: () => toast.error("Failed to create task"),
  });

  const deleteTask = useMutation({
    mutationFn: (taskId: number) => apiJson(`/api/task/${taskId}`, { method: "DELETE" }),
    onSuccess: () =>
      invalidateQueries(queryClient, projectId, { linkedDocuments: true }),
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
      const authEpoch = getAuthEpoch();
      await queryClient.cancelQueries({ queryKey: detailsKey });
      await queryClient.cancelQueries({ queryKey: ["upcomingTasks"] });
      if (!isAuthSessionCurrent(queryClient, authEpoch)) {
        return { previous: undefined, previousUpcoming: undefined, authEpoch };
      }
      const ids = new Set(tasks.map((t) => t.ID));
      const previousUpcoming = patchUpcomingCaches(queryClient, ids, changes);
      const previous = patchDetailsCaches(queryClient, projectId, (old) => ({
        ...old,
        Tasks: old.Tasks.map((t) => (ids.has(t.ID) ? { ...t, ...changes } : t)),
      }));
      return { previous, previousUpcoming, authEpoch };
    },
    onError: (_err, _vars, context) => {
      restoreCaches(queryClient, context?.previous, context?.authEpoch);
      restoreCaches(queryClient, context?.previousUpcoming, context?.authEpoch);
    },
    onSettled: (_data, _err, _vars, context) => {
      if (context && !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      invalidateQueries(queryClient, projectId, { linkedDocuments: true });
    },
  });

  const updateBody = useMutation({
    mutationKey: ["updateTaskBody", editorTaskId],
    scope,
    networkMode: "always",
    mutationFn: async ({ taskId, body }: { taskId: number; body: Value }) => {
      const saved = await apiJson<boolean>(`/api/task/body/${taskId}`, {
        method: "PUT",
        body,
        errorMessage: "Failed to save task body",
      });
      if (saved !== true) throw new Error("Task body not saved");
    },
    onError: () => toast.error("Failed to save task body"),
    onMutate: () => ({ authEpoch: getAuthEpoch() }),
    onSuccess: (_data, { taskId, body }, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.authEpoch)) {
        return;
      }
      // Both editor surfaces mount from cache. Older GETs must not replace
      // the acknowledged body when switching from drawer to full page.
      void queryClient.cancelQueries({ queryKey: ["taskBody", taskId] });
      queryClient.setQueryData(["taskBody", taskId], body);
      if (!queryClient.getQueryData(["task", taskId])) return;
      void queryClient.cancelQueries({ queryKey: ["task", taskId] });
      queryClient.setQueryData<TaskWithProject>(["task", taskId], (old) =>
        old ? { ...old, Body: body } : old,
      );
    },
  });

  const bulkDelete = useMutation({
    mutationFn: (taskIds: number[]) =>
      apiJson<BulkResult>("/api/task/bulk/delete", { method: "POST", body: taskIds, errorMessage: "Failed to delete tasks" }),
    onSuccess: () =>
      invalidateQueries(queryClient, projectId, { linkedDocuments: true }),
  });

  return { update, updateBody, create, deleteTask, bulkUpdate, bulkDelete };
}
