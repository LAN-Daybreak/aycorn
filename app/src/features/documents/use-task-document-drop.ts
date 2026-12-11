import { useCallback, useRef, useState, type DragEvent, type RefObject } from "react";
import type { Value } from "platejs";
import { toast } from "sonner";
import { MAX_DOCUMENT_IMPORT_BYTES } from "@/features/documents/document-types";
import { useTaskDocumentMutations } from "@/features/documents/queries/useTaskDocumentMutations";
import { deserializeMarkdownToPlate } from "@/features/editor/markdown-utils";

const MARKDOWN_EXT_RE = /\.(md|markdown)$/i;
const PDF_EXT_RE = /\.pdf$/i;
const MAX_CLIENT_CONVERTED_MARKDOWN_BYTES = 8 * 1024 * 1024;

const isTaskDropDocumentFile = (file: File, allowPdf: boolean): boolean =>
  MARKDOWN_EXT_RE.test(file.name) || (allowPdf && PDF_EXT_RE.test(file.name));

const rejectionReason = (file: File, allowPdf: boolean): string | null => {
  if (!isTaskDropDocumentFile(file, allowPdf)) {
    return allowPdf
      ? `Unsupported file "${file.name}". Allowed types are .md, .markdown, and .pdf.`
      : `Unsupported file "${file.name}". Drop .md or .markdown files to attach as documents.`;
  }
  if (file.size === 0) return `File "${file.name}" is empty.`;
  if (file.size > MAX_DOCUMENT_IMPORT_BYTES) {
    return `File "${file.name}" exceeds the 24 MiB limit.`;
  }
  return null;
};

const isPotentiallyDocumentDrag = (e: DragEvent<HTMLElement>): boolean => {
  const dt = e.dataTransfer;
  if (!dt || !dt.types.includes("Files")) return false;
  if (dt.items && dt.items.length > 0) {
    let hasNonImageFile = false;
    for (const item of Array.from(dt.items)) {
      if (item.kind !== "file") continue;
      if (!item.type.startsWith("image/")) {
        hasNonImageFile = true;
      }
    }
    return hasNonImageFile;
  }
  return true;
};

/**
 * Handles dragging .md/.markdown (and optionally .pdf) files onto a task
 * container or its RichEditor, importing and linking them atomically.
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
  const [importing, setImporting] = useState(false);
  const [isDragOver, setIsDragOver] = useState(false);
  const dragDepthRef = useRef(0);

  const clearDragState = useCallback(() => {
    dragDepthRef.current = 0;
    setIsDragOver(false);
  }, []);

  const importDocumentFiles = useCallback(
    async (files: File[], { allowPdf = true }: { allowPdf?: boolean } = {}) => {
      clearDragState();
      if (files.length === 0 || importing) return;
      if (taskId <= 0) {
        toast.error("Task is still being created — please try again in a moment.");
        return;
      }

      const validFiles = files.filter((file) => {
        const reason = rejectionReason(file, allowPdf);
        if (reason) toast.error(reason);
        return reason === null;
      });
      if (validFiles.length === 0) return;

      setImporting(true);
      const loadingToast = toast.loading(
        validFiles.length === 1
          ? `Attaching "${validFiles[0].name}"...`
          : `Attaching ${validFiles.length} documents...`,
      );

      let importedCount = 0;
      let lastTitle = "";
      try {
        for (const file of validFiles) {
          try {
            let body: Value | undefined;
            if (
              MARKDOWN_EXT_RE.test(file.name) &&
              file.size <= MAX_CLIENT_CONVERTED_MARKDOWN_BYTES
            ) {
              body = deserializeMarkdownToPlate(await file.text());
            }
            const created = await importForTask.mutateAsync({
              taskId,
              file,
              body,
            });
            importedCount += 1;
            lastTitle = created.title;
          } catch {
            // Mutation onError already surfaces the error toast.
          }
        }
      } finally {
        toast.dismiss(loadingToast);
        setImporting(false);
      }

      if (importedCount === 1) {
        toast(`Attached "${lastTitle}" to task — also visible in Documents`);
      } else if (importedCount > 1) {
        toast(
          `Attached ${importedCount} documents to task — also visible in Documents`,
        );
      }
    },
    [clearDragState, importForTask, importing, taskId],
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
      const files = Array.from(e.dataTransfer.files);
      void importDocumentFiles(files, { allowPdf: true });
    },
  };

  return {
    importing,
    isDragOver,
    dropZoneProps,
    importDocumentFiles,
    clearDragState,
  };
}
