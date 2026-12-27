import { useContext, useState, type FormEvent } from "react";
import { useQueries } from "@tanstack/react-query";
import { GitPullRequest, Plus, RefreshCw, Search, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useAuthMeQuery } from "@/features/auth/queries/useAuthQuery";
import { useProjectDetailsQuery } from "@/features/projects/queries/useProjects";
import { EMPTY_FILTERS } from "@/features/task-filters/task-filters";
import { useLocalStorage } from "@/hooks/useLocalStorage";
import { cn } from "@/lib/utils";
import { ConnectGitHub } from "./connect-github";
import { loadReviews, parseSource } from "./github";
import { ReviewRow, type ReviewItem } from "./review-row";
import { reviewStatus } from "./review-status";
import { GitHubContext, type GitHubSession } from "./session";

type Source = {
  repo: string;
  // A null task ID follows an explicit PR URL without a task association.
  links: Record<number, number | null>;
};

const groups = {
  All: () => true,
  "Needs me": (r: ReviewItem) => r.status.needsMe,
  Mine: (r: ReviewItem) => r.pr.viewerDidAuthor && r.pr.state === "OPEN",
  Waiting: (r: ReviewItem) =>
    ["Waiting", "With author"].includes(r.status.label),
  "Ready to verify": (r: ReviewItem) => r.status.label === "Ready to verify",
  Drafts: (r: ReviewItem) => r.pr.isDraft && r.pr.state === "OPEN",
  Finished: (r: ReviewItem) => r.pr.state !== "OPEN",
};
type Group = keyof typeof groups;

export default function ReviewsView({ projectId }: { projectId: number }) {
  const context = useContext(GitHubContext);
  const { data: user } = useAuthMeQuery();
  if (!context || !user) return null;
  const { session, setSession } = context;
  if (!session) return <ConnectGitHub connect={setSession} />;
  return (
    <ReviewQueue
      projectId={projectId}
      session={session}
      disconnect={() => setSession(null)}
      storageKey={`aycorn.reviews.${user.id}.${projectId}.${session.login}`}
    />
  );
}

