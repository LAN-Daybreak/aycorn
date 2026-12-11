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
 * Centered modal rendered as a sibling of TaskEditorDrawer when opening a
 * linked document from the task drawer. It stays at the shared `z-50` layer:
 * mounting after the drawer already stacks it on top, and its own popovers,
 * menus, tooltips and editor toolbars (also `z-50`, mounted later) stay above it.
 *
 * Escape or a backdrop click closes only this dialog, after flushing pending
 * document edits; focus then returns to whatever opened it.
 */
export function TaskDocumentModal({
  projectId,
  documentId,
  headingSlug,
  scrollNonce,
  linkedDocuments,
  open,
  onOpenChange,
  onOpenDocument,
  onInsertLink,
  onDropDocumentFiles,
  onRestoreFocus,
}: {
  projectId: number;
  documentId: number | null;
  headingSlug: string | null;
  scrollNonce: number;
  linkedDocuments: DocumentSummary[];
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onOpenDocument: (documentId: number, headingSlug: string | null) => void;
  onInsertLink?: (url: string, label: string) => boolean;
  onDropDocumentFiles?: (files: File[]) => void;
  /** Fallback focus target when the element that opened the modal is gone. */
  onRestoreFocus: () => void;
}) {
  const viewerRef = useRef<TaskDocumentViewerHandle>(null);
  const openerRef = useRef<HTMLElement | null>(null);

  const handleOpenChange = (nextOpen: boolean) => {
    if (nextOpen) {
      onOpenChange(true);
      return;
    }
    const flush = viewerRef.current?.flushPendingSaves() ?? Promise.resolve();
    void flush.finally(() => onOpenChange(false));
  };

  return (
    <Dialog open={open && documentId !== null} onOpenChange={handleOpenChange}>
      <DialogContent
        showCloseButton={false}
        className="flex h-[85dvh] w-[calc(100%-2rem)] max-w-4xl sm:max-w-4xl flex-col gap-0 overflow-hidden p-0 pointer-events-auto"
        onOpenAutoFocus={() => {
          // Runs before Radix moves focus in, so this is still the opener.
          openerRef.current =
            document.activeElement instanceof HTMLElement
              ? document.activeElement
              : null;
        }}
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          const opener = openerRef.current;
          openerRef.current = null;
          if (opener?.isConnected && opener !== document.body) {
            opener.focus();
          } else {
            onRestoreFocus();
          }
        }}
        onEscapeKeyDown={(e) => {
          // Close only this modal; don't let Escape reach the Vaul drawer.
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
            onClose={() => onOpenChange(false)}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}
