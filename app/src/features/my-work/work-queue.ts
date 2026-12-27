import type { ChecklistTask, Priority, Project } from "@/types/types";

export type WorkItem = Pick<
  ChecklistTask,
  | "ID"
  | "Name"
  | "ChecklistName"
  | "TimePlannedStart"
  | "TimePlannedEnd"
  | "HasTimePlannedStart"
  | "HasTimePlannedEnd"
> & {
  Priority: Priority | "";
  TimeCreated: string | null;
  StageName: string;
  StageColor: string;
  Project: Pick<Project, "ID" | "Name" | "Icon" | "Color">;
  Blockers: Pick<ChecklistTask, "ID" | "Name">[];
};

type WorkQueue = "actionable" | "blocked" | "review";

export type WorkSearch = {
  assignee?: string;
  queue?: WorkQueue;
  sort?: "age";
};

export const parseWorkSearch = (
  search: Record<string, unknown>,
): WorkSearch => {
  const { assignee, queue, sort } = search;
  return {
    assignee:
      typeof assignee === "string" ? assignee.trim() || undefined : undefined,
    queue:
      queue === "actionable" || queue === "blocked" || queue === "review"
        ? queue
        : undefined,
    sort: sort === "age" ? sort : undefined,
  };
};

// Workflow types don't distinguish review or blocked stages. Match whole words
// in stage names, never task titles. An unfinished dependency always wins.
const queueFor = (task: WorkItem): WorkQueue => {
  if (task.Blockers.length || /\bblocked\b/i.test(task.StageName))
    return "blocked";
  if (/\breview\b/i.test(task.StageName)) return "review";
  return "actionable";
};

export const groupWork = (tasks: WorkItem[], sort: WorkSearch["sort"]) => {
  const queues: Record<WorkQueue, WorkItem[]> = {
    actionable: [],
    blocked: [],
    review: [],
  };
  const projects = new Map<
    number,
    { project: WorkItem["Project"]; count: number }
  >();
  for (const task of tasks) {
    queues[queueFor(task)].push(task);
    const project = task.Project;
    const entry = projects.get(project.ID);
    if (entry) entry.count++;
    else projects.set(project.ID, { project, count: 1 });
  }

  // The API orders by priority, then oldest first. A stable sort keeps that
  // priority order for tasks created in the same second.
  if (sort === "age") {
    for (const queue of Object.values(queues)) {
      queue.sort((a, b) => {
        if (!a.TimeCreated) return b.TimeCreated ? 1 : 0;
        return b.TimeCreated ? a.TimeCreated.localeCompare(b.TimeCreated) : -1;
      });
    }
  }

  return {
    queues,
    projects: [...projects.values()].sort(
      (a, b) =>
        b.count - a.count || a.project.Name.localeCompare(b.project.Name),
    ),
  };
};
