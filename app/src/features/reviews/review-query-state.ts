import type { QueryClient } from "@tanstack/react-query";
import {
  GitHubError,
  isGitHubAccessError,
  isGitHubAuthError,
  loadOpenPulls,
  loadTrackedPulls,
  type OpenPullsResult,
  type Pull,
  type TrackedPullsResult,
} from "./github.ts";
import type { Source } from "./review-queue.ts";
import type { GitHubSession } from "./session.ts";

export type OpenQuerySnapshot = {
  data?: OpenPullsResult;
  error: unknown;
  isError: boolean;
  isPending: boolean;
  isFetching: boolean;
  dataUpdatedAt: number;
};

export type TrackedQuerySnapshot = {
  data?: TrackedPullsResult;
  error: unknown;
  isError: boolean;
  isPending: boolean;
  isFetching: boolean;
  dataUpdatedAt: number;
};

export type RepoReviewState = {
  repo: string;
  pulls: Pull[];
  partial: boolean;
  trackedPartial: boolean;
  openPullNumbers: Set<number>;
  truncated: boolean;
  unavailable: number[];
  isPending: boolean;
  isTrackedPending: boolean;
  isFetching: boolean;
  // Blocking error (no usable open data or access lost): hides cached PRs.
  error: Error | null;
  // Non-blocking warning when refresh failed while keeping previously loaded data.
  staleError: Error | null;
  // Error when an initial tracked-PR fetch failed with no prior tracked data.
  trackedError: Error | null;
  dataUpdatedAt: number;
};

export type RepoAccessRecord = {
  gen: number;
  revoked: boolean;
};

type SessionAccessState = {
  repos: Map<string, RepoAccessRecord>;
  authNotified: boolean;
};

const DEFAULT_ACCESS: RepoAccessRecord = { gen: 0, revoked: false };

// Session-scoped store so access revocations and request generations survive
// ReviewsView unmount/remount within the same GitHubSession, and are discarded
// automatically when GitHubProvider tears down the session.
const sessionAccess = new Map<string, SessionAccessState>();
const listeners = new Set<() => void>();
let accessVersion = 0;

const emit = () => {
  accessVersion += 1;
  for (const listener of listeners) listener();
};

const ensureSession = (sessionId: string): SessionAccessState => {
  let state = sessionAccess.get(sessionId);
  if (!state) {
    state = { repos: new Map(), authNotified: false };
    sessionAccess.set(sessionId, state);
  }
  return state;
};

export const subscribeRepoAccess = (listener: () => void): (() => void) => {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
};

export const getRepoAccessVersion = (): number => accessVersion;

export const getRepoAccess = (
  sessionId: string,
  repo: string,
): RepoAccessRecord =>
  sessionAccess.get(sessionId)?.repos.get(repo) ?? DEFAULT_ACCESS;

export const revokeRepoAccess = (
  sessionId: string,
  repo: string,
): RepoAccessRecord => {
  const session = ensureSession(sessionId);
  const current = session.repos.get(repo) ?? DEFAULT_ACCESS;
  const next: RepoAccessRecord = { gen: current.gen + 1, revoked: true };
  session.repos.set(repo, next);
  emit();
  return next;
};

// Restores access only if no revocation occurred while the request was in flight.
export const restoreRepoAccessIfCurrent = (
  sessionId: string,
  repo: string,
  startGen: number,
): boolean => {
  const current = getRepoAccess(sessionId, repo);
  if (current.gen !== startGen) return false;
  if (current.revoked) {
    ensureSession(sessionId).repos.set(repo, {
      gen: current.gen,
      revoked: false,
    });
    emit();
  }
  return true;
};

// Deduplicates 401 disconnect notifications per GitHub session.
export const markSessionAuthNotified = (sessionId: string): boolean => {
  const session = ensureSession(sessionId);
  if (session.authNotified) return false;
  session.authNotified = true;
  return true;
};

export const clearSessionAccess = (sessionId: string): void => {
  if (sessionAccess.delete(sessionId)) {
    emit();
  }
};

export const evictRepoReviewCache = (
  queryClient: QueryClient,
  sessionId: string,
  repo: string,
  origin: "open" | "tracked",
  err?: unknown,
): void => {
  // Directly clear cached open data via query.setState (setQueriesData
  // ignores undefined) and remove tracked cache entries so revoked private
  // PRs cannot reappear on transient retries or component remounts.
  // When tracked access fails while an open refresh is still in flight, cancel
  // the open query with `revert: false` first so TanStack's observer cleanup
  // on unmount cannot roll back to its pre-fetch #revertState snapshot.
  const openQueries = queryClient
    .getQueryCache()
    .findAll({ queryKey: ["github-reviews", sessionId, "open", repo] });
  for (const query of openQueries) {
    if (origin === "tracked") {
      void query.cancel({ silent: true, revert: false });
      query.setState({
        data: undefined,
        dataUpdatedAt: 0,
        fetchStatus: "idle",
        status: "error",
        error: toError(err),
      });
    } else {
      query.setState({ data: undefined, dataUpdatedAt: 0 });
    }
  }
  queryClient.removeQueries({
    queryKey: ["github-reviews", sessionId, "tracked", repo],
  });
};

export const handleRepoAccessFailure = (
  queryClient: QueryClient,
  sessionId: string,
  repo: string,
  origin: "open" | "tracked",
  err: unknown,
  onAuthError: (message: string) => void,
): void => {
  revokeRepoAccess(sessionId, repo);
  evictRepoReviewCache(queryClient, sessionId, repo, origin, err);
  if (isGitHubAuthError(err) && markSessionAuthNotified(sessionId)) {
    const message =
      err instanceof Error
        ? err.message
        : "GitHub rejected the token. Reconnect with a valid token.";
    onAuthError(message);
  }
};

