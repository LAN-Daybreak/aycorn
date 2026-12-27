import type { Ref } from "react";
import type { DocumentSummary } from "@/features/documents/document-types";
import { TaskDocumentViewerBody, type TaskDocumentViewerHandle } from "@/features/documents/task-document-viewer-body";

/** Right-side split pane shown beside a full-screen TaskPage. */
export function TaskDocumentSplitPane({
  ref,
  viewerRef,
  projectId,
  documentId,
  headingSlug,
  scrollNonce,
  linkedDocuments,
  onOpenDocument,
  onInsertLink,
  onDropDocumentFiles,
  onClose,
}: {
  ref?: Ref<HTMLElement>;
  viewerRef: Ref<TaskDocumentViewerHandle>;
  projectId: number;
  documentId: number;
  headingSlug: string | null;
  scrollNonce: number;
  linkedDocuments: DocumentSummary[];
  onOpenDocument: (documentId: number, headingSlug: string | null) => void;
  onInsertLink?: (url: string, label: string) => boolean;
  onDropDocumentFiles?: (files: File[]) => void;
  onClose: () => void;
}) {
  return (
    <aside
      ref={ref}
      aria-label="Linked document viewer"
      className="flex h-[calc(100dvh-var(--header-height)-2rem)] min-h-[28rem] scroll-mt-4 flex-col overflow-hidden rounded-lg border border-border bg-background lg:sticky lg:top-4"
    >
      {/* Keyed so a switch from anywhere (chips, task links) unmounts the
          outgoing editor, which flushes its pending edits. */}
      <TaskDocumentViewerBody
        key={documentId}
        ref={viewerRef}
        projectId={projectId}
        documentId={documentId}
        headingSlug={headingSlug}
        scrollNonce={scrollNonce}
        linkedDocuments={linkedDocuments}
        onOpenDocument={onOpenDocument}
        onInsertLink={onInsertLink}
        onDropDocumentFiles={onDropDocumentFiles}
        onClose={onClose}
      />
    </aside>
  );
}
