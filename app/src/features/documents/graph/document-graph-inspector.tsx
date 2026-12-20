import { memo } from "react";
import { FileIcon, FileTextIcon, XIcon } from "lucide-react";
import { TruncatedText } from "@/components/truncated-text";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { DocumentTagBadge } from "@/features/documents/document-tag-badge";
import type { DocumentGraphNode } from "@/features/documents/document-types";
import { InspectorActions } from "@/features/documents/graph/document-graph-inspector/inspector-actions";
import { InspectorNeighborGroup } from "@/features/documents/graph/document-graph-inspector/inspector-neighbor-group";
import { useDocumentLinksQuery } from "@/features/documents/queries/useDocumentLinksQuery";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

/**
 * Side panel for the selected graph node: tags, linked tasks, neighbours, and
 * actions. Memoized because the graph view re-renders every animation frame.
 */
export const DocumentGraphInspector = memo(function DocumentGraphInspector({
  projectId,
  node,
  onClose,
  onSelectNeighbor,
  onCreated,
  onOpenEditor,
}: {
  projectId: number;
  node: DocumentGraphNode;
  onClose: () => void;
  onSelectNeighbor: (docId: number) => void;
  onCreated: (docId: number) => void;
  onOpenEditor: (docId: number, isNew?: boolean) => void;
}) {
  const { data: links, isPending: linksPending } = useDocumentLinksQuery(
    node.id,
    node.id > 0,
  );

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
            <InspectorNeighborGroup
              label="Previous"
              arrow="previous"
              items={links.previous}
              onSelect={onSelectNeighbor}
            />
            <InspectorNeighborGroup
              label="Next"
              arrow="next"
              items={links.next}
              onSelect={onSelectNeighbor}
            />
            <InspectorNeighborGroup
              label="Parent"
              items={links.parents}
              onSelect={onSelectNeighbor}
            />
            <InspectorNeighborGroup
              label="Sub-documents"
              items={links.subDocuments}
              onSelect={onSelectNeighbor}
            />
            <InspectorNeighborGroup
              label="Related & references"
              items={links.outgoing}
              onSelect={onSelectNeighbor}
            />
            <InspectorNeighborGroup
              label="Backlinks"
              items={links.backlinks}
              onSelect={onSelectNeighbor}
            />

            {Object.values(links).every((group) => group.length === 0) && (
              <p className="text-xs text-muted-foreground">
                No document links yet. Connect it to a chain, sub-document, or
                related doc below.
              </p>
            )}
          </div>
        ) : null}
      </div>

      <InspectorActions
        projectId={projectId}
        documentId={node.id}
        onCreated={onCreated}
        onOpenEditor={onOpenEditor}
      />
    </aside>
  );
});
