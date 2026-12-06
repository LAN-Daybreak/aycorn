import type { QueryClient } from "@tanstack/react-query";

export const AUTH_ME_QUERY_KEY = ["auth", "me"] as const;

export class HttpError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = "HttpError";
    this.status = status;
  }
}

export const isUnauthorizedError = (error: unknown): boolean =>
  error instanceof HttpError && error.status === 401;

const UNAUTHENTICATED_API_PATHS = new Set([
  "/api/auth/login",
  "/api/auth/logout",
  "/api/auth/me",
]);

const isProtectedApiRequest = (input: RequestInfo | URL): boolean => {
  try {
    const rawUrl =
      typeof input === "string"
        ? input
        : input instanceof URL
          ? input.href
          : input.url;
    const parsed = new URL(rawUrl, window.location.origin);
    if (parsed.origin !== window.location.origin) {
      return false;
    }
    if (parsed.pathname !== "/api" && !parsed.pathname.startsWith("/api/")) {
      return false;
    }
    return !UNAUTHENTICATED_API_PATHS.has(parsed.pathname);
  } catch {
    return false;
  }
};

export const clearAuthSession = (queryClient: QueryClient): void => {
  void queryClient.cancelQueries({
    predicate: (query) => query.queryKey[0] !== "auth",
  });
  queryClient.setQueryData(AUTH_ME_QUERY_KEY, null);
  queryClient.removeQueries({
    predicate: (query) => query.queryKey[0] !== "auth",
  });
};

// A 401 only means "sign out" if the session is really gone. Two things can
// produce a stale 401 while the browser already holds a valid session: a request
// sent with the old cookie just before a login / password change rotated it, and
// the error that request later surfaces through the Query/MutationCache (which
// never sees the request start). We close both with:
//   1. an epoch, bumped whenever a new session is established, so a 401 for a
//      request that started under an older epoch is ignored outright; and
//   2. a single deduped `GET /api/auth/me` that confirms the session is gone
//      (and the epoch still unchanged) before anything is cleared.
// /me is exempt from the fetch interceptor, so the confirmation can't recurse.
let authEpoch = 0;

export const getAuthEpoch = (): number => authEpoch;

export const markNewAuthSession = (): void => {
  authEpoch += 1;
};

let pendingConfirmation: { epoch: number } | null = null;

const isSessionGone = async (): Promise<boolean> => {
  try {
    const res = await window.fetch("/api/auth/me", {
      credentials: "same-origin",
    });
    return res.status === 401;
  } catch {
    // Network trouble says nothing about the session; keep the user signed in.
    return false;
  }
};

export const handleUnauthorized = (
  queryClient: QueryClient,
  requestEpoch: number = authEpoch,
): void => {
  if (queryClient.getQueryData(AUTH_ME_QUERY_KEY) === null) {
    return;
  }
  if (requestEpoch !== authEpoch || pendingConfirmation?.epoch === requestEpoch) {
    return;
  }
  const confirmation = { epoch: requestEpoch };
  pendingConfirmation = confirmation;
  void isSessionGone().then((gone) => {
    if (pendingConfirmation === confirmation) {
      pendingConfirmation = null;
    }
    if (gone && requestEpoch === authEpoch) {
      clearAuthSession(queryClient);
    }
  });
};

let fetchInterceptorInstalled = false;

export const installAuthFetchInterceptor = (
  onUnauthorized: (requestEpoch: number) => void,
): void => {
  if (fetchInterceptorInstalled) {
    return;
  }
  fetchInterceptorInstalled = true;

  const originalFetch = window.fetch.bind(window);
  window.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
    const requestEpoch = authEpoch;
    const response = await originalFetch(input, init);
    if (response.status === 401 && isProtectedApiRequest(input)) {
      onUnauthorized(requestEpoch);
    }
    return response;
  };
};
