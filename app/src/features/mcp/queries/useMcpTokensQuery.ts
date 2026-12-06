import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import type { HttpError } from "@/features/auth/auth-session";
import type {
  CreatedApiToken,
  McpTokensResponse,
  OAuthAuthorizeDecisionInput,
  OAuthAuthorizeInfo,
} from "@/features/mcp/types";
import { apiJson, apiVoid } from "@/utils/api";

export const MCP_TOKENS_QUERY_KEY = ["mcp", "tokens"] as const;

export function useMcpTokensQuery() {
  return useQuery<McpTokensResponse>({
    queryKey: MCP_TOKENS_QUERY_KEY,
    queryFn: ({ signal }) =>
      apiJson<McpTokensResponse>("/api/tokens", {
        signal,
        errorMessage: "Failed to load tokens.",
      }),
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
      const data = await apiJson<{ token: CreatedApiToken }>("/api/tokens", {
        method: "POST",
        body: { name, expiresInDays },
        errorMessage: "Failed to create token.",
      });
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
    mutationFn: (tokenId) =>
      apiVoid(`/api/tokens/${tokenId}`, {
        method: "DELETE",
        errorMessage: "Failed to revoke token.",
      }),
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
    mutationFn: (clientId) =>
      apiVoid(`/api/oauth/grants/${encodeURIComponent(clientId)}`, {
        method: "DELETE",
        errorMessage: "Failed to revoke app access.",
      }),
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
    queryFn: ({ signal }) => {
      const suffix = searchQuery.startsWith("?") ? searchQuery : `?${searchQuery}`;
      return apiJson<OAuthAuthorizeInfo>(`/api/oauth/authorize${suffix}`, {
        signal,
        errorMessage: "Invalid authorization request.",
      });
    },
    retry: false,
  });
}

export function useOAuthAuthorizeDecisionMutation() {
  return useMutation<{ redirectUrl: string }, HttpError, OAuthAuthorizeDecisionInput>({
    gcTime: 0,
    mutationFn: (input) =>
      apiJson<{ redirectUrl: string }>("/api/oauth/authorize", {
        method: "POST",
        body: input,
        errorMessage: "Failed to complete authorization.",
      }),
    onError: (error) => {
      toast.error(error.message || "Failed to complete authorization.");
    },
  });
}
