import {
  Link,
  useRouter,
  type ErrorComponentProps,
} from "@tanstack/react-router";
import { AlertTriangle, Home, RotateCcw } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";

export function RouteErrorFallback({ error, reset }: ErrorComponentProps) {
  const router = useRouter();
  const message =
    error instanceof Error && error.message.trim().length > 0
      ? error.message
      : null;

  const handleRetry = () => {
    reset();
    void router.invalidate();
  };

  return (
    <div
      role="alert"
      className="flex min-h-[60svh] w-full flex-1 items-center justify-center bg-background p-6 text-foreground"
    >
      <Card className="w-full max-w-md">
        <CardHeader>
          <div className="mb-1 flex size-10 items-center justify-center rounded-lg bg-destructive/10 text-destructive">
            <AlertTriangle className="size-5" aria-hidden="true" />
          </div>
          <CardTitle className="text-lg">Something went wrong</CardTitle>
          <CardDescription>
            This page ran into an unexpected error. You can try loading it again
            or return home.
          </CardDescription>
        </CardHeader>
        {message && (
          <CardContent>
            <p className="rounded-md border border-border bg-muted px-3 py-2 font-mono text-xs text-muted-foreground break-words">
              {message}
            </p>
          </CardContent>
        )}
        <CardFooter className="flex flex-wrap gap-2">
          <Button type="button" onClick={handleRetry}>
            <RotateCcw className="size-4" aria-hidden="true" />
            Try again
          </Button>
          <Button variant="outline" asChild>
            <Link to="/" onClick={reset}>
              <Home className="size-4" aria-hidden="true" />
              Go home
            </Link>
          </Button>
        </CardFooter>
      </Card>
    </div>
  );
}
