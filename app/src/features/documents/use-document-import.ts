import {
  useRef,
  useState,
  type ChangeEvent,
  type DragEvent,
  type RefObject,
} from "react";
import { toast } from "sonner";
import { importDocumentFiles } from "@/features/documents/document-import";
import { useDocumentMutations } from "@/features/documents/queries/useDocumentMutations";

const hasFiles = (e: DragEvent<HTMLElement>) =>
  e.dataTransfer.types.includes("Files");

/**
 * File import for the documents view: the file picker and drag & drop onto
 * `containerRef`. Drops inside portalled children (the editor drawer) bubble
 * through React but are ignored, since they land outside the container's DOM.
 */
export function useDocumentImport({
  projectId,
  containerRef,
  onImportedOne,
}: {
  projectId: number;
  containerRef: RefObject<HTMLElement | null>;
  onImportedOne: (documentId: number) => void;
}) {
  const { importFile } = useDocumentMutations(projectId);
  const [importing, setImporting] = useState(false);
  const [isDragOver, setIsDragOver] = useState(false);
  const dragDepthRef = useRef(0);

  const isOwnFileDrag = (e: DragEvent<HTMLElement>) =>
    hasFiles(e) &&
    e.target instanceof Node &&
    !!containerRef.current?.contains(e.target);

  const importFiles = async (files: File[]) => {
    if (files.length === 0) return;
    if (importing) {
      toast.info("An import is already running — try again once it finishes.");
      return;
    }

    setImporting(true);
    try {
      const imported = await importDocumentFiles(files, (file, body) =>
        importFile.mutateAsync({ file, body }),
      );
      if (imported.length === 0) return;
      toast(
        imported.length === 1
          ? "Imported 1 document"
          : `Imported ${imported.length} documents`,
      );
      if (imported.length === 1) onImportedOne(imported[0].id);
    } finally {
      setImporting(false);
    }
  };

  const handleFileInputChange = (e: ChangeEvent<HTMLInputElement>) => {
    const selected = e.target.files ? Array.from(e.target.files) : [];
    e.target.value = "";
    void importFiles(selected);
  };

  const dropZoneProps = {
    onDragEnter: (e: DragEvent<HTMLElement>) => {
      if (!isOwnFileDrag(e)) return;
      e.preventDefault();
      dragDepthRef.current += 1;
      setIsDragOver(true);
    },
    onDragOver: (e: DragEvent<HTMLElement>) => {
      if (!isOwnFileDrag(e)) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "copy";
    },
    onDragLeave: (e: DragEvent<HTMLElement>) => {
      if (!isOwnFileDrag(e)) return;
      e.preventDefault();
      dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);
      if (dragDepthRef.current === 0) setIsDragOver(false);
    },
    onDrop: (e: DragEvent<HTMLElement>) => {
      if (!isOwnFileDrag(e)) return;
      e.preventDefault();
      dragDepthRef.current = 0;
      setIsDragOver(false);
      void importFiles(Array.from(e.dataTransfer.files));
    },
  };

  return { importing, isDragOver, handleFileInputChange, dropZoneProps };
}
