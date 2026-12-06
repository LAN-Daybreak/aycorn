import { useState } from "react";
import { CheckCircle2, Loader2, ShieldAlert, ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { useAuthMeQuery } from "@/features/auth/queries/useAuthQuery";
import {
  useOAuthAuthorizeDecisionMutation,
  useOAuthAuthorizeInfoQuery,
} from "@/features/mcp/queries/useMcpTokensQuery";

const FORBIDDEN_REDIRECT_PROTOCOLS = new Set([
  "javascript:",
  "data:",
  "vbscript:",
  "file:",
  "blob:",
  "about:",
  "ftp:",
  "ws:",
  "wss:",
  "intent:",
]);

const isSafeRedirectTarget = (raw: string): boolean => {
  try {
    const parsed = new URL(raw);
    return !FORBIDDEN_REDIRECT_PROTOCOLS.has(parsed.protocol.toLowerCase());
  } catch {
    return false;
  }
};

const extractRedirectHostLabel = (raw: string): string => {
  try {
    const parsed = new URL(raw);
    if (parsed.protocol === "https:" || parsed.protocol === "http:") {
      return parsed.origin;
    }
    return `${parsed.protocol}//${parsed.host || parsed.pathname}`;
  } catch {
    return raw;
  }
};

export function OAuthConsentPage() {
  const search = window.location.search;
  const params = new URLSearchParams(search);
  const { data: user } = useAuthMeQuery();
  const infoQuery = useOAuthAuthorizeInfoQuery(search);
  const decisionMutation = useOAuthAuthorizeDecisionMutation();
  const [completedDecision, setCompletedDecision] = useState<
    "approve" | "deny" | null
  >(null);

  const submitDecision = (decision: "approve" | "deny") => {
    if (completedDecision !== null) {
      return;
    }
    decisionMutation.mutate(
      {
        decision,
        clientId: params.get("client_id") ?? "",
        redirectUri: params.get("redirect_uri") ?? "",
        responseType: params.get("response_type") ?? "",
        scope: params.get("scope") ?? "",
        state: params.get("state") ?? "",
        codeChallenge: params.get("code_challenge") ?? "",
        codeChallengeMethod: params.get("code_challenge_method") ?? "",
        resource: params.get("resource") ?? "",
      },
      {
        onSuccess: ({ redirectUrl }) => {
          if (!isSafeRedirectTarget(redirectUrl)) {
            toast.error("Blocked unsafe redirect URI returned by server.");
            return;
          }
          setCompletedDecision(decision);
          window.location.assign(redirectUrl);
        },
      },
    );
  };

  if (infoQuery.isPending) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-background px-4 text-muted-foreground">
        <Loader2
          className="size-6 animate-spin"
          aria-label="Validating authorization request"
        />
      </main>
    );
  }

  if (infoQuery.isError || !infoQuery.data) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-background px-4 text-foreground">
        <Card className="w-full max-w-md">
          <CardHeader>
            <div className="flex items-center gap-2 text-destructive">
              <ShieldAlert className="size-5" />
              <CardTitle className="text-lg">
                Invalid authorization request
              </CardTitle>
            </div>
            <CardDescription>
              {infoQuery.error?.message ||
                "This OAuth authorization request is missing required parameters or is no longer valid."}
            </CardDescription>
          </CardHeader>
        </Card>
      </main>
    );
  }

  const info = infoQuery.data;

  if (completedDecision !== null) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-background px-4 py-8 text-foreground">
        <Card className="w-full max-w-md">
          <CardHeader>
            <div className="flex items-center gap-2 text-primary">
              <CheckCircle2 className="size-5" />
              <CardTitle className="text-lg">
                {completedDecision === "approve"
                  ? "Authorization approved"
                  : "Authorization denied"}
              </CardTitle>
            </div>
            <CardDescription>
              Redirecting back to{" "}
              <span className="font-mono text-foreground">
                {extractRedirectHostLabel(info.redirectUri)}
              </span>
              . If your app opened automatically, you can close this window.
            </CardDescription>
          </CardHeader>
        </Card>
      </main>
    );
  }

  const redirectHost = extractRedirectHostLabel(info.redirectUri);

  return (
    <main className="flex min-h-screen items-center justify-center bg-background px-4 py-8 text-foreground">
      <Card className="w-full max-w-md">
        <CardHeader>
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2 text-primary">
              <ShieldCheck className="size-5" />
              <CardTitle className="text-lg">Authorize MCP Client</CardTitle>
            </div>
            <Badge variant="outline">Unverified app</Badge>
          </div>
          <CardDescription>
            An application calling itself{" "}
            <span className="font-medium text-foreground">
              {info.clientName}
            </span>{" "}
            wants to connect to your Aycorn workspace.
          </CardDescription>
        </CardHeader>

        <CardContent className="space-y-4">
          <div className="space-y-1 rounded-md border border-border bg-muted/50 p-3 text-xs">
            <p className="font-medium text-foreground">
              Verify redirect destination before allowing
            </p>
            <p className="break-all font-mono text-sm font-semibold text-foreground">
              {redirectHost}
            </p>
            <p className="break-all font-mono text-muted-foreground">
              {info.redirectUri}
            </p>
          </div>

          {user && (
            <div className="rounded-md border border-border bg-muted/30 px-3 py-2 text-xs text-muted-foreground">
              Signed in as{" "}
              <span className="font-medium text-foreground">{user.name}</span> (
              {user.email})
            </div>
          )}

          <div className="space-y-2 text-sm">
            <p className="font-medium text-foreground">
              This will allow the client to:
            </p>
            <ul className="list-disc space-y-1 pl-5 text-muted-foreground">
              <li>Read projects, checklists, workflows, stages, and tasks</li>
              <li>Create, update, and delete tasks and task relationships</li>
            </ul>
          </div>

          <div className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2 text-xs">
            <span className="text-muted-foreground">Requested scope</span>
            <Badge variant="secondary">{info.scope}</Badge>
          </div>
        </CardContent>

        <CardFooter className="flex justify-end gap-2">
          <Button
            type="button"
            variant="outline"
            onClick={() => submitDecision("deny")}
            disabled={decisionMutation.isPending}
          >
            Deny
          </Button>
          <Button
            type="button"
            onClick={() => submitDecision("approve")}
            disabled={decisionMutation.isPending}
          >
            {decisionMutation.isPending ? "Authorizing..." : "Allow access"}
          </Button>
        </CardFooter>
      </Card>
    </main>
  );
}
