import { useEffect, useRef, useSyncExternalStore } from "react";
import { useQueries, useQueryClient } from "@tanstack/react-query";
import {
  composeRepoReviewState,
  findMissingTrackedNumbers,
  getRepoAccess,
  getRepoAccessVersion,
  runOpenPullsQuery,
  runTrackedPullsQuery,
  subscribeRepoAccess,
  type RepoReviewState,
} from "../review-query-state.ts";
import type { Source } from "../review-queue.ts";
import type { GitHubSession } from "../session.ts";

export type RepoReviewQueryState = RepoReviewState & {
  refetch: () => void;
};

export const useGitHubReviewsQuery = (
  session: GitHubSession,
  sources: Source[],
  onAuthError: (message: string) => void,
) => {
  const queryClient = useQueryClient();
  // Subscribe to session-scoped revocation changes (survives unmount/remount).
  useSyncExternalStore(
    subscribeRepoAccess,
    getRepoAccessVersion,
    getRepoAccessVersion,
  );

  const onAuthErrorRef = useRef(onAuthError);
  useEffect(() => {
    onAuthErrorRef.current = onAuthError;
  }, [onAuthError]);

  const notifyAuthError = (message: string) => {
    onAuthErrorRef.current(message);
  };

  const openResults = useQueries({
    queries: sources.map(({ repo }) => ({
      queryKey: ["github-reviews", session.id, "open", repo] as const,
      queryFn: ({ signal }: { signal: AbortSignal }) =>
        runOpenPullsQuery(queryClient, session, repo, signal, notifyAuthError),
      staleTime: 60_000,
      retry: false,
      refetchOnWindowFocus: false,
    })),
  });

  const missingByIndex = sources.map((source, index) =>
    findMissingTrackedNumbers(
      source,
      openResults[index],
      getRepoAccess(session.id, source.repo).revoked,
    ),
  );

  const trackedResults = useQueries({
    queries: sources.map(({ repo }, index) => {
      const missing = missingByIndex[index] ?? [];
      const open = openResults[index];
      const revoked = getRepoAccess(session.id, repo).revoked;
      return {
        queryKey: [
          "github-reviews",
          session.id,
          "tracked",
          repo,
          missing,
        ] as const,
        queryFn: ({ signal }: { signal: AbortSignal }) =>
          runTrackedPullsQuery(
            queryClient,
            session,
            repo,
            missing,
            signal,
            notifyAuthError,
          ),
        enabled: Boolean(open?.data) && !revoked && missing.length > 0,
        staleTime: 60_000,
        retry: false,
        refetchOnWindowFocus: false,
      };
    }),
  });

  const repos: RepoReviewQueryState[] = sources.map((source, index) => {
    const open = openResults[index];
    const tracked = trackedResults[index];
    const missing = missingByIndex[index] ?? [];
    const revoked = getRepoAccess(session.id, source.repo).revoked;
    const state = composeRepoReviewState(
      source.repo,
      open,
      tracked,
      missing,
      revoked,
    );
    const refetch = () => {
      void open.refetch();
      if (missing.length > 0) void tracked.refetch();
    };
    return { ...state, refetch };
  });

  const refreshing = repos.some((r) => r.isFetching);
  const refetchAll = () => {
    for (const r of repos) r.refetch();
  };

  return { repos, refreshing, refetchAll };
};
