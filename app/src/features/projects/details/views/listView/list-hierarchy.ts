import type { ChecklistTask } from "@/types/types";
import type { TaskLinkIndex } from "@/features/task/relationships/project-task-links";

export type ListRow = {
  task: ChecklistTask;
  parentId: number | undefined;
  depth: number;
  expanded: boolean | undefined;
};

export const buildListRows = (
  tasks: ChecklistTask[],
  links: TaskLinkIndex,
  collapsedIds: readonly number[],
  editingId?: number,
) => {
  const ids = new Set(tasks.map((task) => task.ID));
  const parents = new Map<number, number>();
  // A task can have several parents, including ones in other projects. Pick
  // one visible parent independently of the current sort, skipping cycles.
  for (const [id, { parentIds }] of links) {
    if (!ids.has(id)) continue;
    for (const parentId of parentIds) {
      if (!ids.has(parentId)) continue;
      let ancestor: number | undefined = parentId;
      while (ancestor !== undefined && ancestor !== id) {
        ancestor = parents.get(ancestor);
      }
      if (ancestor === id) continue;
      parents.set(id, parentId);
      break;
    }
  }

  // A new link can move the open editor beneath a collapsed ancestor.
  // Keep it mounted until the drawer closes without changing saved preferences.
  const collapsed = new Set(collapsedIds);
  let ancestor = editingId === undefined ? undefined : parents.get(editingId);
  while (ancestor !== undefined) {
    collapsed.delete(ancestor);
    ancestor = parents.get(ancestor);
  }

  // Group after sorting so both roots and siblings retain the chosen order.
  const children = new Map<number | undefined, ChecklistTask[]>();
  for (const task of tasks) {
    const parent = parents.get(task.ID);
    const siblings = children.get(parent);
    if (siblings) siblings.push(task);
    else children.set(parent, [task]);
  }

  const rows: ListRow[] = [];
  const stack = (children.get(undefined) ?? [])
    .map((task) => ({ task, depth: 0 }))
    .reverse();
  while (stack.length) {
    const { task, depth } = stack.pop()!;
    const nested = children.get(task.ID);
    const expanded = nested ? !collapsed.has(task.ID) : undefined;
    rows.push({ task, parentId: parents.get(task.ID), depth, expanded });
    if (nested && expanded) {
      for (let i = nested.length - 1; i >= 0; i--) {
        stack.push({ task: nested[i], depth: depth + 1 });
      }
    }
  }
  return rows;
};

// Dragging changes order only. Project each move onto its sibling group so
// collapsed tasks keep their rank slots and a drop never rewrites links.
export const reorderListRows = (
  tasks: ChecklistTask[],
  rows: ListRow[],
  moving: Set<number>,
  overId: number,
) => {
  const byId = new Map(rows.map((row) => [row.task.ID, row]));
  const siblings = new Map<number | undefined, ChecklistTask[]>();
  for (const { task, parentId } of rows) {
    const group = siblings.get(parentId) ?? [];
    group.push(task);
    siblings.set(parentId, group);
  }

  // Dropping on a descendant of a sibling targets that sibling. Walk only
  // the drop path so selected children travel with a selected parent.
  const slots = new Map(tasks.map((task, i) => [task.ID, i]));
  const next = tasks.slice();
  let target = byId.get(overId);
  while (target) {
    if (moving.has(target.task.ID)) return tasks;
    const group = siblings.get(target.parentId)!;
    const block = group.filter((task) => moving.has(task.ID));
    if (block.length) {
      const rest = group.filter((task) => !moving.has(task.ID));
      const down = group.indexOf(block[0]) < group.indexOf(target.task);
      const insert = rest.indexOf(target.task) + (down ? 1 : 0);
      rest.splice(insert, 0, ...block);
      group.forEach((task, i) => {
        next[slots.get(task.ID)!] = rest[i];
      });
    }
    target =
      target.parentId === undefined ? undefined : byId.get(target.parentId);
  }
  return next;
};
