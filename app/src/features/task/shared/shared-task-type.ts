import type { Task, TaskType } from "@/types/types";

const valuesEqual = (a: unknown, b: unknown): boolean =>
  Array.isArray(a) && Array.isArray(b)
    ? a.length === b.length && a.every((v, i) => v === b[i])
    : a === b;

export const sharedTaskValue = <K extends keyof Task>(
  tasks: Task[],
  key: K,
): Task[K] | undefined => {
  if (tasks.length === 0) return undefined;
  const first = tasks[0][key];
  return tasks.every((t) => valuesEqual(t[key], first)) ? first : undefined;
};

/**
 * The type every selected task shares, or undefined when the selection is mixed.
 *
 * Task.Type is an object, so identity-comparing sharedTaskValue always reports
 * "mixed" for it. Compare by ID instead.
 */
export const sharedTaskType = (
  tasks: Pick<Task, "Type">[],
): TaskType | undefined => {
  if (tasks.length === 0) return undefined;
  const firstId = tasks[0].Type?.ID;
  return tasks.every((t) => t.Type?.ID === firstId) ? tasks[0].Type : undefined;
};

/**
 * Bulk changes travel as Partial<Task> so optimistic cache patches stay
 * well-shaped, but PUT /api/task/bulk writes raw columns — Type must go over
 * the wire as its numeric id. Convert only at the fetch boundary.
 */
export const toWireChanges = (changes: Partial<Task>): Record<string, unknown> => {
  const { Type, ...rest } = changes;
  return Type === undefined ? rest : { ...rest, Type: Type.ID };
};

/** Whether a bulk change would be a no-op for this task. */
export const isUnchangedBy = (task: Task, changes: Partial<Task>): boolean =>
  Object.entries(changes).every(([key, value]) =>
    key === "Type"
      ? task.Type?.ID === (value as TaskType | undefined)?.ID
      : valuesEqual(task[key as keyof Task], value),
  );
