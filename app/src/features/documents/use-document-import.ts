import {
  useRef,
  useState,
  type ChangeEvent,
  type DragEvent,
  type RefObject,
} from "react";
import type { Value } from "platejs";
import { toast } from "sonner";
import { MAX_DOCUMENT_IMPORT_BYTES } from "@/features/documents/document-types";
import { useDocumentMutations } from "@/features/documents/queries/useDocumentMutations";
import { deserializeMarkdownToPlate } from "@/features/editor/markdown-utils";

const MARKDOWN_EXT_RE = /\.(md|markdown)$/i;
const PDF_EXT_RE = /\.pdf$/i;

// Above this size the client skips its rich Plate conversion: the JSON body
// would roughly double the upload and could hit the multipart limit, and the
// server derives a body from the markdown itself.
const MAX_CLIENT_CONVERTED_MARKDOWN_BYTES = 8 * 1024 * 1024;

const importRejection = (file: File): string | null => {
  if (!MARKDOWN_EXT_RE.test(file.name) && !PDF_EXT_RE.test(file.name)) {
    return `Unsupported file "${file.name}". Only .md, .markdown, and .pdf files can be imported.`;
  }
  if (file.size === 0) return `File "${file.name}" is empty.`;
  if (file.size > MAX_DOCUMENT_IMPORT_BYTES) {
    return `File "${file.name}" exceeds the 24 MiB limit.`;
  }
  return null;
};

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
    if (files.length === 0 || importing) return;

    const validFiles = files.filter((file) => {
      const rejection = importRejection(file);
      if (rejection) toast.error(rejection);
      return rejection === null;
    });
    if (validFiles.length === 0) return;

    setImporting(true);
    const loadingToast = toast.loading(
      validFiles.length === 1
        ? `Importing "${validFiles[0].name}"...`
        : `Importing ${validFiles.length} documents...`,
    );

    let importedCount = 0;
    let lastImportedId: number | null = null;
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
          const created = await importFile.mutateAsync({ file, body });
          importedCount += 1;
          lastImportedId = created.id;
        } catch {
          // importFile.onError already surfaces the error toast.
        }
      }
    } finally {
      toast.dismiss(loadingToast);
      setImporting(false);
    }

    if (importedCount > 0) {
      toast(
        importedCount === 1
          ? "Imported 1 document"
          : `Imported ${importedCount} documents`,
      );
      if (importedCount === 1 && lastImportedId !== null) {
        onImportedOne(lastImportedId);
      }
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