function ReviewQueue({
  projectId,
  session,
  disconnect,
  storageKey,
}: {
  projectId: number;
  session: GitHubSession;
  disconnect: () => void;
  storageKey: string;
}) {
  const [sources, setSources] = useLocalStorage<Source[]>(storageKey, []);
  const [input, setInput] = useState("");
  const [message, setMessage] = useState("");
  const [search, setSearch] = useState("");
  const [group, setGroup] = useState<Group>("All");
  const { data } = useProjectDetailsQuery(projectId, EMPTY_FILTERS, true);
  const tasks = new Map(data?.Tasks.map((task) => [task.ID, task]));
  const results = useQueries({
    queries: sources.map(({ repo, links }) => {
      const numbers = Object.keys(links).map(Number);
      return {
        queryKey: ["github-reviews", session.id, repo, numbers],
        queryFn: ({ signal }: { signal: AbortSignal }) =>
          loadReviews(repo, session.token, signal, numbers),
        staleTime: 60_000,
        retry: false,
      };
    }),
  });

  function track(repo: string, number: number, taskId?: number | null) {
    const source = sources.find((s) => s.repo === repo);
    const links = { ...source?.links };
    if (taskId === undefined) delete links[number];
    else links[number] = taskId;
    if (Object.keys(links).length > 20) {
      setMessage(
        "Track up to 20 pull requests per repository. Remove a link to make room.",
      );
      return false;
    }
    setSources(
      source
        ? sources.map((s) => (s === source ? { repo, links } : s))
        : [...sources, { repo, links }],
    );
    setMessage("");
    return true;
  }

  function add(e: FormEvent) {
    e.preventDefault();
    const parsed = parseSource(input);
    if (!parsed)
      return setMessage(
        "Enter owner/repo, a GitHub repository URL or a pull request URL.",
      );
    const { repo, number } = parsed;
    const source = sources.find((s) => s.repo === repo);
    if (!source && sources.length >= 5)
      return setMessage("This project already has five repositories.");
    if (number) {
      if (source && number in source.links)
        return setMessage("Already tracking that pull request.");
      if (!track(repo, number, null)) return;
    } else {
      if (source) return setMessage("This repository is already in the queue.");
      setSources([...sources, { repo, links: {} }]);
    }
    setSearch(number ? `${repo}#${number}` : "");
    setGroup("All");
    setInput("");
    setMessage("");
  }

  function remove(source: Source) {
    if (
      Object.keys(source.links).length &&
      !window.confirm(
        `Remove ${source.repo} and its local pull request links? Your tasks will be unchanged.`,
      )
    )
      return;
    setSources(sources.filter((s) => s !== source));
    setMessage("");
    setSearch("");
    setGroup("All");
  }

  const refreshing = results.some((q) => q.isFetching);
  const loaded = results.some((q) => q.data && !q.isError);
  const items = results.flatMap((q, i) => {
    // Never show a cached private queue when a refresh loses access.
    if (!q.data || q.isError) return [];
    const { pulls, partial } = q.data;
    const branches = new Map(
      pulls
        .filter((p) => !p.isCrossRepository && p.state === "OPEN")
        .map((p) => [p.headRefName, p.number]),
    );
    return pulls.map((pr) => ({
      pr,
      repo: sources[i].repo,
      status: reviewStatus(pr, session.login, partial),
      parent: branches.get(pr.baseRefName),
    }));
  });
  const query = search.trim().toLowerCase();
  const matching = items.filter(({ pr, repo }) =>
    [
      `${repo}#${pr.number}`,
      pr.title,
      "@" + pr.author?.login,
      pr.headRefName,
      pr.baseRefName,
    ].some((value) => value.toLowerCase().includes(query)),
  );
  const visible = matching
    .filter(groups[group])
    .sort(
      (a, b) =>
        Number(b.status.needsMe) - Number(a.status.needsMe) ||
        Number(b.pr.state === "OPEN") - Number(a.pr.state === "OPEN") ||
        b.pr.updatedAt.localeCompare(a.pr.updatedAt),
    );

  return (
    <section
      className="mx-auto max-w-5xl space-y-4 pb-6 pr-1 text-sm"
      aria-label="GitHub Reviews"
    >
      <header className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="flex items-center gap-2 text-lg font-semibold">
            <GitPullRequest className="size-5" />
            GitHub Reviews
          </h2>
          <p className="mt-1 text-xs text-muted-foreground">
            Read-only · @{session.login} · Repositories and task links are local
            to this browser.
          </p>
        </div>
        <div className="flex gap-2">
          <Button
            size="sm"
            variant="outline"
            disabled={!sources.length || refreshing}
            onClick={() => results.forEach((q) => void q.refetch())}
          >
            <RefreshCw className={cn(refreshing && "animate-spin")} />
            {refreshing ? "Refreshing…" : "Refresh"}
          </Button>
          <Button size="sm" variant="ghost" onClick={disconnect}>
            Disconnect
          </Button>
        </div>
      </header>
      <div className="space-y-2 rounded-lg border bg-muted/20 p-3">
        <form onSubmit={add} className="flex gap-2">
          <Input
            aria-label="Repository or pull request URL"
            placeholder="owner/repo or GitHub PR URL"
            value={input}
            onChange={(e) => setInput(e.target.value)}
          />
          <Button disabled={!input.trim()}>
            <Plus />
            Add
          </Button>
        </form>
        {message && (
          <p role="alert" className="text-destructive">
            {message}
          </p>
        )}
        {!sources.length && (
          <p className="text-xs text-muted-foreground">
            Add up to five repositories to see open PRs. Paste a PR URL to keep
            following it after it closes.
          </p>
        )}
        {sources.map((source, i) => {
          const q = results[i];
          return (
            <div key={source.repo} className="space-y-1 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <strong className="break-all">{source.repo}</strong>
                <span className="text-muted-foreground">
                  {q.isError
                    ? "Refresh failed"
                    : q.dataUpdatedAt
                      ? "Refreshed " +
                        new Date(q.dataUpdatedAt).toLocaleString()
                      : "Loading…"}
                </span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  className="ml-auto size-6"
                  onClick={() => remove(source)}
                  aria-label={"Remove " + source.repo}
                >
                  <X />
                </Button>
              </div>
              {q.error && (
                <p role="alert" className="text-destructive">
                  {q.error.message}
                </p>
              )}
              {!q.isError && q.data?.truncated && (
                <p>
                  Showing the first 100 open PRs by update time, plus tracked
                  PRs.
                </p>
              )}
              {!q.isError && q.data?.partial && (
                <p role="status">
                  GitHub returned partial data. Check repository permissions.
                </p>
              )}
              {!q.isError &&
                q.data?.unavailable.map((n) => (
                  <p key={n}>
                    #{n} unavailable.{" "}
                    <button
                      className="underline"
                      onClick={() => track(source.repo, n)}
                    >
                      Remove link
                    </button>
                  </p>
                ))}
            </div>
          );
        })}
      </div>
      {loaded && (
        <>
          <div className="relative">
            <Search className="absolute top-2.5 left-3 size-4 text-muted-foreground" />
            <Input
              type="search"
              className="pl-9"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Find by title, author, branch, repository or #number"
              aria-label="Search pull requests"
            />
          </div>
          <div
            className="flex flex-wrap gap-1"
            role="group"
            aria-label="Filter pull requests"
          >
            {(Object.keys(groups) as Group[]).map((name) => (
              <Button
                size="sm"
                key={name}
                aria-pressed={group === name}
                variant={group === name ? "secondary" : "ghost"}
                className="gap-1.5 text-xs"
                onClick={() => setGroup(name)}
              >
                {name}
                <span className="text-muted-foreground tabular-nums">
                  {matching.filter(groups[name]).length}
                </span>
              </Button>
            ))}
          </div>
          {visible.length ? (
            <ul className="divide-y rounded-xl border bg-card text-card-foreground">
              {visible.map((item) => {
                const { repo, pr } = item;
                const links = sources.find((s) => s.repo === repo)!.links;
                return (
                  <ReviewRow
                    key={repo + "#" + pr.number}
                    item={item}
                    tasks={tasks}
                    taskId={links[pr.number] ?? undefined}
                    tracked={pr.number in links}
                    change={(id) => track(repo, pr.number, id)}
                  />
                );
              })}
            </ul>
          ) : (
            <div
              className="rounded-xl border border-dashed p-8 text-center text-muted-foreground"
              role="status"
            >
              {items.length ? (
                <>
                  <p>No pull requests match this view.</p>
                  <Button
                    variant="link"
                    onClick={() => {
                      setGroup("All");
                      setSearch("");
                    }}
                  >
                    Clear filters
                  </Button>
                </>
              ) : (
                "No open or tracked pull requests in the returned results."
              )}
            </div>
          )}
        </>
      )}
    </section>
  );
}
