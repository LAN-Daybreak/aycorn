import { useNavigate } from "@tanstack/react-router";
import {
  ArrowLeftIcon,
  ArrowRightIcon,
  CornerDownRightIcon,
  FileIcon,
  FileTextIcon,
  Link2Icon,
  Maximize2Icon,
  PanelRightOpenIcon,
  PlusIcon,
  XIcon,
} from "lucide-react";
import { toast } from "sonner";
import { TruncatedText } from "@/components/truncated-text";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { DocumentTagBadge } from "@/features/documents/document-tag-badge";
import type {
  DocumentGraphNode,
  DocumentLinkNeighbor,
} from "@/features/documents/document-types";
import { LinkDocumentPopover } from "@/features/documents/link-document-popover";
import { useDocumentLinkMutations } from "@/features/documents/queries/useDocumentLinkMutations";
import { useDocumentLinksQuery } from "@/features/documents/queries/useDocumentLinksQuery";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

function InspectorNeighborGroup({
  label,
  items,
  onFocusNode,
}: {
  label: string;
  items: DocumentLinkNeighbor[];
  onFocusNode: (docId: number) => void;
}) {
  if (items.length === 0) return null;
  return (
    <div className="space-y-1">
      <p className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
        {label}
      </p>
      <div className="flex flex-wrap gap-1">
        {items.map((item) => (
          <button
            key={`${item.linkId}-${item.documentId}`}
            type="button"
            onClick={() => onFocusNode(item.documentId)}
            className="inline-flex max-w-full items-center gap-1 rounded-md border bg-background px-1.5 py-0.5 text-xs text-foreground transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <TruncatedText
              text={item.title}
              fallback="Untitled Document"
              className="max-w-44"
            />
            {item.isOutdated && (
              <span className="text-[10px] text-muted-foreground">(old)</span>
            )}
          </button>
        ))}
      </div>
    </div>
  );
}

