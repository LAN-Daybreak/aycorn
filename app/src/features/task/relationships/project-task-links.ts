import type { ProjectTaskLink } from "@/types/types";

type TaskLinkSummary = {
  parentIds: Set<number>;
  total: number;
  done: number;
  blockers: number;
};

export type TaskLinkIndex = ReadonlyMap<number, TaskLinkSummary>;

export const indexTaskLinks = (links: ProjectTaskLink[]): TaskLinkIndex => {
  const summaries = new Map<number, TaskLinkSummary>();
  const summaryFor = (id: number) => {
    const existing = summaries.get(id);
    if (existing) return existing;
    const summary: TaskLinkSummary = {
      parentIds: new Set(),
      total: 0,
      done: 0,
      blockers: 0,
    };
    summaries.set(id, summary);
    return summary;
  };

  for (const link of links) {
    const target = summaryFor(link.ToTask);
    if (link.Behavior === "subtask") {
      // Multiple custom relationship types can describe the same subtask.
      const parents = summaryFor(link.FromTask).parentIds;
      if (parents.has(link.ToTask)) continue;
      parents.add(link.ToTask);
      target.total++;
      if (link.IsDone) target.done++;
    } else if (!link.IsDone) {
      target.blockers++;
    }
  }
  return summaries;
};
