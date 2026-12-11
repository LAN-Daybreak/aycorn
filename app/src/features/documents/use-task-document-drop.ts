import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type DragEvent,
  type RefObject,
} from "react";
import { toast } from "sonner";
import { importDocumentFiles } from "@/features/documents/document-import";
import { useTaskDocumentMutations } from "@/features/documents/queries/useTaskDocumentMutations";

// Image-only drags belong to the editor's image upload; anything else may be
// a document (the import pipeline rejects what it can't use, with a toast).
const isPotentiallyDocumentDrag = (e: DragEvent<HTMLElement>): boolean => {
  const dt = e.dataTransfer;
  if (!dt || !dt.types.includes("Files")) return false;
  if (dt.items && dt.items.length > 0) {
    return Array.from(dt.items).some(
      (item) => item.kind === "file" && !item.type.startsWith("image/"),
    );
  }
  return true;
};

/**
 * Drops .md/.markdown/.pdf files onto a task container (or its RichEditor,
 * via `attachDocumentFiles`), importing and linking each one to the task.
 */
export function useTaskDocumentDrop({
  taskId,
  projectId,
  containerRef,
}: {
  taskId: number;
  projectId: number;
  containerRef: RefObject<HTMLElement | null>;
}) {
  const { importForTask } = useTaskDocumentMutations(projectId);
  const [isDragOver, setIsDragOver] = useState(false);
  const importingRef = useRef(false);
  const dragDepthRef = useRef(0);

  const clearDragState = useCallback(() => {
    dragDepthRef.current = 0;
    setIsDragOver(false);
  }, []);

  // Nested editors stop propagation of drops they handle, and no dragleave
  // follows a drop, so clear the overlay from the window's capture phase,
  // which runs before any element sees the event.
  useEffect(() => {
    if (!isDragOver) return;
    window.addEventListener("drop", clearDragState, true);
    window.addEventListener("dragend", clearDragState, true);
    return () => {
      window.removeEventListener("drop", clearDragState, true);
      window.removeEventListener("dragend", clearDragState, true);
    };
  }, [clearDragState, isDragOver]);

  const attachDocumentFiles = useCallback(
    async (files: File[]) => {
      clearDragState();
      if (files.length === 0) return;
      if (taskId <= 0) {
        toast.error("Task is still being created — please try again in a moment.");
        return;
      }
      if (importingRef.current) {
        toast.info("Still attaching documents — drop again once it finishes.");
        return;
      }

      importingRef.current = true;
      try {
        const attached = await importDocumentFiles(files, (file, body) =>
          importForTask.mutateAsync({ taskId, file, body }),
        );
        if (attached.length === 1) {
          toast(`Attached "${attached[0].title}" to task — also visible in Documents`);
        } else if (attached.length > 1) {
          toast(
            `Attached ${attached.length} documents to task — also visible in Documents`,
          );
        }
      } finally {
        importingRef.current = false;
      }
    },
    [clearDragState, importForTask, taskId],
  );

  const isOwnDrag = (e: DragEvent<HTMLElement>) =>
    taskId > 0 &&
    isPotentiallyDocumentDrag(e) &&
    e.target instanceof Node &&
    !!containerRef.current?.contains(e.target);

  const dropZoneProps = {
    onDragEnter: (e: DragEvent<HTMLElement>) => {
      if (!isOwnDrag(e)) return;
      e.preventDefault();
      dragDepthRef.current += 1;
      setIsDragOver(true);
    },
    onDragOver: (e: DragEvent<HTMLElement>) => {
      if (!isOwnDrag(e)) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "copy";
    },
    onDragLeave: (e: DragEvent<HTMLElement>) => {
      if (!isOwnDrag(e)) return;
      e.preventDefault();
      dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);
      if (dragDepthRef.current === 0) setIsDragOver(false);
    },
    onDrop: (e: DragEvent<HTMLElement>) => {
      if (!isOwnDrag(e)) return;
      e.preventDefault();
      void attachDocumentFiles(Array.from(e.dataTransfer.files));
    },
  };

  return { isDragOver, dropZoneProps, attachDocumentFiles, clearDragState };
}
