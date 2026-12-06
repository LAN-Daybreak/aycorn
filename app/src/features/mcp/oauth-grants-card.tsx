import { useState } from "react";
import { ShieldCheck, Trash2 } from "lucide-react";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { Badge } from "@/components/ui/badge";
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
import { useRevokeOAuthGrantMutation } from "@/features/mcp/queries/useMcpTokensQuery";
import type { OAuthGrant } from "@/features/mcp/types";
import { formatMonthDay } from "@/utils/date";

type OAuthGrantsCardProps = {
  grants: OAuthGrant[];
  isLoading: boolean;
};

const formatDate = (ms: number | null): string =>
  ms === null ? "Never" : formatMonthDay(new Date(ms), true);

export function OAuthGrantsCard({ grants, isLoading }: OAuthGrantsCardProps) {
  const [revokeTarget, setRevokeTarget] = useState<OAuthGrant | null>(null);
  const revokeMutation = useRevokeOAuthGrantMutation();

  const handleConfirmRevoke = () => {
    if (!revokeTarget) {
      return;
    }
    revokeMutation.mutate(revokeTarget.clientId, {
      onSuccess: () => {
        setRevokeTarget(null);
      },
    });
  };

  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Connected OAuth Apps</CardTitle>
          <CardDescription>
            MCP clients authorized through your Aycorn sign-in. Revoking an app
            invalidates its access and refresh tokens immediately.
          </CardDescription>
        </CardHeader>
        <CardContent>
          {isLoading ? (
            <p className="text-sm text-muted-foreground">
              Loading connected apps...
            </p>
          ) : grants.length === 0 ? (
            <div className="flex items-center gap-3 rounded-md border border-dashed border-border p-4 text-sm text-muted-foreground">
              <ShieldCheck className="size-4 shrink-0" />
              <span>No OAuth MCP apps connected yet.</span>
            </div>
          ) : (
            <TooltipProvider>
              <ul className="divide-y divide-border rounded-md border border-border">
                {grants.map((grant) => (
                  <li
                    key={grant.clientId}
                    className="flex items-center justify-between gap-3 px-3.5 py-3"
                  >
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex items-center gap-2">
                        <Tooltip>
                          <TooltipTrigger asChild>
                            <span className="truncate text-sm font-medium text-foreground">
                              {grant.clientName}
                            </span>
                          </TooltipTrigger>
                          <TooltipContent>{grant.clientName}</TooltipContent>
                        </Tooltip>
                        {grant.scope && (
                          <Badge variant="secondary">{grant.scope}</Badge>
                        )}
                      </div>
                      <p className="text-xs text-muted-foreground">
                        Authorized {formatDate(grant.createdAt)} &middot; Last
                        used {formatDate(grant.lastUsedAt)}
                      </p>
                    </div>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      className="shrink-0 text-destructive hover:text-destructive"
                      onClick={() => setRevokeTarget(grant)}
                      disabled={revokeMutation.isPending}
                    >
                      <Trash2 className="mr-1.5 size-3.5" />
                      Revoke
                    </Button>
                  </li>
                ))}
              </ul>
            </TooltipProvider>
          )}
        </CardContent>
      </Card>

      <ConfirmDeleteDialog
        open={revokeTarget !== null}
        onOpenChange={(open) => {
          if (!open) setRevokeTarget(null);
        }}
        title="Revoke OAuth app access?"
        description={
          <>
            <span className="font-medium text-foreground">
              {revokeTarget?.clientName}
            </span>{" "}
            will immediately lose access to your Aycorn MCP server and will need
            to re-authorize to reconnect.
          </>
        }
        confirmLabel={revokeMutation.isPending ? "Revoking..." : "Revoke access"}
        busy={revokeMutation.isPending}
        onConfirm={handleConfirmRevoke}
      />
    </>
  );
}
