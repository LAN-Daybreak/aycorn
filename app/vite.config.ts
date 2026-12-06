import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import fs from "fs";
import path from "path";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";

const VIRTUAL_LUCIDE_ICONS = "virtual:lucide-icons";
const RESOLVED_LUCIDE_ICONS = `\0${VIRTUAL_LUCIDE_ICONS}`;

// Expose Lucide's icon names, aliases, and a single lazy-loaded icon bundle
// without importing `lucide-react/dynamic` (which forces Vite to emit ~1,660
// individual icon chunks and slows down both Vite and tsc).
const lucideIcons = (): Plugin => ({
  name: "lucide-icons",
  resolveId(id) {
    if (id === VIRTUAL_LUCIDE_ICONS) return RESOLVED_LUCIDE_ICONS;
  },
  load(id) {
    if (id !== RESOLVED_LUCIDE_ICONS) return;
    const importsFile = path.resolve(
      __dirname,
      "node_modules/lucide-react/dist/esm/dynamicIconImports.js",
    );
    const src = fs.readFileSync(importsFile, "utf8");
    const canonical: string[] = [];
    const aliases: Record<string, string> = {};
    for (const [, name, target] of src.matchAll(
      /^\s*["']([a-z0-9-]+)["']\s*:\s*\(\)\s*=>\s*import\(["']\.\/icons\/([a-z0-9-]+)\.js["']\)/gm,
    )) {
      if (name === target) canonical.push(name);
      else aliases[name] = target;
    }
    return [
      `export const iconNames = ${JSON.stringify(canonical)};`,
      `export const iconAliases = ${JSON.stringify(aliases)};`,
      `export const loadLucideIcons = () => import("lucide-react/dist/esm/icons/index.js");`,
    ].join("\n");
  },
});

export default defineConfig(({ command, mode }) => ({
  plugins: [
    tanstackRouter({
      target: "react",
      autoCodeSplitting: true,
    }),
    react(),
    tailwindcss(),
    lucideIcons(),
    {
      name: "apple-touch-icon",
      transformIndexHtml() {
        const isDev = command === "serve" || mode === "development";
        return [{ tag: "link", attrs: { rel: "apple-touch-icon", href: isDev ? "/apple-touch-icon-dev.png" : "/apple-touch-icon.png" }, injectTo: "head" }];
      },
    },
  ],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  build: {
    outDir: "../server/ui/dist",
    emptyOutDir: true,
    reportCompressedSize: false,
  },
  server: {
    // In dev, Vite serves the frontend and proxies backend endpoints to Go.
    // The target port matches the Go server default (8000) or $AYCORN_PORT if set.
    proxy: {
      "/api": `http://localhost:${process.env.AYCORN_PORT ?? 8000}`,
      "/mcp": `http://localhost:${process.env.AYCORN_PORT ?? 8000}`,
      "/.well-known": `http://localhost:${process.env.AYCORN_PORT ?? 8000}`,
      "/oauth/register": `http://localhost:${process.env.AYCORN_PORT ?? 8000}`,
      "/oauth/token": `http://localhost:${process.env.AYCORN_PORT ?? 8000}`,
      "/oauth/revoke": `http://localhost:${process.env.AYCORN_PORT ?? 8000}`,
    },
  },
}));
