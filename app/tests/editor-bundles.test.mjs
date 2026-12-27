import assert from "node:assert/strict";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { build } from "vite";

test("Project and Upcoming keep the editors out of their initial bundles", async () => {
  const { output } = await build({
    root: fileURLToPath(new URL("../", import.meta.url)),
    build: { write: false },
    logLevel: "error",
  });
  const chunks = output.filter((file) => file.type === "chunk");
  const byName = new Map(chunks.map((chunk) => [chunk.fileName, chunk]));

  // Follow static imports only. A route can share an editor dependency with
  // the application entry even when the route itself imports it lazily.
  const initial = new Set();
  const visit = (chunk) => {
    if (initial.has(chunk)) return;
    initial.add(chunk);
    for (const name of chunk.imports) visit(byName.get(name));
  };
  chunks.filter((chunk) => chunk.isEntry).forEach(visit);
  for (const route of ["project.$projectId", "upcoming"]) {
    const component = chunks.find((chunk) =>
      chunk.facadeModuleId?.includes(`/routes/${route}.tsx?tsr-split=component`),
    );
    assert.ok(component, `Missing route bundle for ${route}`);
    visit(component);
  }

  for (const file of [
    "/features/task/task-editor-drawer.tsx",
    "/features/task/use-task-editor-actions.ts",
    "/features/documents/documents-view.tsx",
    "/features/editor/rich-editor.tsx",
  ]) {
    const owner = chunks.find((chunk) =>
      chunk.moduleIds.some((id) => id.endsWith(file)),
    );
    assert.ok(owner, `Missing module ${file}`);
    assert.ok(!initial.has(owner), `${file} loads before opening an editor`);
  }
});
