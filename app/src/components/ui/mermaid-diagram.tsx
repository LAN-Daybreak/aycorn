import { useEffect, useId, useState } from "react";
import { AlertCircleIcon } from "lucide-react";
import { useTheme } from "next-themes";
import { Skeleton } from "@/components/ui/skeleton";

type MermaidAPI = typeof import("mermaid").default;

type RenderState = {
  key: string;
  svg: string | null;
  error: string | null;
};

let mermaidPromise: Promise<MermaidAPI> | null = null;
let renderCounter = 0;

const loadMermaid = (): Promise<MermaidAPI> => {
  if (!mermaidPromise) {
    mermaidPromise = import("mermaid").then((mod) => mod.default);
  }
  return mermaidPromise;
};

const cleanupMermaidTempNode = (id: string) => {
  if (typeof document === "undefined") return;
  const stray = document.getElementById(`d${id}`) ?? document.getElementById(id);
  if (stray && stray.parentElement === document.body) {
    stray.remove();
  }
};

export function MermaidDiagram({ code }: { code: string }) {
  const reactId = useId();
  const { resolvedTheme } = useTheme();
  const isDark = resolvedTheme === "dark";

  const trimmed = code.trim();
  const renderKey = `${isDark ? "dark" : "light"}:${trimmed}`;
  const [state, setState] = useState<RenderState | null>(null);

  useEffect(() => {
    if (!trimmed) return;

    let cancelled = false;
    const safePrefix = reactId.replace(/[^a-zA-Z0-9_-]/g, "");
    const renderId = `aycorn-mermaid-${safePrefix}-${++renderCounter}`;

    const run = async () => {
      try {
        const mermaid = await loadMermaid();
        if (cancelled) return;

        mermaid.initialize({
          startOnLoad: false,
          securityLevel: "strict",
          theme: isDark ? "dark" : "default",
          suppressErrorRendering: true,
        });

        const result = await mermaid.render(renderId, trimmed);
        if (cancelled) return;

        setState({ key: renderKey, svg: result.svg, error: null });
      } catch (err) {
        cleanupMermaidTempNode(renderId);
        if (cancelled) return;
        const message =
          err instanceof Error && err.message
            ? err.message
            : "Unable to render Mermaid diagram.";
        setState({ key: renderKey, svg: null, error: message });
      }
    };

    void run();

    return () => {
      cancelled = true;
      cleanupMermaidTempNode(renderId);
    };
  }, [trimmed, isDark, reactId, renderKey]);

  if (!trimmed) {
    return (
      <div className="flex items-center justify-center rounded-md border border-dashed border-border bg-background/60 px-4 py-8 text-sm text-muted-foreground">
        Empty Mermaid diagram — switch to Code to write a diagram.
      </div>
    );
  }

  const current = state?.key === renderKey ? state : null;

  if (!current) {
    return (
      <div className="flex flex-col gap-2 p-6">
        <Skeleton className="h-32 w-full rounded-md" />
      </div>
    );
  }

  if (current.error) {
    return (
      <div
        role="alert"
        className="flex items-start gap-2.5 rounded-md border border-destructive/40 bg-destructive/10 p-4 text-sm text-destructive"
      >
        <AlertCircleIcon className="mt-0.5 size-4 shrink-0" />
        <div className="min-w-0 flex-1 space-y-1">
          <p className="font-medium">Mermaid syntax error</p>
          <pre className="whitespace-pre-wrap break-words font-mono text-xs opacity-90">
            {current.error}
          </pre>
        </div>
      </div>
    );
  }

  return (
    <div
      className="flex justify-center overflow-x-auto p-6 pt-9 [&_svg]:h-auto [&_svg]:max-w-full"
      dangerouslySetInnerHTML={{ __html: current.svg ?? "" }}
    />
  );
}
