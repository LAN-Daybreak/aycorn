import { useRef } from "react";
import type { DocumentSummary } from "@/features/documents/document-types";
import {
  TaskDocumentViewerBody,
  type TaskDocumentViewerHandle,
} from "@/features/documents/task-document-viewer-body";

/** Right-side split pane shown beside a full-screen TaskPage. */
export function TaskDocumentSplitPane({
  projectId,
  documentId,
  headingSlug,
  scrollNonce,
  linkedDocuments,
  onSelectDocument,
  onInsertLink,
  onClose,
}: {
  projectId: number;
  documentId: number;
  headingSlug: string | null;
  scrollNonce: number;
  linkedDocuments: DocumentSummary[];
  onSelectDocument: (documentId: number) => void;
  onInsertLink?: (url: string, label: string) => void;
  onClose: () => void;
}) {
  const viewerRef = useRef<TaskDocumentViewerHandle>(null);

  return (
    <aside
      aria-label="Linked document viewer"
      className="flex h-[calc(100dvh-var(--header-height)-2rem)] min-h-[28rem] flex-col overflow-hidden rounded-lg border border-border bg-background lg:sticky lg:top-4"
    >
      <TaskDocumentViewerBody
        ref={viewerRef}
        projectId={projectId}
        documentId={documentId}
        headingSlug={headingSlug}
        scrollNonce={scrollNonce}
        linkedDocuments={linkedDocuments}
        onSelectDocument={onSelectDocument}
        onInsertLink={onInsertLink}
        onClose={onClose}
      />
    </aside>
  );
}
