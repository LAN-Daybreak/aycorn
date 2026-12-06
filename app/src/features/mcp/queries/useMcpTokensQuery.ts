import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import { HttpError } from "@/features/auth/auth-session";
import type {
  CreatedApiToken,
  McpTokensResponse,
  OAuthAuthorizeDecisionInput,
  OAuthAuthorizeInfo,
} from "@/features/mcp/types";

export const MCP_TOKENS_QUERY_KEY = ["mcp", "tokens"] as const;

type ErrorPayload = {
  message?: string;
  error_description?: string;
  error?: string;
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
    if (typeof parsed.error_description === "string" && parsed.error_description.trim() !== "") {
      return parsed.error_description;
    }
    if (typeof parsed.error === "string" && parsed.error.trim() !== "") {
      return parsed.error;
    }
  } catch {
    // Plain text error body.
  }
  return text;
};

export function useMcpTokensQuery() {
  return useQuery<McpTokensResponse>({
    queryKey: MCP_TOKENS_QUERY_KEY,
    queryFn: async ({ signal }) => {
      const res = await fetch("/api/tokens", {
        credentials: "same-origin",
        signal,
      });
      if (!res.ok) {
        const message = await readErrorMessage(res, "Failed to load tokens.");
        throw new HttpError(message, res.status);
      }
      return (await res.json()) as McpTokensResponse;
    },
  });
}

export function useCreateApiTokenMutation() {
  const queryClient = useQueryClient();

  return useMutation<
    CreatedApiToken,
    HttpError,
    { name: string; expiresInDays: number | null }
  >({
    gcTime: 0,
    mutationFn: async ({ name, expiresInDays }) => {
      const res = await fetch("/api/tokens", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name, expiresInDays }),
      });
      if (!res.ok) {
        const message = await readErrorMessage(res, "Failed to create token.");
        throw new HttpError(message, res.status);
      }
      const data = (await res.json()) as { token: CreatedApiToken };
      return data.token;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: MCP_TOKENS_QUERY_KEY });
    },
    onError: (error) => {
      toast.error(error.message || "Failed to create token.");
    },
  });
}

export function useRevokeApiTokenMutation() {
  const queryClient = useQueryClient();

  return useMutation<void, HttpError, number>({
    mutationFn: async (tokenId) => {
      const res = await fetch(`/api/tokens/${tokenId}`, {
        method: "DELETE",
        credentials: "same-origin",
      });
      if (!res.ok) {
        const message = await readErrorMessage(res, "Failed to revoke token.");
        throw new HttpError(message, res.status);
      }
    },
    onSuccess: () => {
      toast.success("Token revoked.");
      void queryClient.invalidateQueries({ queryKey: MCP_TOKENS_QUERY_KEY });
    },
    onError: (error) => {
      toast.error(error.message || "Failed to revoke token.");
    },
  });
}

export function useRevokeOAuthGrantMutation() {
  const queryClient = useQueryClient();

  return useMutation<void, HttpError, string>({
    mutationFn: async (clientId) => {
      const res = await fetch(
        `/api/oauth/grants/${encodeURIComponent(clientId)}`,
        {
          method: "DELETE",
          credentials: "same-origin",
        },
      );
      if (!res.ok) {
        const message = await readErrorMessage(res, "Failed to revoke app access.");
        throw new HttpError(message, res.status);
      }
    },
    onSuccess: () => {
      toast.success("Connected app access revoked.");
      void queryClient.invalidateQueries({ queryKey: MCP_TOKENS_QUERY_KEY });
    },
    onError: (error) => {
      toast.error(error.message || "Failed to revoke app access.");
    },
  });
}

export function useOAuthAuthorizeInfoQuery(searchQuery: string) {
  return useQuery<OAuthAuthorizeInfo, HttpError>({
    queryKey: ["mcp", "oauth", "authorize", searchQuery],
    queryFn: async ({ signal }) => {
      const suffix = searchQuery.startsWith("?") ? searchQuery : `?${searchQuery}`;
      const res = await fetch(`/api/oauth/authorize${suffix}`, {
        credentials: "same-origin",
        signal,
      });
      if (!res.ok) {
        const message = await readErrorMessage(res, "Invalid authorization request.");
        throw new HttpError(message, res.status);
      }
      return (await res.json()) as OAuthAuthorizeInfo;
    },
    retry: false,
  });
}

export function useOAuthAuthorizeDecisionMutation() {
  return useMutation<{ redirectUrl: string }, HttpError, OAuthAuthorizeDecisionInput>({
    gcTime: 0,
    mutationFn: async (input) => {
      const res = await fetch("/api/oauth/authorize", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(input),
      });
      if (!res.ok) {
        const message = await readErrorMessage(res, "Failed to complete authorization.");
        throw new HttpError(message, res.status);
      }
      return (await res.json()) as { redirectUrl: string };
    },
    onError: (error) => {
      toast.error(error.message || "Failed to complete authorization.");
    },
  });
}
