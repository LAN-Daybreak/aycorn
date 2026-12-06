import { useState, type FormEvent, type MouseEvent } from "react";
import { Check, Copy, KeyRound, Trash2, X } from "lucide-react";
import { toast } from "sonner";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  useCreateApiTokenMutation,
  useRevokeApiTokenMutation,
} from "@/features/mcp/queries/useMcpTokensQuery";
import type { ApiToken, CreatedApiToken } from "@/features/mcp/types";

type ApiTokensCardProps = {
  tokens: ApiToken[];
  isLoading: boolean;
};

const formatDate = (ms: number | null): string => {
  if (ms === null) {
    return "Never";
  }
  return new Date(ms).toLocaleDateString(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
  });
};

const isExpired = (expiresAt: number | null): boolean =>
  expiresAt !== null && expiresAt <= Date.now();

export function ApiTokensCard({ tokens, isLoading }: ApiTokensCardProps) {
  const [name, setName] = useState("");
  const [expiryValue, setExpiryValue] = useState("90");
  const [createdToken, setCreatedToken] = useState<CreatedApiToken | null>(null);
  const [copiedNew, setCopiedNew] = useState(false);
  const [revokeTarget, setRevokeTarget] = useState<ApiToken | null>(null);

  const createMutation = useCreateApiTokenMutation();
  const revokeMutation = useRevokeApiTokenMutation();

  const handleCreate = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      return;
    }
    const expiresInDays =
      expiryValue === "never" ? null : Number.parseInt(expiryValue, 10);

    createMutation.mutate(
      { name: trimmed, expiresInDays },
      {
        onSuccess: (created) => {
          setName("");
          setCreatedToken(created);
          setCopiedNew(false);
          createMutation.reset();
          toast.success("Personal access token created.");
        },
      },
    );
  };

  const handleCopyCreated = async () => {
    if (!createdToken) {
      return;
    }
    try {
      await navigator.clipboard.writeText(createdToken.token);
      setCopiedNew(true);
      toast.success("Token copied to clipboard.");
    } catch {
      toast.error("Could not copy token.");
    }
  };

  const handleConfirmRevoke = (e: MouseEvent<HTMLButtonElement>) => {
    e.preventDefault();
    if (!revokeTarget) {
      return;
    }
    const targetId = revokeTarget.id;
    revokeMutation.mutate(targetId, {
      onSuccess: () => {
        if (createdToken?.id === targetId) {
          setCreatedToken(null);
        }
        setRevokeTarget(null);
      },
    });
  };

  return (
    <>
      <Card>
        <CardHeader>
          <CardTitle className="text-base">Personal Access Tokens</CardTitle>
          <CardDescription>
            Create Bearer tokens for MCP clients like Claude Code or Cursor.
            Tokens grant access to your Aycorn workspace and are shown only once.
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-5">
          <form
            onSubmit={handleCreate}
            className="flex flex-col gap-3 sm:flex-row sm:items-end"
          >
            <div className="flex-1 space-y-1.5">
              <Label htmlFor="mcp-token-name">Token name</Label>
              <Input
                id="mcp-token-name"
                placeholder="e.g. Claude Code (MacBook)"
                value={name}
                onChange={(e) => setName(e.target.value)}
                maxLength={100}
                disabled={createMutation.isPending}
                required
              />
            </div>

            <div className="w-full space-y-1.5 sm:w-40">
              <Label htmlFor="mcp-token-expiry">Expiration</Label>
              <Select
                value={expiryValue}
                onValueChange={setExpiryValue}
                disabled={createMutation.isPending}
              >
                <SelectTrigger id="mcp-token-expiry">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="30">30 days</SelectItem>
                  <SelectItem value="90">90 days</SelectItem>
                  <SelectItem value="365">1 year</SelectItem>
                  <SelectItem value="never">No expiration</SelectItem>
                </SelectContent>
              </Select>
            </div>

            <Button
              type="submit"
              disabled={createMutation.isPending || name.trim() === ""}
            >
              {createMutation.isPending ? "Creating..." : "Create token"}
            </Button>
          </form>

          {createdToken && (
            <div
              role="status"
              className="space-y-2 rounded-md border border-border bg-muted/50 p-3"
            >
              <div className="flex items-start justify-between gap-2">
                <div className="space-y-0.5">
                  <p className="text-sm font-medium text-foreground">
                    Copy your new token now
                  </p>
                  <p className="text-xs text-muted-foreground">
                    For security, you won&apos;t be able to view this token again
                    after leaving this view.
                  </p>
                </div>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="size-7 p-0"
                  onClick={() => setCreatedToken(null)}
                  aria-label="Dismiss new token"
                >
                  <X className="size-4" />
                </Button>
              </div>
              <div className="flex items-center gap-2 rounded-md border border-border bg-background px-3 py-2">
                <code className="flex-1 break-all text-xs text-foreground">
                  {createdToken.token}
                </code>
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  onClick={() => void handleCopyCreated()}
                >
                  {copiedNew ? (
                    <>
                      <Check className="mr-1.5 size-3.5" />
                      Copied
                    </>
                  ) : (
                    <>
                      <Copy className="mr-1.5 size-3.5" />
                      Copy
                    </>
                  )}
                </Button>
              </div>
            </div>
          )}

          {isLoading ? (
            <p className="text-sm text-muted-foreground">Loading tokens...</p>
          ) : tokens.length === 0 ? (
            <div className="flex items-center gap-3 rounded-md border border-dashed border-border p-4 text-sm text-muted-foreground">
              <KeyRound className="size-4 shrink-0" />
              <span>No personal access tokens yet.</span>
            </div>
          ) : (
            <TooltipProvider>
              <ul className="divide-y divide-border rounded-md border border-border">
                {tokens.map((tok) => {
                  const expired = isExpired(tok.expiresAt);
                  return (
                    <li
                      key={tok.id}
                      className="flex items-center justify-between gap-3 px-3.5 py-3"
                    >
                      <div className="min-w-0 flex-1 space-y-1">
                        <div className="flex items-center gap-2">
                          <Tooltip>
                            <TooltipTrigger asChild>
                              <span className="truncate text-sm font-medium text-foreground">
                                {tok.name}
                              </span>
                            </TooltipTrigger>
                            <TooltipContent>{tok.name}</TooltipContent>
                          </Tooltip>
                          <code className="shrink-0 rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">
                            {tok.tokenPrefix}...
                          </code>
                          {expired && (
                            <Badge variant="destructive">Expired</Badge>
                          )}
                        </div>
                        <p className="text-xs text-muted-foreground">
                          Created {formatDate(tok.createdAt)} &middot; Last used{" "}
                          {formatDate(tok.lastUsedAt)} &middot; Expires{" "}
                          {formatDate(tok.expiresAt)}
                        </p>
                      </div>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        className="shrink-0 text-destructive hover:text-destructive"
                        onClick={() => setRevokeTarget(tok)}
                        disabled={revokeMutation.isPending}
                      >
                        <Trash2 className="mr-1.5 size-3.5" />
                        Revoke
                      </Button>
                    </li>
                  );
                })}
              </ul>
            </TooltipProvider>
          )}
        </CardContent>
      </Card>

      <AlertDialog
        open={revokeTarget !== null}
        onOpenChange={(open) => {
          if (!open) {
            setRevokeTarget(null);
          }
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Revoke personal access token?</AlertDialogTitle>
            <AlertDialogDescription>
              Any MCP client using{" "}
              <span className="font-medium text-foreground">
                {revokeTarget?.name}
              </span>{" "}
              will immediately lose access to Aycorn. This cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={revokeMutation.isPending}>
              Cancel
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={handleConfirmRevoke}
              disabled={revokeMutation.isPending}
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
            >
              {revokeMutation.isPending ? "Revoking..." : "Revoke token"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
