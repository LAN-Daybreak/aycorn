import {
  ArrowLeftIcon,
  ArrowRightIcon,
  Link2Icon,
  PlusIcon,
} from "lucide-react";
import { toast } from "sonner";
import { TruncatedText } from "@/components/truncated-text";
import { Button } from "@/components/ui/button";
import { useDocumentLinkMutations } from "@/features/documents/queries/useDocumentLinkMutations";
import { useDocumentLinksQuery } from "@/features/documents/queries/useDocumentLinksQuery";

export function DocumentChainBar({
  projectId,
  documentId,
  onBeforeNavigate,
  onNavigateDocument,
}: {
  projectId: number;
  documentId: number;
  onBeforeNavigate?: () => Promise<boolean>;
  onNavigateDocument: (targetDocId: number, isNew?: boolean) => Promise<void> | void;
}) {
  const { data: links } = useDocumentLinksQuery(documentId, documentId > 0);
  const { createNextDocument } = useDocumentLinkMutations(projectId);

  const prev = links?.previous[0];
  const next = links?.next[0];
  const hasChain = Boolean(prev || next);

  const handleAddNext = async () => {
    try {
      if (onBeforeNavigate && !(await onBeforeNavigate())) return;
      const created = await createNextDocument.mutateAsync({ documentId });
      toast("Created next document in chain");
      await onNavigateDocument(created.id, true);
    } catch {
      // Mutation onError shows toast.
    }
  };

  if (!hasChain) {
    return null;
  }

  return (
    <nav
      aria-label="Document sequence chain"
      className="flex flex-wrap items-center justify-between gap-2 rounded-md border bg-muted/30 px-2.5 py-1.5"
    >
      <div className="flex min-w-0 flex-1 items-center gap-1">
        {prev ? (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-7 max-w-[48%] gap-1 px-2 text-xs"
            onClick={() => void onNavigateDocument(prev.documentId)}
          >
            <ArrowLeftIcon className="size-3.5 shrink-0 text-primary" />
            <span className="sr-only">Previous: </span>
            <TruncatedText
              text={prev.title}
              fallback="Untitled Document"
              className="truncate"
            />
          </Button>
        ) : (
          <span className="px-2 text-xs text-muted-foreground">
            Start of chain
          </span>
        )}
      </div>

      <span className="hidden items-center gap-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground sm:inline-flex">
        <Link2Icon className="size-3 text-primary" />
        Chain
      </span>

      <div className="flex min-w-0 flex-1 items-center justify-end gap-1">
        {next ? (
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-7 max-w-[48%] gap-1 px-2 text-xs"
            onClick={() => void onNavigateDocument(next.documentId)}
          >
            <span className="sr-only">Next: </span>
            <TruncatedText
              text={next.title}
              fallback="Untitled Document"
              className="truncate"
            />
            <ArrowRightIcon className="size-3.5 shrink-0 text-primary" />
          </Button>
        ) : null}

        <Button
          type="button"
          variant="outline"
          size="sm"
          className="h-7 shrink-0 gap-1 px-2 text-xs"
          disabled={createNextDocument.isPending}
          onClick={() => void handleAddNext()}
        >
          <PlusIcon className="size-3" />
          Next in Chain
        </Button>
      </div>
    </nav>
  );
}
