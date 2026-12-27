import assert from "node:assert/strict";
import { test } from "node:test";
import { createEditorSaveQueue } from "../src/features/editor/editor-save-queue.ts";

test("mount normalization is clean and a rejected body stays retryable on close", async () => {
  const queue = createEditorSaveQueue(7);
  const requests = [];
  const save = (body) =>
    queue.save("body", body, async (id) => {
      requests.push([id, body]);
      if (requests.length === 1) throw new Error("offline");
    });
  queue.setBaseline("body", "normalized");
  save("normalized");
  assert.equal(await queue.flush(), true);
  assert.deepEqual(requests, []);

  save("typed");
  assert.equal(await queue.flush(), false);
  assert.equal(queue.getStatus(), "error");
  assert.equal(requests.length, 1);

  // No additional change event is needed to retry.
  assert.equal(await queue.flush(), true);
  assert.equal(queue.getStatus(), "idle");
  save("typed");
  assert.equal(await queue.flush(), true);
  assert.deepEqual(requests, [
    [7, "typed"],
    [7, "typed"],
  ]);
});

test("adjacent edits coalesce while an older request is unresolved", async () => {
  const queue = createEditorSaveQueue(10);
  const first = Promise.withResolvers();
  const last = Promise.withResolvers();
  const sent = [];
  const edit = (body) =>
    queue.save("body", body, () => {
      sent.push(body);
      return sent.length === 1 ? first.promise : last.promise;
    });

  edit("a");
  edit("ab");
  edit("abc");
  edit("abc");
  const closing = queue.flush();
  const navigating = queue.flush();
  assert.deepEqual(sent, ["a"]);
  first.resolve();
  await Promise.resolve();
  assert.deepEqual(sent, ["a", "abc"]);
  assert.equal(queue.getStatus(), "saving");
  last.reject(new Error("offline"));
  assert.equal(await closing, false);
  assert.equal(await navigating, false);
  assert.equal(queue.latest("body"), "abc");
  assert.equal(queue.getStatus(), "error");
});

test("an undo back to the original text still supersedes an in-flight PUT", async () => {
  const queue = createEditorSaveQueue(11);
  const first = Promise.withResolvers();
  const sent = [];
  queue.setBaseline("body", "original");
  queue.save("body", "edit", () => first.promise);
  queue.save("body", "original", async () => sent.push("original"));
  first.resolve();
  assert.equal(await queue.flush(), true);
  assert.deepEqual(sent, ["original"]);
});

test("close captures a focused title and keystrokes still inside the debounce window", async () => {
  const queue = createEditorSaveQueue(12);
  const titleSave = Promise.withResolvers();
  const sent = [];
  let text = "body";
  const capture = () => {
    const body = text;
    queue.save("title", "new title", () => {
      sent.push("new title");
      return titleSave.promise;
    });
    queue.save("body", body, async () => sent.push(body));
  };
  const closing = queue.flush(capture);
  assert.deepEqual(sent, ["new title"]);
  text = "body edited while waiting";
  titleSave.resolve();
  assert.equal(await closing, true);
  assert.deepEqual(sent, ["new title", "body", "body edited while waiting"]);
});

test("failure of one field preserves its draft without blocking or repeating another field", async () => {
  const queue = createEditorSaveQueue(13);
  const sent = [];
  queue.save("title", "new title", async () => {
    sent.push("title");
    if (sent.length === 1) throw new Error("failed");
  });
  queue.save("body", "edited", async () => sent.push("body"));
  assert.equal(await queue.flush(), false);
  assert.equal(queue.latest("title"), "new title");
  assert.equal(await queue.flush(), true);
  assert.deepEqual(sent, ["title", "body", "title"]);
});

test("late failure of a superseded save cannot replace newer text or another item's status", async () => {
  const older = createEditorSaveQueue(14);
  const newer = createEditorSaveQueue(15);
  const first = Promise.withResolvers();
  const sent = [];
  older.save("body", "a", () => first.promise);
  older.save("body", "ab", async (id) => sent.push([id, "ab"]));
  newer.save("body", "other", async (id) => sent.push([id, "other"]));
  assert.equal(await newer.flush(), true);
  assert.equal(older.getStatus(), "saving");

  first.reject(new Error("late failure"));
  assert.equal(await older.flush(), true);
  assert.deepEqual(sent, [
    [15, "other"],
    [14, "ab"],
  ]);
  assert.equal(older.latest("body"), "ab");
  assert.equal(newer.latest("body"), "other");
  assert.equal(newer.getStatus(), "idle");
});

test("a closed editor or invalidated login cannot start another write", async () => {
  const closed = createEditorSaveQueue(0);
  const sent = [];
  closed.save("body", "ignored", async (id) => sent.push(id));
  assert.equal(await closed.flush(), true);

  let current = true;
  const queue = createEditorSaveQueue(16, () => current);
  const first = Promise.withResolvers();
  queue.save("title", "title", () => first.promise);
  queue.save("body", "queued", async (id) => sent.push(id));
  current = false;
  first.resolve();
  assert.equal(await queue.flush(), false);
  assert.deepEqual(sent, []);
});
