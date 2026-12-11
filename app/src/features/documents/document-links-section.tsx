import {
  ArrowRightIcon,
  CornerDownRightIcon,
  CornerLeftUpIcon,
  FileIcon,
  FileTextIcon,
  Link2Icon,
  PlusIcon,
  XIcon,
} from "lucide-react";
import { toast } from "sonner";
import { TruncatedText } from "@/components/truncated-text";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { DocumentLinkNeighbor } from "@/features/documents/document-types";
import { LinkDocumentPopover } from "@/features/documents/link-document-popover";
import { useDocumentLinkMutations } from "@/features/documents/queries/useDocumentLinkMutations";
import { useDocumentLinksQuery } from "@/features/documents/queries/useDocumentLinksQuery";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

function LinkNeighborChips({
  items,
  allowUnlink,
  unlinkBusy,
  onOpenDocument,
  onUnlink,
}: {
  items: DocumentLinkNeighbor[];
  allowUnlink: boolean;
  unlinkBusy: boolean;
  onOpenDocument: (docId: number) => void;
  onUnlink: (item: DocumentLinkNeighbor) => void;
}) {
  return (
    <div className="flex flex-wrap gap-1.5">
      {items.map((item) => {
        const isAutoRef = item.linkType === "references";
        return (
          <div
            key={`${item.linkId}-${item.documentId}`}
            className="inline-flex max-w-full items-center gap-1 rounded-md border bg-background pl-2 pr-1 py-0.5 text-xs"
          >
            <button
              type="button"
              onClick={() => onOpenDocument(item.documentId)}
              className="inline-flex min-w-0 items-center gap-1 text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-xs"
            >
              {item.kind === "pdf" ? (
                <FileIcon className="size-3 shrink-0 text-muted-foreground" />
              ) : (
                <FileTextIcon className="size-3 shrink-0 text-muted-foreground" />
              )}
              <TruncatedText
                text={item.title}
                fallback="Untitled Document"
                className="max-w-44"
              />
            </button>

            {isAutoRef && (
              <Badge
                variant="secondary"
                className="px-1 py-0 text-[10px] font-normal text-muted-foreground"
              >
                auto
              </Badge>
            )}
            {item.isOutdated && (
              <Badge
                variant="secondary"
                className={cn("px-1 py-0 text-[10px]", stageBadgeClass("amber"))}
              >
                outdated
              </Badge>
            )}

            {allowUnlink && !isAutoRef && (
              <button
                type="button"
                aria-label={`Unlink ${item.title}`}
                disabled={unlinkBusy}
                onClick={() => onUnlink(item)}
                className="rounded p-0.5 text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <XIcon className="size-3" />
              </button>
            )}
          </div>
        );
      })}
    </div>
  );
}

export function DocumentLinksSection({
  projectId,
  documentId,
  onBeforeMutate,
  onNavigateDocument,
}: {
  projectId: number;
  documentId: number;
  onBeforeMutate?: () => Promise<void>;
  onNavigateDocument: (targetDocId: number, isNew?: boolean) => Promise<void> | void;
}) {
  const { data: links } = useDocumentLinksQuery(documentId, documentId > 0);
  const { deleteLink, createSubDocument, createNextDocument } =
    useDocumentLinkMutations(projectId);

  const handleUnlink = (item: DocumentLinkNeighbor) => {
    deleteLink.mutate(item.linkId, {
      onSuccess: () => {
        toast(`Unlinked "${item.title}"`);
      },
    });
  };

  const handleCreateSubDoc = async () => {
    try {
      await onBeforeMutate?.();
      const created = await createSubDocument.mutateAsync({
        parentDocumentId: documentId,
        insertReference: true,
      });
      toast("Created sub-document and added reference");
      await onNavigateDocument(created.id, true);
    } catch {
      // Mutation toast handles error.
    }
  };

  const handleCreateNext = async () => {
    try {
      await onBeforeMutate?.();
      const created = await createNextDocument.mutateAsync({ documentId });
      toast("Created next document in chain");
      await onNavigateDocument(created.id, true);
    } catch {
      // Mutation toast handles error.
    }
  };

  const hasParents = (links?.parents.length ?? 0) > 0;
  const hasSubDocs = (links?.subDocuments.length ?? 0) > 0;
  const hasOutgoing = (links?.outgoing.length ?? 0) > 0;
  const hasBacklinks = (links?.backlinks.length ?? 0) > 0;
  const hasChain =
    (links?.previous.length ?? 0) > 0 || (links?.next.length ?? 0) > 0;
  const hasAny = hasParents || hasSubDocs || hasOutgoing || hasBacklinks;

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
          <Link2Icon className="size-3.5" />
          Linked documents
        </span>

        <div className="flex flex-wrap items-center gap-1">
          {!hasChain && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-6 gap-1 px-2 text-xs text-muted-foreground hover:text-foreground"
              disabled={createNextDocument.isPending}
              onClick={() => void handleCreateNext()}
            >
              <ArrowRightIcon className="size-3" />
              Next in Chain
            </Button>
          )}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-6 gap-1 px-2 text-xs text-muted-foreground hover:text-foreground"
            disabled={createSubDocument.isPending}
            onClick={() => void handleCreateSubDoc()}
          >
            <CornerDownRightIcon className="size-3" />
            Sub-document
          </Button>
          <LinkDocumentPopover
            projectId={projectId}
            documentId={documentId}
            align="end"
            trigger={
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="h-6 gap-1 px-2 text-xs"
              >
                <PlusIcon className="size-3" />
                Link Document
              </Button>
            }
          />
        </div>
      </div>

      {hasAny && links && (
        <div className="space-y-2 rounded-md border bg-muted/20 p-2.5">
          {hasParents && (
            <div className="space-y-1">
              <p className="inline-flex items-center gap-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                <CornerLeftUpIcon className="size-3" />
                Parent
              </p>
              <LinkNeighborChips
                items={links.parents}
                allowUnlink={true}
                unlinkBusy={deleteLink.isPending}
                onOpenDocument={(id) => void onNavigateDocument(id)}
                onUnlink={handleUnlink}
              />
            </div>
          )}

          {hasSubDocs && (
            <div className="space-y-1">
              <p className="inline-flex items-center gap-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                <CornerDownRightIcon className="size-3" />
                Sub-documents
              </p>
              <LinkNeighborChips
                items={links.subDocuments}
                allowUnlink={true}
                unlinkBusy={deleteLink.isPending}
                onOpenDocument={(id) => void onNavigateDocument(id)}
                onUnlink={handleUnlink}
              />
            </div>
          )}

          {hasOutgoing && (
            <div className="space-y-1">
              <p className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                Related &amp; references
              </p>
              <LinkNeighborChips
                items={links.outgoing}
                allowUnlink={true}
                unlinkBusy={deleteLink.isPending}
                onOpenDocument={(id) => void onNavigateDocument(id)}
                onUnlink={handleUnlink}
              />
            </div>
          )}

          {hasBacklinks && (
            <div className="space-y-1">
              <p className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                Backlinks
              </p>
              <LinkNeighborChips
                items={links.backlinks}
                allowUnlink={true}
                unlinkBusy={deleteLink.isPending}
                onOpenDocument={(id) => void onNavigateDocument(id)}
                onUnlink={handleUnlink}
              />
            </div>
          )}
        </div>
      )}
    </div>
  );
}
