import { spawn } from "node:child_process";
import path from "node:path";
import { fileURLToPath } from "node:url";

const appDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

const run = (script, args) =>
  new Promise((resolve) => {
    const child = spawn(
      process.execPath,
      [path.join(appDir, script), ...args],
      { cwd: appDir, stdio: "inherit" },
    );
    child.on("close", (code, signal) => {
      resolve(code ?? (signal ? 1 : 0));
    });
    child.on("error", (err) => {
      console.error(err);
      resolve(1);
    });
  });

// TypeScript (`noEmit: true`) and Vite bundling are independent, so run them concurrently.
const codes = await Promise.all([
  run("node_modules/typescript/bin/tsc", ["-b"]),
  run("node_modules/vite/bin/vite.js", ["build"]),
]);

process.exit(codes.find((c) => c !== 0) ?? 0);
