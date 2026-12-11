import { useRef } from "react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@/components/ui/dialog";
import type { DocumentSummary } from "@/features/documents/document-types";
import {
  TaskDocumentViewerBody,
  type TaskDocumentViewerHandle,
} from "@/features/documents/task-document-viewer-body";

/**
 * Centered modal popup rendered as a sibling of TaskEditorDrawer when opening
 * a linked document from a non-full-screen task drawer.
 *
 * Pressing Escape or clicking the backdrop closes ONLY this dialog and flushes
 * pending document edits cleanly without dismissing the underlying Vaul drawer.
 */
export function TaskDocumentModal({
  projectId,
  documentId,
  headingSlug,
  scrollNonce,
  linkedDocuments,
  open,
  onOpenChange,
  onSelectDocument,
  onInsertLink,
}: {
  projectId: number;
  documentId: number | null;
  headingSlug: string | null;
  scrollNonce: number;
  linkedDocuments: DocumentSummary[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSelectDocument: (documentId: number) => void;
  onInsertLink?: (url: string, label: string) => void;
}) {
  const viewerRef = useRef<TaskDocumentViewerHandle>(null);

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) {
      void viewerRef.current?.flushPendingSaves().finally(() => {
        onOpenChange(false);
      });
      return;
    }
    onOpenChange(nextOpen);
  };

  return (
    <Dialog open={open && documentId !== null} onOpenChange={handleOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="z-[60] flex h-[85dvh] w-[calc(100%-2rem)] max-w-4xl sm:max-w-4xl flex-col gap-0 overflow-hidden p-0 pointer-events-auto"
        onEscapeKeyDown={(e) => {
          // Ensure Escape closes only this modal and doesn't propagate to Vaul Drawer.
          e.stopPropagation();
        }}
        onPointerDownOutside={(e) => {
          e.stopPropagation();
        }}
      >
        <DialogTitle className="sr-only">Linked Document</DialogTitle>
        <DialogDescription className="sr-only">
          View and edit linked document
        </DialogDescription>

        {documentId !== null && (
          <TaskDocumentViewerBody
            ref={viewerRef}
            projectId={projectId}
            documentId={documentId}
            headingSlug={headingSlug}
            scrollNonce={scrollNonce}
            linkedDocuments={linkedDocuments}
            onSelectDocument={onSelectDocument}
            onInsertLink={onInsertLink}
            onClose={() => handleOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}
