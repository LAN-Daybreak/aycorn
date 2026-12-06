import { useState } from "react";
import { Check, Copy } from "lucide-react";
import { toast } from "sonner";
import { copyToClipboard } from "@/utils/clipboard";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";

type McpEndpointCardProps = {
  mcpEndpoint: string;
};

export function McpEndpointCard({ mcpEndpoint }: McpEndpointCardProps) {
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  const endpoint = mcpEndpoint || `${window.location.origin}/mcp`;

  const bearerSnippet = JSON.stringify(
    {
      mcpServers: {
        aycorn: {
          type: "http",
          url: endpoint,
          headers: {
            Authorization: "Bearer ayc_YOUR_TOKEN_HERE",
          },
        },
      },
    },
    null,
    2,
  );

  const handleCopy = async (key: string, value: string, label: string) => {
    try {
      await copyToClipboard(value);
      setCopiedKey(key);
      toast.success(`${label} copied.`);
      window.setTimeout(() => {
        setCopiedKey((current) => (current === key ? null : current));
      }, 2000);
    } catch {
      toast.error(`Could not copy ${label.toLowerCase()}.`);
    }
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">MCP Server Endpoint</CardTitle>
        <CardDescription>
          Connect AI clients using OAuth 2.1 (recommended for Claude.ai, ChatGPT,
          and Claude Desktop) or a Personal Access Token header (Claude Code,
          Cursor, and CLI tools).
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <TooltipProvider>
          <div className="flex items-center gap-2 rounded-md border border-border bg-muted/40 px-3 py-2">
            <Tooltip>
              <TooltipTrigger asChild>
                <code className="flex-1 truncate text-xs text-foreground">
                  {endpoint}
                </code>
              </TooltipTrigger>
              <TooltipContent>{endpoint}</TooltipContent>
            </Tooltip>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              onClick={() =>
                void handleCopy("endpoint", endpoint, "Endpoint URL")
              }
            >
              {copiedKey === "endpoint" ? (
                <Check className="size-4" />
              ) : (
                <Copy className="size-4" />
              )}
              <span className="sr-only">Copy endpoint URL</span>
            </Button>
          </div>
        </TooltipProvider>

        <div className="space-y-1.5">
          <div className="flex items-center justify-between">
            <p className="text-xs font-medium text-muted-foreground">
              Bearer token client config example
            </p>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 px-2 text-xs"
              onClick={() =>
                void handleCopy("snippet", bearerSnippet, "Config snippet")
              }
            >
              {copiedKey === "snippet" ? (
                <Check className="mr-1 size-3.5" />
              ) : (
                <Copy className="mr-1 size-3.5" />
              )}
              Copy
            </Button>
          </div>
          <pre className="overflow-x-auto rounded-md border border-border bg-muted/40 p-3 text-xs text-foreground">
            <code>{bearerSnippet}</code>
          </pre>
        </div>
      </CardContent>
    </Card>
  );
}
