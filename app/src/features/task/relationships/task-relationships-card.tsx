import { useContext, useEffect, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import {
  AlertTriangleIcon,
  FileIcon,
  FileTextIcon,
  LinkIcon,
} from "lucide-react";
import { toast } from "sonner";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Drawer, DrawerTrigger } from "@/components/ui/drawer";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { TaskContext } from "@/contexts/task-context";
import { useDocumentLinkContext } from "@/features/editor/document-link-context";
import type { DocumentSummary } from "@/features/documents/document-types";
import { useTaskDocumentsQuery } from "@/features/documents/queries/useDocumentsQuery";
import {
  DynamicIcon,
  type IconName,
} from "@/features/icon-picker/dynamic-icon";
import {
  stageBadgeClass,
  stageStrokeClass,
} from "@/features/stage/stage-palette";
import { useTaskRelationshipsQuery } from "@/features/task/relationships/queries/useTaskRelationships";
import {
  groupRelationshipsByType,
  toRelationshipSections,
  type RelationshipSection,
} from "@/features/task/relationships/relationships-grouping";
import { TaskRelationshipsDrawer } from "@/features/task/relationships/task-relationships-drawer";
import { useIsMobile } from "@/hooks/useMobile";
import { cn } from "@/lib/utils";

const sectionLabel = (section: RelationshipSection) => {
  const total = section.relationships.length;

  return (
    <>
      <span className="font-light">{section.label}</span> {total}
    </>
  );
};

export function TaskRelationshipsCard() {
  const isMobile = useIsMobile();
  const navigate = useNavigate();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const { state: task } = useContext(TaskContext);
  const { openDocumentLink } = useDocumentLinkContext();
  const { data, isError } = useTaskRelationshipsQuery(task.ID);
  const { data: linkedDocs = [], isError: docsError } = useTaskDocumentsQuery(
    task.ID,
  );

  useEffect(() => {
    if (isError) toast.error("Failed to load linked tasks");
  }, [isError]);

  useEffect(() => {
    if (docsError) toast.error("Failed to load linked documents");
  }, [docsError]);

  const relationships = data ?? [];
  const sections = toRelationshipSections(
    groupRelationshipsByType(relationships),
  );
  const hasOutdatedDoc = linkedDocs.some((d) => d.isOutdated);
  const total = relationships.length + linkedDocs.length;

  const handleOpenDocument = (doc: DocumentSummary) => {
    if (openDocumentLink) {
      openDocumentLink(doc.id, null);
      return;
    }
    void navigate({
      to: "/document/$documentId",
      params: { documentId: String(doc.id) },
    });
  };

  return (
    <div className="flex flex-col gap-2">
      <Drawer
        open={drawerOpen}
        onOpenChange={setDrawerOpen}
        direction={isMobile ? "bottom" : "right"}
        handleOnly={!isMobile}
      >
        <div className="relative flex justify-between items-start gap-3">
          <span className="text-sm font-medium flex items-center gap-2 text-muted-foreground min-w-1/5 sm:min-w-1/7 min-h-9 align-middle">
            Links
          </span>

          <DrawerTrigger asChild>
            <Button
              type="button"
              variant="outline"
              className={cn(
                "flex gap-2 px-3 w-full h-fit min-h-9 justify-start items-start flex-1 min-w-0",
              )}
            >
              <LinkIcon className="stroke-muted-foreground size-3.5 shrink mt-1" />
              {total === 0 ? (
                <span className="text-muted-foreground text-sm">
                  Manage links
                </span>
              ) : (
                <span className="flex shrink gap-1 sm:gap-2 min-w-0 flex-wrap">
                  {linkedDocs.length > 0 && (
                    <Badge className={stageBadgeClass("blue")}>
                      <FileTextIcon className="size-3" />
                      <span className="font-light">Documents</span>{" "}
                      {linkedDocs.length}
                      {hasOutdatedDoc && (
                        <AlertTriangleIcon
                          aria-label="Includes outdated document"
                          className={cn("ml-0.5 size-3", stageStrokeClass("amber"))}
                        />
                      )}
                    </Badge>
                  )}
                  {sections.map((section) => (
                    <Badge
                      key={section.key}
                      className={stageBadgeClass(section.type.Color)}
                    >
                      <DynamicIcon
                        name={section.type.Icon as IconName}
                        className={stageStrokeClass(section.type.Color)}
                        fallback={() => <LinkIcon />}
                      />
                      {sectionLabel(section)}
                    </Badge>
                  ))}
                </span>
              )}
            </Button>
          </DrawerTrigger>
        </div>
        <TaskRelationshipsDrawer onCloseDrawer={() => setDrawerOpen(false)} />
      </Drawer>

      {linkedDocs.length > 0 && (
        <div className="flex items-start gap-3">
          <span className="min-w-1/5 sm:min-w-1/7 shrink-0" aria-hidden="true" />
          <div className="flex flex-1 min-w-0 flex-wrap items-center gap-1.5">
            {linkedDocs.map((doc) => (
              <Tooltip key={doc.id}>
                <TooltipTrigger asChild>
                  <button
                    type="button"
                    onClick={() => handleOpenDocument(doc)}
                    className={cn(
                      "inline-flex max-w-56 items-center gap-1.5 rounded-md border bg-secondary/40 px-2 py-1 text-xs font-medium text-foreground transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                      doc.isOutdated && "opacity-80",
                    )}
                  >
                    {doc.kind === "pdf" ? (
                      <FileIcon className="size-3.5 shrink-0 text-muted-foreground" />
                    ) : (
                      <FileTextIcon className="size-3.5 shrink-0 text-primary" />
                    )}
                    <span className="truncate">
                      {doc.title || "Untitled Document"}
                    </span>
                    {doc.isOutdated && (
                      <span
                        className={cn(
                          "shrink-0 rounded px-1 py-0 text-[10px]",
                          stageBadgeClass("amber"),
                        )}
                      >
                        Outdated
                      </span>
                    )}
                  </button>
                </TooltipTrigger>
                <TooltipContent>
                  {doc.title || "Untitled Document"}
                  {doc.isOutdated ? " (Outdated)" : ""} — click to open
                </TooltipContent>
              </Tooltip>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