export const runOpenPullsQuery = async (
  queryClient: QueryClient,
  session: GitHubSession,
  repo: string,
  signal: AbortSignal,
  onAuthError: (message: string) => void,
): Promise<OpenPullsResult> => {
  const startGen = getRepoAccess(session.id, repo).gen;
  try {
    const data = await loadOpenPulls(repo, session.token, signal);
    if (signal.aborted) return data;
    // Reject stale open responses that began before a concurrent access
    // revocation (e.g. from a parallel tracked-PR 403).
    if (!restoreRepoAccessIfCurrent(session.id, repo, startGen)) {
      throw new GitHubError(
        "access",
        "Repository unavailable. Check the name and token permissions.",
      );
    }
    return data;
  } catch (err) {
    if (!signal.aborted && isGitHubAccessError(err)) {
      handleRepoAccessFailure(
        queryClient,
        session.id,
        repo,
        "open",
        err,
        onAuthError,
      );
    }
    throw err;
  }
};

export const runTrackedPullsQuery = async (
  queryClient: QueryClient,
  session: GitHubSession,
  repo: string,
  numbers: number[],
  signal: AbortSignal,
  onAuthError: (message: string) => void,
): Promise<TrackedPullsResult> => {
  const startGen = getRepoAccess(session.id, repo).gen;
  try {
    const data = await loadTrackedPulls(repo, session.token, numbers, signal);
    if (!signal.aborted && getRepoAccess(session.id, repo).gen !== startGen) {
      throw new GitHubError(
        "access",
        "Repository unavailable. Check the name and token permissions.",
      );
    }
    return data;
  } catch (err) {
    if (!signal.aborted && isGitHubAccessError(err)) {
      handleRepoAccessFailure(
        queryClient,
        session.id,
        repo,
        "tracked",
        err,
        onAuthError,
      );
    }
    throw err;
  }
};

export const findMissingTrackedNumbers = (
  source: Source,
  open: Pick<OpenQuerySnapshot, "data" | "error"> | undefined,
  revoked = false,
): number[] => {
  if (revoked || !open?.data || isGitHubAccessError(open.error)) return [];
  const openSet = new Set(open.data.pulls.map((p) => p.number));
  return Object.keys(source.links)
    .map(Number)
    .filter((n) => Number.isSafeInteger(n) && n >= 1 && !openSet.has(n))
    .sort((a, b) => a - b);
};

const toError = (err: unknown): Error =>
  err instanceof Error ? err : new Error("Refresh failed.");

export const composeRepoReviewState = (
  repo: string,
  open: OpenQuerySnapshot,
  tracked: TrackedQuerySnapshot,
  missingTracked: number[],
  revoked = false,
): RepoReviewState => {
  const hasMissing = missingTracked.length > 0;
  const openAccessLost = open.isError && isGitHubAccessError(open.error);
  const trackedAccessLost =
    hasMissing && tracked.isError && isGitHubAccessError(tracked.error);
  const accessRevoked = revoked || openAccessLost || trackedAccessLost;

  // Never show cached private PRs after access loss — even if a later retry
  // fails with a transient/rate-limit error or the component remounts.
  if (accessRevoked || (open.isError && !open.data)) {
    const err = open.isError
      ? open.error
      : hasMissing && tracked.isError
        ? tracked.error
        : new Error(
            "Repository unavailable. Check the name and token permissions.",
          );
    return {
      repo,
      pulls: [],
      partial: false,
      trackedPartial: false,
      openPullNumbers: new Set(),
      truncated: false,
      unavailable: [],
      isPending: false,
      isTrackedPending: false,
      isFetching: open.isFetching || (hasMissing && tracked.isFetching),
      error: toError(err),
      staleError: null,
      trackedError: null,
      dataUpdatedAt: open.dataUpdatedAt,
    };
  }

  const openPulls = open.data?.pulls ?? [];
  const openPullNumbers = new Set(openPulls.map((p) => p.number));
  const trackedPulls =
    hasMissing && tracked.data ? tracked.data.pulls : [];
  const merged = new Map<number, Pull>();
  for (const p of openPulls) merged.set(p.number, p);
  for (const p of trackedPulls) {
    if (!merged.has(p.number)) merged.set(p.number, p);
  }

  const openStaleErr = open.isError && open.data ? open.error : null;
  const trackedStaleErr =
    hasMissing && tracked.isError && tracked.data ? tracked.error : null;
  const trackedInitialErr =
    hasMissing && tracked.isError && !tracked.data ? tracked.error : null;
  const staleErr = openStaleErr ?? trackedStaleErr;

  return {
    repo,
    pulls: [...merged.values()],
    partial: Boolean(open.data?.partial),
    trackedPartial: Boolean(hasMissing && tracked.data?.partial),
    openPullNumbers,
    truncated: Boolean(open.data?.truncated),
    unavailable: hasMissing && tracked.data ? tracked.data.unavailable : [],
    isPending: open.isPending,
    isTrackedPending: hasMissing && tracked.isPending && !tracked.isError,
    isFetching: open.isFetching || (hasMissing && tracked.isFetching),
    error: null,
    staleError: staleErr ? toError(staleErr) : null,
    trackedError: trackedInitialErr ? toError(trackedInitialErr) : null,
    dataUpdatedAt: Math.max(
      open.dataUpdatedAt,
      hasMissing ? tracked.dataUpdatedAt : 0,
    ),
  };
};
