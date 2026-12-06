import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { router } from "@/main";
import { toast } from "sonner";
import {
  AUTH_ME_QUERY_KEY,
  HttpError,
  broadcastAuthLogout,
  clearAuthSession,
  clearAycornLocalStorage,
  isUnauthorizedError,
  markNewAuthSession,
  trackSessionChange,
} from "@/features/auth/auth-session";
import type { AuthUser } from "@/features/auth/types";

type AuthResponse = {
  user: AuthUser;
};

type ErrorPayload = {
  message?: string;
};

const readErrorMessage = async (res: Response, fallback: string): Promise<string> => {
  const text = await res.text();
  if (!text) {
    return fallback;
  }
  try {
    const parsed = JSON.parse(text) as ErrorPayload;
    if (typeof parsed.message === "string" && parsed.message.trim() !== "") {
      return parsed.message;
    }
  } catch {
    // Plain text error body.
  }
  return text;
};

const requestLogin = async (email: string, password: string): Promise<AuthUser> => {
  const res = await fetch("/api/auth/login", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email, password }),
  });
  if (!res.ok) {
    const message = await readErrorMessage(res, "Sign-in failed.");
    throw new HttpError(message, res.status);
  }
  markNewAuthSession();
  const data = (await res.json()) as AuthResponse;
  return data.user;
};

const requestPasswordChange = async (current: string, next: string): Promise<void> => {
  const res = await fetch("/api/auth/password", {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ current, next }),
  });
  if (!res.ok) {
    const message = await readErrorMessage(res, "Failed to change password.");
    throw new HttpError(message, res.status);
  }
  // The server revoked every old session and issued a new cookie; any
  // request still in flight under the old one will 401 and must be ignored.
  markNewAuthSession();
};

export function useAuthMeQuery() {
  const queryClient = useQueryClient();

  return useQuery<AuthUser | null>({
    queryKey: AUTH_ME_QUERY_KEY,
    queryFn: async ({ signal }) => {
      // Passing `signal` lets TanStack abort a superseded /me request (e.g. the
      // refetch after a password change rotates the cookie), so a stale 401
      // can never clear a session that a newer request just confirmed.
      const res = await fetch("/api/auth/me", {
        credentials: "same-origin",
        signal,
      });
      if (signal.aborted) {
        throw new DOMException("Superseded /me request", "AbortError");
      }
      if (res.status === 401) {
        clearAuthSession(queryClient);
        return null;
      }
      if (!res.ok) {
        const message = await readErrorMessage(res, "Failed to verify session.");
        throw new HttpError(message, res.status);
      }
      const data = (await res.json()) as AuthResponse;
      if (!data.user) {
        clearAuthSession(queryClient);
        return null;
      }
      return data.user;
    },
    retry: false,
    staleTime: 5 * 60_000,
  });
}

export function useAuthMutations() {
  const queryClient = useQueryClient();

  const finishLogout = () => {
    clearAycornLocalStorage();
    clearAuthSession(queryClient);
    broadcastAuthLogout();
    router.history.replace("/");
  };

  const login = useMutation<AuthUser, HttpError, { email: string; password: string }>({
    gcTime: 0,
    // Tracked so a stale-401 check waits for the new cookie before signing out.
    mutationFn: ({ email, password }) =>
      trackSessionChange(requestLogin(email, password)),
    onSuccess: (user) => {
      queryClient.setQueryData(AUTH_ME_QUERY_KEY, user);
      void queryClient.invalidateQueries({
        predicate: (query) => query.queryKey[0] !== "auth",
      });
    },
  });

  const logout = useMutation<void, Error, void>({
    mutationFn: async () => {
      const res = await fetch("/api/auth/logout", {
        method: "POST",
        credentials: "same-origin",
      });
      if (!res.ok && res.status !== 401) {
        const message = await readErrorMessage(res, "Failed to sign out.");
        throw new HttpError(message, res.status);
      }
    },
    onSuccess: () => {
      finishLogout();
    },
    onError: (error) => {
      if (isUnauthorizedError(error)) {
        finishLogout();
        return;
      }
      toast.error(error.message || "Failed to sign out.");
    },
  });

  return { login, logout };
}

export function useChangePasswordMutation() {
  const queryClient = useQueryClient();

  return useMutation<void, HttpError, { current: string; next: string }>({
    gcTime: 0,
    // Tracked so a stale-401 check waits for the new cookie before signing out.
    mutationFn: ({ current, next }) =>
      trackSessionChange(requestPasswordChange(current, next)),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: AUTH_ME_QUERY_KEY });
    },
  });
}
