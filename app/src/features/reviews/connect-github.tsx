import { useEffect, useRef, useState, type FormEvent } from "react";
import { ExternalLink, GitPullRequest, LoaderCircle } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { identify } from "./github";
import type { GitHubSession } from "./session";

export function ConnectGitHub({
  connect,
}: {
  connect: (session: GitHubSession) => void;
}) {
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const pending = useRef<AbortController | null>(null);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => () => pending.current?.abort(), []);

  async function submit(e: FormEvent) {
    e.preventDefault();
    const token = input.current?.value.trim();
    if (!token || busy) return;
    const controller = new AbortController();
    pending.current = controller;
    setError("");
    setBusy(true);
    try {
      const login = await identify(token, controller.signal);
      if (!controller.signal.aborted)
        connect({ login, token, id: crypto.randomUUID() });
    } catch (e) {
      if (!controller.signal.aborted)
        setError(e instanceof Error ? e.message : "Could not reach GitHub.");
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }

  return (
    <section className="mx-auto my-8 max-w-lg rounded-xl border bg-card p-6 text-sm text-card-foreground shadow-xs">
      <div className="mb-4 inline-flex rounded-lg bg-primary/10 p-2.5 text-primary">
        <GitPullRequest className="size-5" />
      </div>
      <h2 className="text-lg font-semibold">GitHub Reviews</h2>
      <p className="mt-1 mb-5 text-muted-foreground">
        See review requests, replies to your comments and failing checks across
        this project’s repositories. Link a pull request to an Aycorn task to
        follow it through merge.
      </p>
      {window.isSecureContext ? (
        <form
          className="flex flex-col gap-3"
          onSubmit={submit}
          autoComplete="off"
        >
          <label className="font-medium" htmlFor="github-key">
            Read-only GitHub token
          </label>
          <Input
            ref={input}
            id="github-key"
            type="password"
            autoComplete="off"
            spellCheck={false}
            required
            readOnly={busy}
            placeholder="github_pat_…"
          />
          <p className="text-xs leading-relaxed text-muted-foreground">
            <a
              className="inline-flex items-center gap-1 text-primary hover:underline"
              href="https://github.com/settings/personal-access-tokens/new"
              target="_blank"
              rel="noreferrer"
            >
              Create a fine-grained token <ExternalLink className="size-3" />
            </a>{" "}
            for selected repositories. Allow read access to pull requests,
            contents, checks and commit statuses where available.
          </p>
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
          <div className="flex gap-2">
            <Button type="submit" disabled={busy}>
              {busy && <LoaderCircle className="animate-spin" />}
              {busy ? "Connecting…" : "Connect GitHub"}
            </Button>
            {busy && (
              <Button
                type="button"
                variant="ghost"
                onClick={() => {
                  pending.current?.abort();
                  setBusy(false);
                }}
              >
                Cancel
              </Button>
            )}
          </div>
        </form>
      ) : (
        <p role="alert">
          Open Aycorn over HTTPS or localhost to connect GitHub securely.
        </p>
      )}
      <p className="mt-5 border-t pt-4 text-xs leading-relaxed text-muted-foreground">
        Your token goes directly to GitHub and stays in this tab’s memory until
        you refresh, disconnect or sign out. Aycorn never posts reviews or
        merges pull requests.
      </p>
    </section>
  );
}
