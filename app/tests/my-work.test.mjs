import assert from "node:assert/strict";
import { test } from "node:test";
import {
  groupWork,
  parseWorkSearch,
} from "../src/features/my-work/work-queue.ts";

const task = (ID, StageName, overrides = {}) => ({
  ID,
  Name: "Review the draft",
  StageName,
  Project: { ID: 1, Name: "Design" },
  Blockers: [],
  TimePlannedStart: null,
  ...overrides,
});

test("each open task has one queue, even when a dependency blocks review", () => {
  const tasks = [
    task(1, "Open"),
    task(2, "Code Review", { Blockers: [{ ID: 1 }] }),
    task(3, "In review"),
    task(4, "Preview", { Project: { ID: 2, Name: "Design" } }),
    task(5, "BLOCKED"),
    task(6, "Review"),
  ];
  const { queues, projects } = groupWork(tasks);
  assert.deepEqual(
    queues.actionable.map((t) => t.ID),
    [1, 4],
  );
  assert.deepEqual(
    queues.blocked.map((t) => t.ID),
    [2, 5],
  );
  assert.deepEqual(
    queues.review.map((t) => t.ID),
    [3, 6],
  );
  assert.deepEqual(
    projects.map(({ project, count }) => [project.ID, count]),
    [
      [1, 5],
      [2, 1],
    ],
  );
});

test("oldest first uses creation dates, preserves priority ties and leaves the query cache intact", () => {
  const tasks = [
    task(1, "Doing", { TimeCreated: "2026-02-01T12:00:00Z" }),
    task(2, "Doing", { TimeCreated: null }),
    task(3, "Open", { TimeCreated: "2026-01-01T10:00:00Z" }),
    task(4, "Open", { TimeCreated: "2026-01-01T10:00:00Z" }),
  ];
  const sorted = groupWork(tasks, "age").queues.actionable;
  assert.deepEqual(
    sorted.map((t) => t.ID),
    [3, 4, 1, 2],
  );
  assert.deepEqual(
    groupWork(tasks).queues.actionable.map((t) => t.ID),
    [1, 2, 3, 4],
  );
});

test("work links keep free-text names and ignore invalid or legacy search parameters", () => {
  assert.deepEqual(
    parseWorkSearch({ assignee: "  QA + Ops ", sort: "age", queue: "review" }),
    {
      assignee: "QA + Ops",
      sort: "age",
      queue: "review",
    },
  );
  assert.deepEqual(
    parseWorkSearch({ assignee: ["Casey"], sort: true, queue: "all" }),
    parseWorkSearch({}),
  );
  assert.deepEqual(
    parseWorkSearch({ assignee: "  ", range: "90d" }),
    parseWorkSearch({}),
  );
});
