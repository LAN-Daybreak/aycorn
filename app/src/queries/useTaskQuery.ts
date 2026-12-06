import { useQuery } from "@tanstack/react-query";
import type { Value } from "platejs";
import type { TaskWithProject } from "@/types/types";
import { apiJson } from "@/utils/api";

// Always hand the editor a valid Plate document (an array). Guard against
// empty/invalid bodies (e.g. a row damaged by a historical body-clobber bug) —
// JSON.parse("") throws, and a damaged row can parse to "".
export const parseTaskBody = (raw: unknown): Value => {
  if (typeof raw === "string") {
    try {
      const parsed: unknown = JSON.parse(raw);
      return Array.isArray(parsed) ? (parsed as Value) : [];
    } catch {
      return [];
    }
  }
  return Array.isArray(raw) ? (raw as Value) : [];
};

export function useTaskQuery(taskId: number) {
  return useQuery({
    queryKey: ["task", taskId],
    queryFn: async ({ signal }) => {
      const raw = await apiJson<TaskWithProject>(`/api/task/${taskId}`, {
        signal,
        errorMessage: "Failed to load task",
      });
      return { ...raw, Body: parseTaskBody(raw.Body) };
    },
    enabled: taskId !== 0,
  });
}

export function useTaskBodyQuery(taskId: number, enabled: boolean) {
  return useQuery({
    queryKey: ["taskBody", taskId],
    queryFn: async ({ signal }) =>
      parseTaskBody(
        await apiJson<unknown>(`/api/task/body/${taskId}`, {
          signal,
          errorMessage: "Failed to load task body",
        }),
      ),
    enabled: enabled && taskId !== 0,
  });
}
