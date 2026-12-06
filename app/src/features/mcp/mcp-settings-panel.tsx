import { ApiTokensCard } from "@/features/mcp/api-tokens-card";
import { McpEndpointCard } from "@/features/mcp/mcp-endpoint-card";
import { OAuthGrantsCard } from "@/features/mcp/oauth-grants-card";
import { useMcpTokensQuery } from "@/features/mcp/queries/useMcpTokensQuery";

export function McpSettingsPanel() {
  const { data, isPending, isError, error } = useMcpTokensQuery();

  return (
    <div className="flex max-w-2xl flex-col gap-6 pb-8">
      {isError && (
        <p role="alert" className="text-sm text-destructive">
          {error.message || "Failed to load MCP settings."}
        </p>
      )}
      <McpEndpointCard mcpEndpoint={data?.mcpEndpoint ?? ""} />
      <ApiTokensCard tokens={data?.tokens ?? []} isLoading={isPending} />
      <OAuthGrantsCard
        grants={data?.oauthGrants ?? []}
        isLoading={isPending}
      />
    </div>
  );
}
