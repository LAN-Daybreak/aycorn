import {
  Component,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import { formatDistanceToNow } from "date-fns";
import {
  AlertCircle,
  AlertTriangle,
  FolderGit2,
  GitPullRequest,
  LogOut,
  Plus,
  X,
} from "lucide-react";
import { toast } from "sonner";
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
import { parseSource } from "@/features/reviews/github";
import { useGitHubReviewsQuery } from "@/features/reviews/queries/useGitHubReviewsQuery";
import {
  buildRepoGroups,
  countByGroup,
  countByRepo,
  normalizeSources,
  type Group,
  type ReviewItem,
  type Source,
  type TaskLink,
} from "@/features/reviews/review-queue";
import { ReviewRow } from "@/features/reviews/review-row";
import { reviewStatus } from "@/features/reviews/review-status";
import { ReviewToolbar } from "@/features/reviews/review-toolbar";
import { GitHubContext, type GitHubSession } from "@/features/reviews/session";

class ReviewsErrorBoundary extends Component<
  { children: ReactNode; storageKey: string },
  { hasError: boolean; confirmReset: boolean }
> {
  state = { hasError: false, confirmReset: false };

  static getDerivedStateFromError() {
    return { hasError: true };
  }

  componentDidUpdate(prevProps: { storageKey: string }) {
    if (prevProps.storageKey !== this.props.storageKey && this.state.hasError) {
      this.setState({ hasError: false, confirmReset: false });
    }
  }

  render() {
    if (this.state.hasError) {
      return (
        <section
          className="mx-auto max-w-xl py-8 text-sm"
          aria-label="GitHub Reviews"
        >
          <div
            role="alert"
            className="space-y-3 rounded-xl border border-destructive/40 bg-card p-6 text-card-foreground"
          >
            <h2 className="flex items-center gap-2 text-base font-semibold">
              <AlertCircle className="size-4 text-destructive" />
              Unable to display GitHub Reviews
            </h2>
            <p className="text-xs text-muted-foreground">
              Something went wrong while rendering your review queue. Resetting
              local GitHub Reviews preferences for this project will not affect
              your Aycorn tasks.
            </p>
            <div className="flex gap-2">
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => this.setState({ hasError: false })}
              >
                Try again
              </Button>
              <Button
                type="button"
                size="sm"
                variant="destructive"
                onClick={() => this.setState({ confirmReset: true })}
              >
                Reset local queue
              </Button>
            </div>
          </div>
          <ConfirmDeleteDialog
            open={this.state.confirmReset}
            onOpenChange={(open) => this.setState({ confirmReset: open })}
            title="Reset local GitHub Reviews queue?"
            description="This clears all configured repositories and local pull request links for this project in this browser. Your Aycorn tasks will not be affected."
            confirmLabel="Reset"
            onConfirm={() => {
              try {
                window.localStorage.removeItem(this.props.storageKey);
              } catch {
                toast.error(
                  "Could not clear local GitHub Reviews preferences.",
                );
                this.setState({ confirmReset: false });
                return;
              }
              this.setState({ hasError: false, confirmReset: false });
            }}
          />
        </section>
      );
    }
    return this.props.children;
  }
}

