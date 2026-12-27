import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { test } from "node:test";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

// Resolve the application's TS alias for the two mutation hooks under node:test.
const aliases = registerHooks({
  resolve(specifier, context, next) {
    if (specifier.startsWith("@/")) {
      specifier = new URL(`../src/${specifier.slice(2)}.ts`, import.meta.url)
        .href;
    }
    return next(specifier, context);
  },
});
const { useTaskMutation } = await import("../src/queries/useTaskMutation.ts");
const { useDocumentMutations } =
  await import("../src/features/documents/queries/useDocumentMutations.ts");
aliases.deregister();

// Run real TanStack mutations with a fresh in-memory cache and mocked HTTP.
const mountMutations = (client, useMutations) => {
  let result;
  function Probe() {
    result = useMutations();
    return null;
  }
  renderToStaticMarkup(
    createElement(QueryClientProvider, { client }, createElement(Probe)),
  );
  return result;
};

test("a false task body acknowledgement leaves both caches unchanged until retry", async (t) => {
  const client = new QueryClient();
  const { updateBody } = mountMutations(client, () => useTaskMutation(1, 2));
  const body = [{ type: "p", children: [{ text: "edited" }] }];
  client.setQueryData(["task", 2], { ID: 2, Name: "Task", Body: [] });
  client.setQueryData(["taskBody", 2], []);
  let acknowledged = false;
  t.mock.method(globalThis, "fetch", async (url, init) => {
    assert.equal(url, "/api/task/body/2");
    assert.deepEqual(JSON.parse(init.body), body);
    return Response.json(acknowledged);
  });
  const save = () => updateBody.mutateAsync({ taskId: 2, body });
  await assert.rejects(save(), /Task body not saved/);
  assert.deepEqual(client.getQueryData(["taskBody", 2]), []);
  assert.deepEqual(client.getQueryData(["task", 2]).Body, []);
  acknowledged = true;
  await save();
  assert.deepEqual(client.getQueryData(["taskBody", 2]), body);
  assert.deepEqual(client.getQueryData(["task", 2]), {
    ID: 2,
    Name: "Task",
    Body: body,
  });
});

test("two editors serialize full-document responses without delaying other IDs", async (t) => {
  const client = new QueryClient();
  const editor = (id) =>
    mountMutations(client, () => useDocumentMutations(1, id));
  const first = editor(3);
  const second = editor(3);
  const other = editor(4);
  const titleResponse = Promise.withResolvers();
  const sent = [];
  t.mock.method(globalThis, "fetch", async (url) => {
    sent.push(url);
    if (url === "/api/document/3") return titleResponse.promise;
    if (url === "/api/document/4")
      return Response.json({ id: 4, project: 1, title: "Other" });
    return Response.json({
      id: 3,
      project: 1,
      title: "Edited",
      markdown: "latest",
    });
  });
  const title = first.updateMetadata.mutateAsync({
    documentId: 3,
    title: "Edited",
  });
  const body = second.updateBody.mutateAsync({
    documentId: 3,
    body: [],
    markdown: "latest",
  });
  await other.updateMetadata.mutateAsync({ documentId: 4, title: "Other" });
  assert.deepEqual(sent, ["/api/document/3", "/api/document/4"]);
  titleResponse.resolve(
    Response.json({ id: 3, project: 1, title: "Edited", markdown: "old" }),
  );
  await Promise.all([title, body]);
  assert.equal(sent.at(-1), "/api/document/3/body");
  assert.equal(client.getQueryData(["document", 3]).markdown, "latest");
  assert.equal(client.getQueryData(["document", 4]).title, "Other");
});

test("a late detail refetch cannot undo an acknowledged document write", async (t) => {
  const client = new QueryClient();
  const { updateBody } = mountMutations(client, () =>
    useDocumentMutations(1, 5),
  );
  const key = ["document", 5];
  const original = { id: 5, project: 1, title: "Title", markdown: "old" };
  client.setQueryData(key, original);
  const response = Promise.withResolvers();
  const refetch = client
    .fetchQuery({ queryKey: key, queryFn: () => response.promise })
    .catch(() => {});
  t.mock.method(globalThis, "fetch", async () =>
    Response.json({ ...original, markdown: "new" }),
  );

  await updateBody.mutateAsync({ documentId: 5, body: [], markdown: "new" });
  response.resolve(original);
  await refetch;
  assert.equal(client.getQueryData(key).markdown, "new");
});
