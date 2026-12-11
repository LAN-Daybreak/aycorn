import { useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { FileIcon, FileTextIcon, PlusIcon, XIcon } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useDocumentLinkContext } from "@/features/documents/document-link-context";
import { DocumentTagBadge } from "@/features/documents/document-tag-badge";
import type { DocumentSummary } from "@/features/documents/document-types";
import { useTaskDocumentMutations } from "@/features/documents/queries/useTaskDocumentMutations";
import { SelectProjectDocumentPopover } from "@/features/documents/select-project-document-popover";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

/** Dedicated "Documents" section inside the Task Links drawer. */
export function TaskLinkedDocumentsSection({
  projectId,
  taskId,
  documents,
  allLinkedDocumentIds,
  onAfterOpenDocument,
}: {
  projectId: number;
  taskId: number;
  documents: DocumentSummary[];
  allLinkedDocumentIds: number[];
  onAfterOpenDocument?: () => void;
}) {
  const [pickerOpen, setPickerOpen] = useState(false);
  const navigate = useNavigate();
  const { openDocumentLink } = useDocumentLinkContext();
  const { linkDocument, unlinkDocument } = useTaskDocumentMutations(projectId);

  const excludeIds = useMemo(
    () => new Set(allLinkedDocumentIds),
    [allLinkedDocumentIds],
  );

  const handleOpenDocument = (doc: DocumentSummary) => {
    if (openDocumentLink) {
      openDocumentLink(doc.id, null);
      onAfterOpenDocument?.();
      return;
    }
    void navigate({
      to: "/document/$documentId",
      params: { documentId: String(doc.id) },
    });
  };

  return (
    <div className="flex flex-col">
      <div className="flex items-center justify-between gap-2 py-2">
        <span className="flex items-center gap-2 min-w-0">
          <Badge variant="outline" className={stageBadgeClass("blue")}>
            <FileTextIcon className="size-3" />
            Documents
          </Badge>
          <span className="text-sm text-muted-foreground">
            {documents.length}
          </span>
        </span>
        <SelectProjectDocumentPopover
          projectId={projectId}
          taskId={taskId}
          open={pickerOpen}
          onOpenChange={setPickerOpen}
          excludeDocumentIds={excludeIds}
          onSelectDocument={(doc) =>
            linkDocument.mutate({ taskId, documentId: doc.id })
          }
          trigger={
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="text-muted-foreground hover:cursor-pointer"
              onClick={() => setPickerOpen(true)}
            >
              <PlusIcon />
              Add
            </Button>
          }
        />
      </div>

      <div className="rounded-lg border border-border overflow-hidden">
        {documents.map((doc) => (
          <div
            key={doc.id}
            className="group flex items-center gap-2 px-3 py-2.5 border-b border-border last:border-b-0 hover:bg-accent"
          >
            <button
              type="button"
              onClick={() => handleOpenDocument(doc)}
              className="flex min-w-0 flex-1 items-center gap-2.5 text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring rounded-sm"
            >
              {doc.kind === "pdf" ? (
                <FileIcon className="size-4 shrink-0 text-muted-foreground" />
              ) : (
                <FileTextIcon className="size-4 shrink-0 text-foreground" />
              )}
              <span className="flex flex-col min-w-0 flex-1 gap-1">
                <span className="flex items-center gap-1.5 min-w-0">
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <span className="truncate text-sm font-medium text-foreground">
                        {doc.title || "Untitled Document"}
                      </span>
                    </TooltipTrigger>
                    {doc.title && <TooltipContent>{doc.title}</TooltipContent>}
                  </Tooltip>
                  <Badge
                    variant="outline"
                    className="shrink-0 px-1 py-0 text-[10px] uppercase text-muted-foreground"
                  >
                    {doc.kind === "pdf" ? "PDF" : "MD"}
                  </Badge>
                  {doc.isOutdated && (
                    <Badge
                      variant="secondary"
                      className={cn(
                        "shrink-0 text-[10px]",
                        stageBadgeClass("amber"),
                      )}
                    >
                      Outdated
                    </Badge>
                  )}
                </span>
                {doc.tags.length > 0 && (
                  <span className="flex flex-wrap items-center gap-1">
                    {doc.tags.map((tag) => (
                      <DocumentTagBadge key={tag.id} tag={tag} />
                    ))}
                  </span>
                )}
              </span>
            </button>

            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={`Unlink ${doc.title || "Untitled Document"}`}
              className="shrink-0 size-6 text-muted-foreground hover:text-foreground hover:cursor-pointer"
              disabled={unlinkDocument.isPending}
              onClick={() =>
                unlinkDocument.mutate({ taskId, documentId: doc.id })
              }
            >
              <XIcon className="size-3.5" />
            </Button>
          </div>
        ))}
      </div>
    </div>
  );
}
