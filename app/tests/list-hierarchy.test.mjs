import assert from "node:assert/strict";
import { test } from "node:test";
import {
  buildListRows,
  reorderListRows,
} from "../src/features/projects/details/views/listView/list-hierarchy.ts";
import { indexTaskLinks } from "../src/features/task/relationships/project-task-links.ts";

const tasks = (...ids) => ids.map((ID) => ({ ID }));
const link = (FromTask, ToTask, Behavior = "subtask", IsDone = false) => ({
  FromTask,
  ToTask,
  Behavior,
  IsDone,
});
const layout = (rows) => rows.map(({ task, depth }) => [task.ID, depth]);

test("parents keep their position among roots and siblings keep their sort order", () => {
  const links = indexTaskLinks([
    link(3, 1),
    link(2, 1, "subtask", true),
    link(2, 1, "subtask", true),
    link(4, 2),
    link(5, 1, "blocking"),
  ]);
  const ordered = tasks(4, 5, 2, 1, 3);
  const rows = buildListRows(ordered, links, []);
  assert.deepEqual(layout(rows), [
    [5, 0],
    [1, 0],
    [2, 1],
    [4, 2],
    [3, 1],
  ]);
  assert.deepEqual(links.get(1), {
    parentIds: new Set(),
    total: 2,
    done: 1,
    blockers: 1,
  });
  assert.deepEqual(layout(buildListRows(ordered, links, [1])), [
    [5, 0],
    [1, 0],
  ]);
  assert.deepEqual(
    layout(buildListRows(ordered, links, [1, 2], 4)),
    layout(rows),
  );
  assert.deepEqual(layout(buildListRows(tasks(4, 2), links, [1])), [
    [2, 0],
    [4, 1],
  ]);
});

test("multiple parents, duplicates and cycles never duplicate or lose a row", () => {
  const links = indexTaskLinks([
    link(1, 99),
    link(1, 2),
    link(1, 3),
    link(1, 2),
    link(2, 3),
    link(3, 1),
  ]);
  const rows = buildListRows(tasks(1, 2, 3), links, []);
  const reverse = buildListRows(tasks(3, 2, 1), links, []);
  assert.deepEqual(layout(rows), layout(reverse));
  assert.deepEqual(rows.map(({ task }) => task.ID).sort(), [1, 2, 3]);
  assert.equal(rows.filter(({ depth }) => depth === 0).length, 1);
});

test("dragging changes only sibling ranks, even with hidden or interleaved children", () => {
  const links = indexTaskLinks([link(2, 1), link(3, 1), link(4, 1)]);
  const manual = tasks(2, 1, 3, 5, 4);
  const rows = buildListRows(manual, links, []);
  assert.deepEqual(
    reorderListRows(manual, rows, new Set([2]), 4),
    tasks(3, 1, 4, 5, 2),
  );
  assert.deepEqual(
    reorderListRows(manual, rows, new Set([3, 4]), 2),
    tasks(3, 1, 4, 5, 2),
  );
  const folded = buildListRows(manual, links, [1]);
  assert.deepEqual(
    reorderListRows(manual, folded, new Set([1]), 5),
    tasks(2, 5, 3, 1, 4),
  );
});

test("multi-drag can reach the last sibling and never scrambles a moving subtree", () => {
  const links = indexTaskLinks([
    link(11, 1),
    link(12, 1),
    link(13, 1),
    link(21, 2),
  ]);
  const manual = tasks(1, 11, 12, 13, 2, 21, 3);
  const rows = buildListRows(manual, links, []);
  const move = (ids, target) =>
    reorderListRows(manual, rows, new Set(ids), target);
  assert.deepEqual(move([11, 12], 13), tasks(1, 13, 11, 12, 2, 21, 3));
  assert.deepEqual(move([1, 2], 3), tasks(3, 11, 12, 13, 1, 21, 2));
  assert.deepEqual(move([1, 11], 3), tasks(2, 11, 12, 13, 3, 21, 1));
  assert.deepEqual(move([3], 21), tasks(1, 11, 12, 13, 3, 21, 2));
  assert.deepEqual(move([1, 3], 3), manual);
  assert.deepEqual(move([1, 11], 12), manual);
});
