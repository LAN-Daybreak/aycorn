import type { Value } from "platejs";
import { toast } from "sonner";
import { MAX_DOCUMENT_IMPORT_BYTES } from "@/features/documents/document-types";
import { deserializeMarkdownToPlate } from "@/features/editor/markdown-utils";

const MARKDOWN_EXT_RE = /\.(md|markdown)$/i;
const IMPORTABLE_EXT_RE = /\.(md|markdown|pdf)$/i;

// Above this size the client skips its rich Plate conversion: the JSON body
// would roughly double the upload and could hit the multipart limit, and the
// server derives a body from the markdown itself.
const MAX_CLIENT_CONVERTED_MARKDOWN_BYTES = 8 * 1024 * 1024;

const importRejection = (file: File): string | null => {
  if (!IMPORTABLE_EXT_RE.test(file.name)) {
    return `Unsupported file "${file.name}". Only .md, .markdown, and .pdf files can be imported.`;
  }
  if (file.size === 0) return `File "${file.name}" is empty.`;
  if (file.size > MAX_DOCUMENT_IMPORT_BYTES) {
    return `File "${file.name}" exceeds the 24 MiB limit.`;
  }
  return null;
};

// A failed client conversion falls back to the server-derived body.
const prepareImportBody = async (file: File): Promise<Value | undefined> => {
  if (
    !MARKDOWN_EXT_RE.test(file.name) ||
    file.size > MAX_CLIENT_CONVERTED_MARKDOWN_BYTES
  ) {
    return undefined;
  }
  try {
    return deserializeMarkdownToPlate(await file.text());
  } catch {
    return undefined;
  }
};

/**
 * The one import pipeline for .md/.markdown/.pdf files: validates every file
 * (toasting each rejection), converts markdown to a Plate body client-side,
 * and uploads accepted files one at a time behind a single loading toast.
 * Upload errors are toasted by the owning mutation; resolves with what
 * succeeded so callers only add their own success toast.
 */
export const importDocumentFiles = async <T>(
  files: File[],
  upload: (file: File, body: Value | undefined) => Promise<T>,
): Promise<T[]> => {
  const accepted = files.filter((file) => {
    const rejection = importRejection(file);
    if (rejection) toast.error(rejection);
    return rejection === null;
  });
  if (accepted.length === 0) return [];

  const loadingToast = toast.loading(
    accepted.length === 1
      ? `Importing "${accepted[0].name}"...`
      : `Importing ${accepted.length} documents...`,
  );
  const imported: T[] = [];
  try {
    for (const file of accepted) {
      try {
        imported.push(await upload(file, await prepareImportBody(file)));
      } catch {
        // The upload mutation's onError already surfaces the error toast.
      }
    }
  } finally {
    toast.dismiss(loadingToast);
  }
  return imported;
};
