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

export const handleUnauthorized = (queryClient: QueryClient): void => {
  if (queryClient.getQueryData(AUTH_ME_QUERY_KEY) === null) {
    return;
  }
  clearAuthSession(queryClient);
};

let fetchInterceptorInstalled = false;

export const installAuthFetchInterceptor = (onUnauthorized: () => void): void => {
  if (fetchInterceptorInstalled) {
    return;
  }
  fetchInterceptorInstalled = true;

  const originalFetch = window.fetch.bind(window);
  window.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
    const response = await originalFetch(input, init);
    if (response.status === 401 && isProtectedApiRequest(input)) {
      onUnauthorized();
    }
    return response;
  };
};
