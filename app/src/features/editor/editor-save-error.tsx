import { Button } from "@/components/ui/button";

export function EditorSaveError({
  onRetry,
}: {
  onRetry: () => Promise<boolean>;
}) {
  return (
    <div
      role="alert"
      className="flex items-center gap-3 px-4 py-2 text-sm text-destructive"
    >
      Changes couldn’t be saved.
      <Button
        type="button"
        size="sm"
        variant="outline"
        onClick={() => void onRetry()}
      >
        Retry
      </Button>
    </div>
  );
}
