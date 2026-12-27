import { useId, useRef, useState, type FormEvent, type RefObject } from "react";
import { useNavigate, useParams } from "@tanstack/react-router";
import { Copy } from "lucide-react";
import { toast } from "sonner";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  useDeleteProjectMutation,
  useProjectDeletionSummaryQuery,
} from "@/features/projects/queries/useProjects";
import { copyToClipboard } from "@/utils/clipboard";
import { pluralize } from "@/utils/pluralize";

type Props = {
  projectId: number;
  triggerRef: RefObject<HTMLButtonElement | null>;
  onClose: () => void;
};

export function DeleteProjectDialog({ projectId, triggerRef, onClose }: Props) {
  const navigate = useNavigate();
  const { projectId: currentProjectId } = useParams({ strict: false });
  const inputId = useId();
  const inputRef = useRef<HTMLInputElement>(null);
  const [input, setInput] = useState("");
  const submitting = useRef(false);
  const summary = useProjectDeletionSummaryQuery(projectId);
  const deletion = useDeleteProjectMutation();
  const busy = deletion.isPending;
  const ready = summary.isSuccess && !summary.isFetching;
  const name = summary.data?.Name || "New Project";
  const mismatch = ready && !name.startsWith(input);
  const canDelete = ready && input === name && !busy;

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!canDelete || submitting.current) return;
    submitting.current = true;
    deletion.mutate(
      { projectId, name },
      {
        onSuccess: () => {
          onClose();
          if (Number(currentProjectId) === projectId) {
            void navigate({ to: "/", replace: true });
          }
        },
        onError: () => {
          submitting.current = false;
          inputRef.current?.focus();
        },
      },
    );
  };

  const handleCopy = async () => {
    try {
      await copyToClipboard(name);
      toast("Project name copied.");
      inputRef.current?.focus();
    } catch {
      toast.error("Failed to copy project name.");
    }
  };

  return (
    <AlertDialog
      open
      onOpenChange={(open) => {
        if (!open && !submitting.current) onClose();
      }}
    >
      <AlertDialogContent
        className="max-h-[90dvh] overflow-y-auto"
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          inputRef.current?.focus();
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          triggerRef.current?.focus();
        }}
      >
        <AlertDialogHeader>
          <AlertDialogTitle>Delete project</AlertDialogTitle>
          <AlertDialogDescription aria-live="polite" className="min-w-0">
            {summary.isError ? (
              "Could not load the project totals. Try again before deleting."
            ) : !ready ? (
              "Loading project totals..."
            ) : (
              <>
                <span className="mb-1 flex items-center justify-center gap-1 text-foreground sm:justify-start">
                  <strong className="whitespace-pre-wrap wrap-anywhere">
                    {name}
                  </strong>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Copy project name"
                    disabled={busy}
                    onClick={handleCopy}
                  >
                    <Copy />
                  </Button>
                </span>
                This will permanently delete{" "}
                {pluralize(summary.data.TaskCount, "task")},{" "}
                {pluralize(summary.data.ChecklistCount, "checklist")}, and{" "}
                {pluralize(summary.data.DocumentCount, "document")}. This cannot
                be undone.
              </>
            )}
          </AlertDialogDescription>
        </AlertDialogHeader>

        <form onSubmit={handleSubmit} className="grid gap-4" aria-busy={busy}>
          <div className="space-y-2">
            <Label htmlFor={inputId}>Enter the project name to confirm</Label>
            <Input
              id={inputId}
              ref={inputRef}
              autoComplete="off"
              autoCapitalize="none"
              spellCheck={false}
              readOnly={!ready || busy}
              value={input}
              onChange={(event) => setInput(event.target.value)}
              aria-invalid={mismatch}
              aria-describedby={mismatch ? `${inputId}-error` : undefined}
            />
            {mismatch && (
              <p id={`${inputId}-error`} className="text-sm text-destructive">
                The name must match exactly.
              </p>
            )}
            {deletion.isError && (
              <p role="alert" className="text-sm text-destructive">
                {deletion.error.message || "Failed to delete project."}
              </p>
            )}
          </div>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={busy}>Cancel</AlertDialogCancel>
            {summary.isError ? (
              <Button
                type="button"
                onClick={() => {
                  inputRef.current?.focus();
                  void summary.refetch();
                }}
              >
                Retry
              </Button>
            ) : (
              <Button type="submit" variant="destructive" disabled={!canDelete}>
                {busy ? "Deleting..." : "Delete project"}
              </Button>
            )}
          </AlertDialogFooter>
        </form>
      </AlertDialogContent>
    </AlertDialog>
  );
}
