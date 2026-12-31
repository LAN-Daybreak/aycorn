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
  markNewAuthSession();
  clearAycornLocalStorage();
  void queryClient.cancelQueries();
  queryClient.setQueryData(AUTH_ME_QUERY_KEY, null);
  queryClient.removeQueries({
    predicate: (query) => query.queryKey[0] !== "auth",
  });
  queryClient.getMutationCache().clear();
};

export const isAuthSessionCurrent = (
  queryClient: QueryClient,
  expectedEpoch: number,
): boolean =>
  expectedEpoch === authEpoch &&
  queryClient.getQueryData(AUTH_ME_QUERY_KEY) !== null;

const AYCORN_LOCAL_STORAGE_PREFIX = "aycorn.";

export const clearAycornLocalStorage = (): void => {
  try {
    const keysToRemove: string[] = [];
    for (let i = 0; i < window.localStorage.length; i += 1) {
      const key = window.localStorage.key(i);
      if (key?.startsWith(AYCORN_LOCAL_STORAGE_PREFIX)) {
        keysToRemove.push(key);
      }
    }
    for (const key of keysToRemove) {
      window.localStorage.removeItem(key);
    }
  } catch {
    // Ignore storage access errors in restricted browsing contexts.
  }
};

const AUTH_BROADCAST_CHANNEL_NAME = "aycorn-auth";

type AuthBroadcastMessage = {
  type: "logout";
};

let authBroadcastChannel: BroadcastChannel | null = null;
let authBroadcastInstalled = false;

export const broadcastAuthLogout = (): void => {
  if (typeof BroadcastChannel === "undefined") {
    return;
  }
  const message: AuthBroadcastMessage = { type: "logout" };
  try {
    if (authBroadcastChannel) {
      authBroadcastChannel.postMessage(message);
      return;
    }
    const channel = new BroadcastChannel(AUTH_BROADCAST_CHANNEL_NAME);
    channel.postMessage(message);
    channel.close();
  } catch {
    // Ignore BroadcastChannel errors in restricted browsing contexts.
  }
};

export const installAuthBroadcastListener = (
  queryClient: QueryClient,
  onLogout?: () => void,
): void => {
  if (authBroadcastInstalled || typeof BroadcastChannel === "undefined") {
    return;
  }
  authBroadcastInstalled = true;
  try {
    const channel = new BroadcastChannel(AUTH_BROADCAST_CHANNEL_NAME);
    authBroadcastChannel = channel;
    channel.addEventListener("message", (event: MessageEvent<unknown>) => {
      const data = event.data;
      if (
        typeof data === "object" &&
        data !== null &&
        "type" in data &&
        data.type === "logout"
      ) {
        clearAuthSession(queryClient);
        if (onLogout) {
          onLogout();
        } else {
          window.history.replaceState(null, "", "/");
        }
      }
    });
  } catch {
    // Ignore BroadcastChannel errors in restricted browsing contexts.
  }
};

// A 401 only means "sign out" if the session is really gone. Two things can
// produce a stale 401 while the browser already holds a valid session: a request
// sent with the old cookie just before a login / password change rotated it, and
// the error that request later surfaces through the Query/MutationCache (which
// never sees the request start). We close both with:
//   1. an epoch, bumped whenever a new session is established, so a 401 for a
//      request that started under an older epoch is ignored outright; and
//   2. a single deduped `GET /api/auth/me` that confirms the session is gone
//      (and, once any tracked login / password change has settled, the epoch
//      is still unchanged) before anything is cleared.
// /me is exempt from the fetch interceptor, so the confirmation can't recurse.
let authEpoch = 0;

export const getAuthEpoch = (): number => authEpoch;

export const markNewAuthSession = (): void => {
  authEpoch += 1;
};

// Login / password-change requests still in flight. The server can revoke the
// old session (making the confirming /me 401) before the browser has resolved
// the response that carries the new cookie and bumps the epoch, so a "gone"
// verdict waits for these to settle before acting on it.
const pendingSessionChanges = new Set<Promise<unknown>>();

export const trackSessionChange = <T>(promise: Promise<T>): Promise<T> => {
  pendingSessionChanges.add(promise);
  const untrack = () => {
    pendingSessionChanges.delete(promise);
  };
  promise.then(untrack, untrack);
  return promise;
};

const waitForPendingSessionChanges = async (): Promise<void> => {
  if (pendingSessionChanges.size === 0) {
    return;
  }
  // allSettled: a failed login / password change just means no new session.
  await Promise.allSettled([...pendingSessionChanges]);
};

const SESSION_CHECK_TIMEOUT_MS = 10_000;

let pendingConfirmation: { epoch: number } | null = null;

const isSessionGone = async (): Promise<boolean> => {
  try {
    const res = await window.fetch("/api/auth/me", {
      credentials: "same-origin",
      signal: AbortSignal.timeout(SESSION_CHECK_TIMEOUT_MS),
    });
    return res.status === 401;
  } catch {
    // Network trouble or a timeout says nothing about the session; keep the
    // user signed in. The dedupe state is reset below so later 401s re-check.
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
  void (async () => {
    const gone = await isSessionGone();
    if (gone) {
      await waitForPendingSessionChanges();
    }
    if (pendingConfirmation === confirmation) {
      pendingConfirmation = null;
    }
    if (gone && requestEpoch === authEpoch) {
      clearAuthSession(queryClient);
    }
  })();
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
