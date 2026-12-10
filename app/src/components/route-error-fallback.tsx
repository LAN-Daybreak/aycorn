import { Link, useRouter, type ErrorComponentProps } from "@tanstack/react-router";
import { RefreshCw, TriangleAlert } from "lucide-react";
import { Button } from "@/components/ui/button";

export function RouteErrorFallback({ error, reset }: ErrorComponentProps) {
  const router = useRouter();
  const message =
    error instanceof Error && error.message
      ? error.message
      : "An unexpected error occurred while rendering this page.";

  const handleRetry = () => {
    reset();
    void router.invalidate();
  };

  return (
    <div
      role="alert"
      className="flex flex-1 flex-col items-center justify-center gap-4 p-6 text-center"
    >
      <div className="flex size-12 items-center justify-center rounded-full bg-destructive/10 text-destructive">
        <TriangleAlert className="size-6" />
      </div>
      <div className="max-w-md space-y-1">
        <h1 className="text-lg font-semibold">Something went wrong</h1>
        <p className="text-sm text-muted-foreground break-words">{message}</p>
      </div>
      <div className="flex items-center gap-2">
        <Button variant="outline" onClick={handleRetry}>
          <RefreshCw />
          Try again
        </Button>
        <Button asChild>
          <Link to="/">Go to Projects</Link>
        </Button>
      </div>
    </div>
  );
}