export default function ReviewsView({ projectId }: { projectId: number }) {
  const context = useContext(GitHubContext);
  const { data: user } = useAuthMeQuery();
  if (!context || !user) return null;
  const { session, setSession } = context;
  if (!session) return <ConnectGitHub connect={setSession} />;
  const storageKey = `aycorn.reviews.${user.id}.${projectId}.${session.login}`;
  return (
    <ReviewsErrorBoundary storageKey={storageKey}>
      <ReviewQueue
        projectId={projectId}
        session={session}
        disconnect={() => setSession(null)}
        storageKey={storageKey}
      />
    </ReviewsErrorBoundary>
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
  const [rawSources, setRawSources] = useLocalStorage<unknown>(storageKey, []);
  const sources = useMemo(() => normalizeSources(rawSources), [rawSources]);
  const setSources = useCallback(
    (next: Source[]) => setRawSources(normalizeSources(next)),
    [setRawSources],
  );
  const [input, setInput] = useState("");
  const [message, setMessage] = useState("");
  const [search, setSearch] = useState("");
  const [group, setGroup] = useState<Group>("All");
  const [selectedRepos, setSelectedRepos] = useState<string[]>([]);
  const [pendingRemove, setPendingRemove] = useState<Source | null>(null);
  const containerRef = useRef<HTMLElement>(null);
  const searchInputRef = useRef<HTMLInputElement>(null);

  const { data, isPending: tasksLoading } = useProjectDetailsQuery(
    projectId,
    EMPTY_FILTERS,
    true,
  );
  const tasks = useMemo(
    () => new Map(data?.Tasks.map((task) => [task.ID, task])),
    [data],
  );

  const handleAuthExpired = useCallback(
    (reason: string) => {
      toast.error(reason);
      disconnect();
    },
    [disconnect],
  );

  const { repos, refreshing, refetchAll } = useGitHubReviewsQuery(
    session,
    sources,
    handleAuthExpired,
  );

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

  const track = (
    repo: string,
    number: number,
    link: TaskLink | null | undefined,
  ) => {
    const source = sources.find((s) => s.repo === repo);
    const links = { ...source?.links };
    if (link === undefined) delete links[number];
    else links[number] = link;
    if (Object.keys(links).length > 20) {
      const limitMessage =
        "Track up to 20 pull requests per repository. Stop tracking a pull request to make room.";
      setMessage(limitMessage);
      toast.error(limitMessage);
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

  const queryByRepo = new Map(repos.map((r) => [r.repo, r]));
  const sourceByRepo = new Map(sources.map((s) => [s.repo, s]));

  const items: ReviewItem[] = repos.flatMap((repoState) => {
    if (repoState.error || !repoState.pulls.length) return [];
    const branches = new Map(
      repoState.pulls
        .filter((p) => !p.isCrossRepository && p.state === "OPEN")
        .map((p) => [p.headRefName, p.number]),
    );
    return repoState.pulls.map((pr) => {
      const isPartial = repoState.openPullNumbers.has(pr.number)
        ? repoState.partial
        : repoState.trackedPartial;
      return {
        pr,
        repo: repoState.repo,
        status: reviewStatus(pr, session.login, isPartial),
        parent: branches.get(pr.baseRefName),
      };
    });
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

  const repoMetas = sources.map((source) => {
    const q = queryByRepo.get(source.repo);
    return {
      source,
      count: repoCounts.get(source.repo) ?? 0,
      isLoading: Boolean(q?.isPending || q?.isTrackedPending),
      isError: Boolean(q?.error || q?.staleError || q?.trackedError),
    };
  });

  const selectedSet = activeSelectedRepos.length
    ? new Set(activeSelectedRepos)
    : null;
  const erroredRepos = sources.filter((s) => {
    const q = queryByRepo.get(s.repo);
    return (!selectedSet || selectedSet.has(s.repo)) && Boolean(q?.error);
  });
  const staleRepos = sources.filter((s) => {
    const q = queryByRepo.get(s.repo);
    return (!selectedSet || selectedSet.has(s.repo)) && Boolean(q?.staleError);
  });
  const trackedErroredRepos = sources.filter((s) => {
    const q = queryByRepo.get(s.repo);
    return (!selectedSet || selectedSet.has(s.repo)) && Boolean(q?.trackedError);
  });
  const groupedRepoSet = new Set(repoGroups.map((g) => g.repo));
  const pendingRepos = sources.filter((s) => {
    const q = queryByRepo.get(s.repo);
    if ((selectedSet && !selectedSet.has(s.repo)) || q?.error) return false;
    return Boolean(
      q?.isPending || (q?.isTrackedPending && !groupedRepoSet.has(s.repo)),
    );
  });
  const hasTrackedPending = sources.some((s) => {
    const q = queryByRepo.get(s.repo);
    return (
      (!selectedSet || selectedSet.has(s.repo)) &&
      !q?.error &&
      Boolean(q?.isTrackedPending)
    );
  });
  const orphanUnavailable = sources.flatMap((s) => {
    const q = queryByRepo.get(s.repo);
    if (
      groupedRepoSet.has(s.repo) ||
      (selectedSet && !selectedSet.has(s.repo)) ||
      q?.error ||
      !q?.unavailable.length
    ) {
      return [];
    }
    return q.unavailable.map((number) => ({ repo: s.repo, number }));
  });

  const hasActiveFilters =
    group !== "All" ||
    search.trim().length > 0 ||
    activeSelectedRepos.length > 0;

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
        onRefresh={refetchAll}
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
                  onClick={() => q?.refetch()}
                >
                  Retry
                </Button>
              </div>
            );
          })}
        </div>
      )}

      {staleRepos.length > 0 && (
        <div className="space-y-2">
          {staleRepos.map((source) => {
            const q = queryByRepo.get(source.repo);
            return (
              <div
                key={source.repo}
                role="status"
                className="flex flex-wrap items-center gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs"
              >
                <AlertTriangle className="size-4 shrink-0 text-amber-700 dark:text-amber-400" />
                <span className="font-mono font-medium">{source.repo}</span>
                <span className="text-muted-foreground">
                  {q?.staleError?.message ?? "Refresh failed."} Showing last
                  loaded pull requests.
                </span>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  className="ml-auto h-7 text-xs"
                  onClick={() => q?.refetch()}
                >
                  Retry
                </Button>
              </div>
            );
          })}
        </div>
      )}

      {trackedErroredRepos.length > 0 && (
        <div className="space-y-2">
          {trackedErroredRepos.map((source) => {
            const q = queryByRepo.get(source.repo);
            return (
              <div
                key={source.repo}
                role="alert"
                className="flex flex-wrap items-center gap-2 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs"
              >
                <AlertTriangle className="size-4 shrink-0 text-amber-700 dark:text-amber-400" />
                <span className="font-mono font-medium">{source.repo}</span>
                <span className="text-muted-foreground">
                  Could not load tracked pull requests:{" "}
                  {q?.trackedError?.message ?? "Refresh failed."}
                </span>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  className="ml-auto h-7 text-xs"
                  onClick={() => q?.refetch()}
                >
                  Retry
                </Button>
              </div>
            );
          })}
        </div>
      )}

      {repoGroups.length > 0 && (
        <div className="space-y-6 [--stack-card-accent:color-mix(in_srgb,#7c3aed_26%,var(--border))] [--stack-line:color-mix(in_srgb,#7c3aed_40%,var(--background))] dark:[--stack-card-accent:color-mix(in_srgb,#a78bfa_30%,var(--border))] dark:[--stack-line:color-mix(in_srgb,#a78bfa_45%,var(--background))]">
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
                className="space-y-2.5"
              >
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-border px-0.5 pb-2">
                  <div className="flex min-w-0 items-center gap-2">
                    <a
                      href={`https://github.com/${repoGroup.repo}`}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex min-w-0 items-center gap-1.5 text-sm font-semibold hover:underline focus-visible:rounded-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <FolderGit2 className="size-4 shrink-0 text-muted-foreground" />
                      <span className="truncate">{repoGroup.repo}</span>
                    </a>
                    <span className="shrink-0 text-xs text-muted-foreground tabular-nums">
                      {repoGroup.count} {repoGroup.count === 1 ? "PR" : "PRs"}
                    </span>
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

                {!q?.error &&
                  (q?.truncated ||
                    q?.partial ||
                    q?.trackedPartial ||
                    !!q?.unavailable.length) && (
                    <div className="space-y-1 px-0.5 text-xs text-muted-foreground">
                      {q.truncated && (
                        <p>
                          Showing the first 100 open PRs by update time, plus
                          tracked PRs.
                        </p>
                      )}
                      {(q.partial || q.trackedPartial) && (
                        <p role="status">
                          GitHub returned partial data. Check repository
                          permissions.
                        </p>
                      )}
                      {q.unavailable.map((n) => (
                        <p key={n}>
                          #{n} unavailable.{" "}
                          <button
                            type="button"
                            className="underline hover:text-foreground"
                            onClick={() => track(repoGroup.repo, n, undefined)}
                          >
                            Remove link
                          </button>
                        </p>
                      ))}
                    </div>
                  )}

                <ul className="space-y-2.5">
                  {repoGroup.nodes.map((node) => (
                    <ReviewRow
                      key={node.item.pr.number}
                      node={node}
                      tasks={tasks}
                      tasksLoading={tasksLoading}
                      links={links}
                      onTrack={(number, link) =>
                        track(repoGroup.repo, number, link)
                      }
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
            <div key={source.repo} className="space-y-2.5">
              <div className="flex items-center gap-2 border-b border-border px-0.5 pb-2">
                <FolderGit2 className="size-4 text-muted-foreground" />
                <span className="text-sm font-semibold">{source.repo}</span>
                <span className="text-xs text-muted-foreground">Loading…</span>
              </div>
              <Skeleton className="h-16 w-full rounded-lg" />
              <Skeleton className="h-16 w-full rounded-lg" />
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
                onClick={() => track(repo, number, undefined)}
              >
                Remove link
              </button>
            </p>
          ))}
        </div>
      )}

      {!repoGroups.length &&
        !pendingRepos.length &&
        !hasTrackedPending &&
        !erroredRepos.length &&
        !trackedErroredRepos.length &&
        !staleRepos.length && (
        <Empty className="border">
          <EmptyDescription>
            {items.length || hasActiveFilters
              ? "No pull requests match this view."
              : "No open or tracked pull requests in the configured repositories."}
          </EmptyDescription>
          {hasActiveFilters && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={clearFilters}
            >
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
