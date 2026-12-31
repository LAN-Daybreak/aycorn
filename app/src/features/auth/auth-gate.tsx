import type React from "react";
import { useEffect } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { GitHubProvider } from "@/features/reviews/github-provider";
import { LoginPage } from "@/features/auth/login-page";
import { useAuthMeQuery } from "@/features/auth/queries/useAuthQuery";
import {
  DEFAULT_COLOR_THEME,
  applyColorTheme,
  syncUserColorTheme,
} from "@/features/theme/theme-registry";

export function AuthGate({ children }: { children: React.ReactNode }) {
  const { data: user, isPending, isError, refetch } = useAuthMeQuery();

  useEffect(() => {
    if (user) {
      syncUserColorTheme(user.theme);
    } else if (!isPending && !isError) {
      applyColorTheme(DEFAULT_COLOR_THEME);
    }
  }, [user, isPending, isError]);

  if (isPending) {
    return (
      <div
        className="flex min-h-screen items-center justify-center bg-background text-muted-foreground"
        role="status"
        aria-label="Checking session"
      >
        <Loader2 className="size-6 animate-spin" />
      </div>
    );
  }

  // Keep the signed-in shell (and in-memory GitHub session) mounted during
  // transient background /me refetch errors when a user is already loaded.
  if (isError && !user) {
    return (
      <main className="flex min-h-screen items-center justify-center bg-background px-4 text-foreground">
        <Card className="w-full max-w-sm">
          <CardHeader>
            <CardTitle className="text-lg">Connection error</CardTitle>
            <CardDescription>
              Could not reach the server to verify your session.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <Button
              type="button"
              className="w-full"
              onClick={() => void refetch()}
            >
              Try again
            </Button>
          </CardContent>
        </Card>
      </main>
    );
  }

  if (!user) {
    return <LoginPage />;
  }

  return <GitHubProvider key={user.id}>{children}</GitHubProvider>;
}