export function DocumentGraphInspector({
  projectId,
  node,
  onClose,
  onFocusNode,
  onOpenEditor,
}: {
  projectId: number;
  node: DocumentGraphNode;
  onClose: () => void;
  onFocusNode: (docId: number) => void;
  onOpenEditor: (docId: number, isNew?: boolean) => void;
}) {
  const navigate = useNavigate();
  const { data: links, isPending: linksPending } = useDocumentLinksQuery(
    node.id,
    node.id > 0,
  );
  const { createNextDocument, createSubDocument } =
    useDocumentLinkMutations(projectId);

  const handleCreateNext = async () => {
    try {
      const created = await createNextDocument.mutateAsync({
        documentId: node.id,
      });
      toast(`Created next document in chain`);
      onFocusNode(created.id);
      onOpenEditor(created.id, true);
    } catch {
      // Mutation toast handles error.
    }
  };

  const handleCreateSub = async () => {
    try {
      const created = await createSubDocument.mutateAsync({
        parentDocumentId: node.id,
        insertReference: true,
      });
      toast(`Created sub-document`);
      onFocusNode(created.id);
      onOpenEditor(created.id, true);
    } catch {
      // Mutation toast handles error.
    }
  };

  return (
    <aside
      aria-label={`Inspector for ${node.title}`}
      className="absolute top-3 right-3 z-10 flex max-h-[calc(100%-1.5rem)] w-80 max-w-[calc(100%-1.5rem)] flex-col overflow-hidden rounded-lg border bg-card/95 shadow-lg backdrop-blur-sm"
    >
      <div className="flex items-start justify-between gap-2 border-b px-3 py-2.5">
        <div className="min-w-0 flex-1 space-y-1">
          <div className="flex items-center gap-1.5">
            {node.kind === "pdf" ? (
              <FileIcon className="size-4 shrink-0 text-muted-foreground" />
            ) : (
              <FileTextIcon className="size-4 shrink-0 text-primary" />
            )}
            <TruncatedText
              text={node.title}
              fallback="Untitled Document"
              className="text-sm font-semibold text-foreground"
            />
          </div>
          <div className="flex flex-wrap items-center gap-1">
            {node.isOutdated && (
              <Badge
                variant="secondary"
                className={cn("text-[10px]", stageBadgeClass("amber"))}
              >
                Outdated
              </Badge>
            )}
            {node.tags.map((tag) => (
              <DocumentTagBadge key={tag.id} tag={tag} />
            ))}
          </div>
        </div>

        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label="Close inspector"
          onClick={onClose}
          className="size-6 shrink-0"
        >
          <XIcon className="size-3.5" />
        </Button>
      </div>

      <div className="flex-1 space-y-3 overflow-y-auto px-3 py-2.5">
        {node.linkedTasks.length > 0 && (
          <div className="space-y-1">
            <p className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
              Linked tasks
            </p>
            <div className="flex flex-wrap gap-1">
              {node.linkedTasks.map((t) => (
                <Badge key={t.id} variant="outline" className="text-[11px]">
                  <TruncatedText text={t.name} className="max-w-44" />
                </Badge>
              ))}
            </div>
          </div>
        )}

        {linksPending ? (
          <div className="space-y-2">
            <Skeleton className="h-5 w-32" />
            <Skeleton className="h-7 w-full" />
          </div>
        ) : links ? (
          <div className="space-y-2.5">
            {(links.previous.length > 0 || links.next.length > 0) && (
              <div className="space-y-1">
                <p className="text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                  Sequence chain
                </p>
                <div className="flex flex-wrap gap-1">
                  {links.previous.map((item) => (
                    <button
                      key={`prev-${item.linkId}`}
                      type="button"
                      onClick={() => onFocusNode(item.documentId)}
                      className="inline-flex max-w-full items-center gap-1 rounded-md border bg-background px-1.5 py-0.5 text-xs hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <ArrowLeftIcon className="size-3 shrink-0 text-primary" />
                      <TruncatedText text={item.title} className="max-w-36" />
                    </button>
                  ))}
                  {links.next.map((item) => (
                    <button
                      key={`next-${item.linkId}`}
                      type="button"
                      onClick={() => onFocusNode(item.documentId)}
                      className="inline-flex max-w-full items-center gap-1 rounded-md border bg-background px-1.5 py-0.5 text-xs hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <TruncatedText text={item.title} className="max-w-36" />
                      <ArrowRightIcon className="size-3 shrink-0 text-primary" />
                    </button>
                  ))}
                </div>
              </div>
            )}

            <InspectorNeighborGroup
              label="Parent"
              items={links.parents}
              onFocusNode={onFocusNode}
            />
            <InspectorNeighborGroup
              label="Sub-documents"
              items={links.subDocuments}
              onFocusNode={onFocusNode}
            />
            <InspectorNeighborGroup
              label="Related & references"
              items={links.outgoing}
              onFocusNode={onFocusNode}
            />
            <InspectorNeighborGroup
              label="Backlinks"
              items={links.backlinks}
              onFocusNode={onFocusNode}
            />

            {links.previous.length === 0 &&
              links.next.length === 0 &&
              links.parents.length === 0 &&
              links.subDocuments.length === 0 &&
              links.outgoing.length === 0 &&
              links.backlinks.length === 0 && (
                <p className="text-xs text-muted-foreground">
                  No document links yet. Connect it to a chain, sub-document, or
                  related doc below.
                </p>
              )}
          </div>
        ) : null}
      </div>

      <div className="space-y-1.5 border-t bg-muted/20 p-2.5">
        <div className="grid grid-cols-2 gap-1.5">
          <Button
            type="button"
            size="sm"
            className="h-7 gap-1 text-xs"
            onClick={() => onOpenEditor(node.id)}
          >
            <PanelRightOpenIcon className="size-3.5" />
            Open Editor
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 gap-1 text-xs"
            onClick={() =>
              void navigate({
                to: "/document/$documentId",
                params: { documentId: String(node.id) },
              })
            }
          >
            <Maximize2Icon className="size-3.5" />
            Full Screen
          </Button>
        </div>

        <div className="flex flex-wrap gap-1.5">
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 flex-1 gap-1 px-2 text-xs"
            disabled={createNextDocument.isPending}
            onClick={() => void handleCreateNext()}
          >
            <PlusIcon className="size-3" />
            Next in Chain
          </Button>
          <Button
            type="button"
            size="sm"
            variant="outline"
            className="h-7 flex-1 gap-1 px-2 text-xs"
            disabled={createSubDocument.isPending}
            onClick={() => void handleCreateSub()}
          >
            <CornerDownRightIcon className="size-3" />
            Sub-doc
          </Button>
          <LinkDocumentPopover
            projectId={projectId}
            documentId={node.id}
            align="end"
            trigger={
              <Button
                type="button"
                size="sm"
                variant="outline"
                className="h-7 gap-1 px-2 text-xs"
              >
                <Link2Icon className="size-3" />
                Link to...
              </Button>
            }
          />
        </div>
      </div>
    </aside>
  );
}
