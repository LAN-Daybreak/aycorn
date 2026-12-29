import {
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
} from "react";
import { useQueries } from "@tanstack/react-query";
import { formatDistanceToNow } from "date-fns";
import {
  AlertCircle,
  ExternalLink,
  FolderGit2,
  GitPullRequest,
  LogOut,
  Plus,
  X,
} from "lucide-react";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useAuthMeQuery } from "@/features/auth/queries/useAuthQuery";
import { useProjectDetailsQuery } from "@/features/projects/queries/useProjects";
import { EMPTY_FILTERS } from "@/features/task-filters/task-filters";
import { useLocalStorage } from "@/hooks/useLocalStorage";
import { ConnectGitHub } from "@/features/reviews/connect-github";
import { loadReviews, parseSource } from "@/features/reviews/github";
import {
  buildRepoGroups,
  countByGroup,
  countByRepo,
  type Group,
  type ReviewItem,
  type Source,
} from "@/features/reviews/review-queue";
import { ReviewRow } from "@/features/reviews/review-row";
import { reviewStatus } from "@/features/reviews/review-status";
import { ReviewToolbar } from "@/features/reviews/review-toolbar";
import { GitHubContext, type GitHubSession } from "@/features/reviews/session";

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
  const [selectedRepos, setSelectedRepos] = useState<string[]>([]);
  const [pendingRemove, setPendingRemove] = useState<Source | null>(null);
  const containerRef = useRef<HTMLElement>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);

  const { data } = useProjectDetailsQuery(projectId, EMPTY_FILTERS, true);
  const tasks = useMemo(
    () => new Map(data?.Tasks.map((task) => [task.ID, task])),
    [data],
  );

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

  // Prune any selected repository that was removed from sources.
  const activeSelectedRepos = useMemo(() => {
    if (!selectedRepos.length) return selectedRepos;
    const valid = new Set(sources.map((s) => s.repo));
    return selectedRepos.filter((repo) => valid.has(repo));
  }, [selectedRepos, sources]);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.metaKey || e.ctrlKey || e.altKey) return;
      const target = e.target as HTMLElement | null;
      if (
        target &&
        (target.tagName === "INPUT" ||
          target.tagName === "TEXTAREA" ||
          target.isContentEditable)
      ) {
        return;
      }
      if (searchInputRef.current) {
        e.preventDefault();
        searchInputRef.current.focus();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  const handleMoveFocus = useCallback(
    (direction: -1 | 1, current: HTMLElement) => {
      const root = containerRef.current;
      if (!root) return;
      const titles = Array.from(
        root.querySelectorAll<HTMLElement>("[data-review-title]"),
      );
      const index = titles.indexOf(current);
      if (index === -1) return;
      const next = titles[index + direction];
      next?.focus();
    },
    [],
  );

  const track = (repo: string, number: number, taskId?: number | null) => {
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
  };

  const add = (e: FormEvent) => {
    e.preventDefault();
    const parsed = parseSource(input);
    if (!parsed) {
      setMessage(
        "Enter owner/repo, a GitHub repository URL or a pull request URL.",
      );
      return;
    }
    const { repo, number } = parsed;
    const source = sources.find((s) => s.repo === repo);
    if (!source && sources.length >= 5) {
      setMessage("This project already has five repositories.");
      return;
    }
    if (number) {
      if (source && number in source.links) {
        setMessage("Already tracking that pull request.");
        return;
      }
      if (!track(repo, number, null)) return;
    } else {
      if (source) {
        setMessage("This repository is already in the queue.");
        return;
      }
      setSources([...sources, { repo, links: {} }]);
    }
    if (
      activeSelectedRepos.length > 0 &&
      !activeSelectedRepos.includes(repo)
    ) {
      setSelectedRepos([...activeSelectedRepos, repo]);
    }
    setSearch(number ? `${repo}#${number}` : "");
    setGroup("All");
    setInput("");
    setMessage("");
  };

  const performRemove = (source: Source) => {
    setSources(sources.filter((s) => s !== source));
    setSelectedRepos((prev) => prev.filter((r) => r !== source.repo));
    setMessage("");
  };

  const requestRemove = (source: Source) => {
    if (Object.keys(source.links).length > 0) {
      setPendingRemove(source);
      return;
    }
    performRemove(source);
  };

  const toggleRepo = (repo: string) => {
    setSelectedRepos((prev) => {
      const valid = new Set(sources.map((s) => s.repo));
      const clean = prev.filter((r) => valid.has(r));
      return clean.includes(repo)
        ? clean.filter((r) => r !== repo)
        : [...clean, repo];
    });
  };

  const clearFilters = () => {
    setGroup("All");
    setSearch("");
    setSelectedRepos([]);
  };

  const refreshing = results.some((q) => q.isFetching);
  const queryByRepo = new Map(sources.map((s, i) => [s.repo, results[i]]));
  const sourceByRepo = new Map(sources.map((s) => [s.repo, s]));

  const items: ReviewItem[] = results.flatMap((q, i) => {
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

  const groupCounts = countByGroup(items, {
    selectedRepos: activeSelectedRepos,
    search,
  });
  const repoCounts = countByRepo(sources, items, { search, group });
  const repoGroups = buildRepoGroups(items, {
    selectedRepos: activeSelectedRepos,
    search,
    group,
  });

  const repoMetas = sources.map((source, i) => {
    const q = results[i];
    return {
      source,
      count: repoCounts.get(source.repo) ?? 0,
      isLoading: q.isPending,
      isError: q.isError,
    };
  });

  const selectedSet = activeSelectedRepos.length
    ? new Set(activeSelectedRepos)
    : null;
  const erroredRepos = sources.filter(
    (s, i) => (!selectedSet || selectedSet.has(s.repo)) && results[i].isError,
  );
  const pendingRepos = sources.filter(
    (s, i) =>
      (!selectedSet || selectedSet.has(s.repo)) &&
      results[i].isPending &&
      !results[i].isError,
  );
  const groupedRepoSet = new Set(repoGroups.map((g) => g.repo));
  const orphanUnavailable = sources.flatMap((s, i) => {
    const q = results[i];
    if (
      groupedRepoSet.has(s.repo) ||
      (selectedSet && !selectedSet.has(s.repo)) ||
      q.isError ||
      !q.data?.unavailable.length
    ) {
      return [];
    }
    return q.data.unavailable.map((number) => ({ repo: s.repo, number }));
  });

  const hasActiveFilters =
    group !== "All" || search.trim().length > 0 || activeSelectedRepos.length > 0;

  if (!sources.length) {
    return (
      <section
        className="mx-auto max-w-xl py-8 text-sm"
        aria-label="GitHub Reviews"
      >
        <div className="space-y-4 rounded-xl border border-border bg-card p-6 text-card-foreground">
          <div className="space-y-1">
            <h2 className="flex items-center gap-2 text-base font-semibold">
              <GitPullRequest className="size-4 text-primary" />
              Add a repository to review
            </h2>
            <p className="text-xs text-muted-foreground">
              Add up to five GitHub repositories to group their open PRs here,
              or paste a PR URL to keep following it after it closes.
            </p>
          </div>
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
            <p role="alert" className="text-xs text-destructive">
              {message}
            </p>
          )}
          <div className="flex items-center justify-between border-t border-border pt-3 text-xs text-muted-foreground">
            <span>
              Read-only · @{session.login} · Stored locally in this browser
            </span>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="h-7 gap-1 px-2 text-xs text-muted-foreground hover:text-foreground"
              onClick={disconnect}
            >
              <LogOut className="size-3.5" />
              Disconnect
            </Button>
          </div>
        </div>
      </section>
    );
  }

  return (
    <section
      ref={containerRef}
      className="mx-auto max-w-5xl space-y-4 pb-8 pr-1 text-sm"
      aria-label="GitHub Reviews"
    >
      <ReviewToolbar
        group={group}
        onGroupChange={setGroup}
        groupCounts={groupCounts}
        search={search}
        onSearchChange={setSearch}
        searchInputRef={searchInputRef}
        refreshing={refreshing}
        onRefresh={() => results.forEach((q) => void q.refetch())}
        repos={repoMetas}
        selectedRepos={activeSelectedRepos}
        onToggleRepo={toggleRepo}
        onClearRepoSelection={() => setSelectedRepos([])}
        onAddSource={add}
        onRemoveSource={requestRemove}
        addInput={input}
        onAddInputChange={setInput}
        addMessage={message}
        sessionLogin={session.login}
        onDisconnect={disconnect}
      />

      {activeSelectedRepos.length > 0 && (
        <div
          className="flex flex-wrap items-center gap-1.5 text-xs"
          aria-label="Selected repositories"
        >
          <span className="text-muted-foreground">Showing:</span>
          {activeSelectedRepos.map((repo) => (
            <span
              key={repo}
              className="inline-flex items-center gap-1 rounded-md border border-border bg-muted/50 px-2 py-0.5 font-mono text-[11px]"
            >
              {repo}
              <button
                type="button"
                aria-label={`Remove ${repo} filter`}
                onClick={() => toggleRepo(repo)}
                className="rounded-sm text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <X className="size-3" />
              </button>
            </span>
          ))}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-6 px-2 text-xs text-muted-foreground"
            onClick={() => setSelectedRepos([])}
          >
            All repositories
          </Button>
        </div>
      )}

      {erroredRepos.length > 0 && (
        <div className="space-y-2">
          {erroredRepos.map((source) => {
            const q = queryByRepo.get(source.repo);
            return (
              <div
                key={source.repo}
                role="alert"
                className="flex flex-wrap items-center gap-2 rounded-lg border border-destructive/40 bg-destructive/5 px-3 py-2 text-xs"
              >
                <AlertCircle className="size-4 shrink-0 text-destructive" />
                <span className="font-mono font-medium">{source.repo}</span>
                <span className="text-destructive">
                  {q?.error?.message ?? "Refresh failed."}
                </span>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  className="ml-auto h-7 text-xs"
                  onClick={() => void q?.refetch()}
                >
                  Retry
                </Button>
              </div>
            );
          })}
        </div>
      )}

      {repoGroups.length > 0 && (
        <div className="space-y-6">
          {repoGroups.map((repoGroup) => {
            const q = queryByRepo.get(repoGroup.repo);
            const source = sourceByRepo.get(repoGroup.repo);
            const links = source?.links ?? {};
            const refreshedAt = q?.dataUpdatedAt
              ? new Date(q.dataUpdatedAt)
              : null;

            return (
              <section
                key={repoGroup.repo}
                aria-label={repoGroup.repo}
                className="space-y-2"
              >
                <div className="flex flex-wrap items-center justify-between gap-2 px-0.5">
                  <div className="flex min-w-0 items-center gap-2">
                    <a
                      href={`https://github.com/${repoGroup.repo}`}
                      target="_blank"
                      rel="noreferrer"
                      className="group/repo inline-flex min-w-0 items-center gap-1.5 text-sm font-semibold hover:underline focus-visible:rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <FolderGit2 className="size-4 shrink-0 text-muted-foreground" />
                      <span className="truncate">{repoGroup.repo}</span>
                      <ExternalLink
                        aria-hidden="true"
                        className="size-3 shrink-0 text-muted-foreground opacity-0 transition-opacity group-hover/repo:opacity-100"
                      />
                    </a>
                    <span className="rounded-full bg-muted px-2 py-0.5 text-xs text-muted-foreground tabular-nums">
                      {repoGroup.items.length}{" "}
                      {repoGroup.items.length === 1 ? "PR" : "PRs"}
                    </span>
                    {repoGroup.needsMeCount > 0 && (
                      <span className="text-xs font-medium text-primary tabular-nums">
                        {repoGroup.needsMeCount === 1
                          ? "1 needs you"
                          : `${repoGroup.needsMeCount} need you`}
                      </span>
                    )}
                  </div>

                  {refreshedAt && (
                    <Tooltip>
                      <TooltipTrigger asChild>
                        <span className="text-xs text-muted-foreground">
                          Updated{" "}
                          {formatDistanceToNow(refreshedAt, {
                            addSuffix: true,
                          })}
                        </span>
                      </TooltipTrigger>
                      <TooltipContent>
                        Refreshed {refreshedAt.toLocaleString()}
                      </TooltipContent>
                    </Tooltip>
                  )}
                </div>

                {!q?.isError &&
                  (q?.data?.truncated ||
                    q?.data?.partial ||
                    !!q?.data?.unavailable.length) && (
                    <div className="space-y-1 px-0.5 text-xs text-muted-foreground">
                      {q.data.truncated && (
                        <p>
                          Showing the first 100 open PRs by update time, plus
                          tracked PRs.
                        </p>
                      )}
                      {q.data.partial && (
                        <p role="status">
                          GitHub returned partial data. Check repository
                          permissions.
                        </p>
                      )}
                      {q.data.unavailable.map((n) => (
                        <p key={n}>
                          #{n} unavailable.{" "}
                          <button
                            type="button"
                            className="underline hover:text-foreground"
                            onClick={() => track(repoGroup.repo, n)}
                          >
                            Remove link
                          </button>
                        </p>
                      ))}
                    </div>
                  )}

                <ul className="divide-y divide-border overflow-hidden rounded-lg border border-border bg-card text-card-foreground">
                  {repoGroup.items.map(({ item, depth }) => (
                    <ReviewRow
                      key={item.repo + "#" + item.pr.number}
                      item={item}
                      depth={depth}
                      tasks={tasks}
                      taskId={links[item.pr.number] ?? undefined}
                      tracked={item.pr.number in links}
                      change={(id) => track(item.repo, item.pr.number, id)}
                      onMoveFocus={handleMoveFocus}
                    />
                  ))}
                </ul>
              </section>
            );
          })}
        </div>
      )}

      {pendingRepos.length > 0 && (
        <div
          className="space-y-4"
          role="status"
          aria-label="Loading pull requests"
        >
          {pendingRepos.map((source) => (
            <div key={source.repo} className="space-y-2">
              <div className="flex items-center gap-2 px-0.5">
                <FolderGit2 className="size-4 text-muted-foreground" />
                <span className="text-sm font-semibold">{source.repo}</span>
                <span className="text-xs text-muted-foreground">Loading…</span>
              </div>
              <div className="space-y-2 rounded-lg border border-border bg-card p-3">
                <Skeleton className="h-10 w-full" />
                <Skeleton className="h-10 w-full" />
              </div>
            </div>
          ))}
        </div>
      )}

      {orphanUnavailable.length > 0 && (
        <div className="space-y-1 rounded-lg border border-border bg-muted/20 px-3 py-2 text-xs text-muted-foreground">
          {orphanUnavailable.map(({ repo, number }) => (
            <p key={`${repo}#${number}`}>
              <span className="font-mono">{repo}</span> #{number} unavailable.{" "}
              <button
                type="button"
                className="underline hover:text-foreground"
                onClick={() => track(repo, number)}
              >
                Remove link
              </button>
            </p>
          ))}
        </div>
      )}

      {!repoGroups.length && !pendingRepos.length && !erroredRepos.length && (
        <Empty className="border">
          <EmptyDescription>
            {items.length || hasActiveFilters
              ? "No pull requests match this view."
              : "No open or tracked pull requests in the configured repositories."}
          </EmptyDescription>
          {hasActiveFilters && (
            <Button type="button" variant="outline" size="sm" onClick={clearFilters}>
              Clear filters
            </Button>
          )}
        </Empty>
      )}

      <ConfirmDeleteDialog
        open={pendingRemove !== null}
        onOpenChange={(open) => {
          if (!open) setPendingRemove(null);
        }}
        title={`Remove ${pendingRemove?.repo ?? "repository"}?`}
        description="This removes the repository and its local pull request links from this browser. Your Aycorn tasks will not be affected."
        confirmLabel="Remove"
        onConfirm={() => {
          if (pendingRemove) performRemove(pendingRemove);
          setPendingRemove(null);
        }}
      />
    </section>
  );
}
