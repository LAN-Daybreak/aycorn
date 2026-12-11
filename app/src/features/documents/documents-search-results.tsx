import { Fragment } from "react";
import { useNavigate } from "@tanstack/react-router";
import {
  FileIcon,
  FileTextIcon,
  HashIcon,
  NetworkIcon,
} from "lucide-react";
import { TruncatedText } from "@/components/truncated-text";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { Skeleton } from "@/components/ui/skeleton";
import { DocumentTagBadge } from "@/features/documents/document-tag-badge";
import type {
  DocumentGraphNeighborRef,
  DocumentLinkType,
  DocumentSearchResult,
} from "@/features/documents/document-types";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

const renderHighlightedSnippet = (snippet: string) => {
  if (!snippet) return null;
  const parts = snippet.split(/(<<.*?>>)/g);
  return parts.map((part, idx) => {
    if (part.startsWith("<<") && part.endsWith(">>") && part.length > 4) {
      return (
        <mark
          key={idx}
          className="rounded-xs bg-highlight/60 px-0.5 text-foreground"
        >
          {part.slice(2, -2)}
        </mark>
      );
    }
    return <Fragment key={idx}>{part}</Fragment>;
  });
};

const neighborRelationTag = (
  linkType: DocumentLinkType,
  direction: "outgoing" | "incoming",
): string => {
  switch (linkType) {
    case "sequence":
      return direction === "outgoing" ? "next" : "prev";
    case "parent_child":
      return direction === "outgoing" ? "sub-doc" : "parent";
    case "references":
      return direction === "outgoing" ? "ref" : "backlink";
    case "relates_to":
      return "related";
  }
};

const dedupeNeighbors = (
  neighbors: DocumentGraphNeighborRef[],
): DocumentGraphNeighborRef[] => {
  const seen = new Set<number>();
  const out: DocumentGraphNeighborRef[] = [];
  for (const n of neighbors) {
    if (seen.has(n.documentId)) continue;
    seen.add(n.documentId);
    out.push(n);
    if (out.length >= 6) break;
  }
  return out;
};

export function DocumentsSearchResults({
  query,
  results,
  isPending,
  isError,
  onRetry,
  onResetFilters,
  onOpenDocument,
}: {
  query: string;
  results: DocumentSearchResult[];
  isPending: boolean;
  isError: boolean;
  onRetry: () => void;
  onResetFilters: () => void;
  onOpenDocument: (docId: number) => void;
}) {
  const navigate = useNavigate();

  if (isPending) {
    return (
      <div className="flex flex-col gap-2 py-2">
        <Skeleton className="h-20 w-full rounded-md" />
        <Skeleton className="h-20 w-full rounded-md" />
        <Skeleton className="h-20 w-full rounded-md" />
      </div>
    );
  }

  if (isError) {
    return (
      <Empty>
        <EmptyDescription>Failed to search documents.</EmptyDescription>
        <Button variant="outline" size="sm" onClick={onRetry}>
          Retry
        </Button>
      </Empty>
    );
  }

  if (results.length === 0) {
    return (
      <Empty>
        <FileTextIcon className="size-8 text-muted-foreground/60" />
        <EmptyDescription>
          No documents matched &ldquo;{query}&rdquo;.
        </EmptyDescription>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onResetFilters}
        >
          Reset filters
        </Button>
      </Empty>
    );
  }

  return (
    <div className="space-y-2">
      <p className="text-xs text-muted-foreground">
        {results.length} ranked result{results.length === 1 ? "" : "s"} for
        &ldquo;{query}&rdquo;
      </p>

      <div className="divide-y rounded-md border bg-card">
        {results.map((result) => {
          const doc = result.document;
          const related = dedupeNeighbors(result.relatedDocuments ?? []);
          return (
            <div key={doc.id} className="space-y-2 p-3">
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => onOpenDocument(doc.id)}
                  className="inline-flex min-w-0 items-center gap-2 text-left text-sm font-semibold text-foreground hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-xs"
                >
                  {doc.kind === "pdf" ? (
                    <FileIcon className="size-4 shrink-0 text-muted-foreground" />
                  ) : (
                    <FileTextIcon className="size-4 shrink-0 text-primary" />
                  )}
                  <TruncatedText
                    text={doc.title}
                    fallback="Untitled Document"
                    className="max-w-md"
                  />
                </button>

                {doc.isOutdated && (
                  <Badge
                    variant="secondary"
                    className={cn("text-[10px]", stageBadgeClass("amber"))}
                  >
                    Outdated
                  </Badge>
                )}

                {doc.tags.map((tag) => (
                  <DocumentTagBadge key={tag.id} tag={tag} />
                ))}
              </div>

              {result.snippet && (
                <p className="text-xs leading-relaxed text-muted-foreground">
                  {renderHighlightedSnippet(result.snippet)}
                </p>
              )}

              {result.matchedHeadings.length > 0 && (
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="text-[11px] font-medium text-muted-foreground">
                    Sections:
                  </span>
                  {result.matchedHeadings.map((heading) => (
                    <button
                      key={heading.slug}
                      type="button"
                      onClick={() =>
                        void navigate({
                          to: "/document/$documentId",
                          params: { documentId: String(doc.id) },
                          hash: heading.slug,
                        })
                      }
                      className="inline-flex items-center gap-0.5 rounded-md border bg-background px-1.5 py-0.5 text-[11px] text-foreground transition-colors hover:border-primary hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <HashIcon className="size-3 shrink-0 text-muted-foreground" />
                      <TruncatedText
                        text={heading.text}
                        className="max-w-48"
                      />
                    </button>
                  ))}
                </div>
              )}

              {related.length > 0 && (
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="inline-flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                    <NetworkIcon className="size-3" />
                    Connected in graph:
                  </span>
                  {related.map((rel) => (
                    <button
                      key={`${rel.documentId}-${rel.linkType}-${rel.direction}`}
                      type="button"
                      onClick={() => onOpenDocument(rel.documentId)}
                      className="inline-flex items-center gap-1 rounded-md border bg-muted/40 px-1.5 py-0.5 text-[11px] text-foreground transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <span className="text-[10px] text-muted-foreground">
                        {neighborRelationTag(rel.linkType, rel.direction)}:
                      </span>
                      <TruncatedText
                        text={rel.title}
                        fallback="Untitled Document"
                        className="max-w-40"
                      />
                    </button>
                  ))}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}
