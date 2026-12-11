import type { Value } from "platejs";

export type DocumentKind = "markdown" | "pdf";

export type DocumentTag = {
  id: number;
  project: number;
  name: string;
  color: string;
};

export type DocumentSummary = {
  id: number;
  project: number;
  title: string;
  kind: DocumentKind;
  fileName: string;
  mime: string;
  fileSize: number;
  isOutdated: boolean;
  tags: DocumentTag[];
  timeCreated: string;
  timeModified: string;
};

export type WireDocument = DocumentSummary & {
  body: string;
  markdown: string;
};

export type DocumentDetail = DocumentSummary & {
  body: Value;
  rawBody: string;
  markdown: string;
};

export type DocumentFilters = {
  search: string;
  tagIds: number[];
  kind: "" | DocumentKind;
  includeOutdated: boolean;
};

export const EMPTY_DOCUMENT_FILTERS: DocumentFilters = {
  search: "",
  tagIds: [],
  kind: "",
  includeOutdated: false,
};

export const ACCEPTED_DOCUMENT_IMPORT_ACCEPT = ".md,.markdown,.pdf";
export const MAX_DOCUMENT_IMPORT_BYTES = 24 * 1024 * 1024; // 24 MiB

export const parseDocumentBody = (raw: string): Value => {
  if (!raw || raw.trim() === "" || raw.trim() === "[]") return [];
  try {
    const parsed: unknown = JSON.parse(raw);
    return Array.isArray(parsed) ? (parsed as Value) : [];
  } catch {
    return [];
  }
};

export const normalizeWireDocument = (wire: WireDocument): DocumentDetail => ({
  id: wire.id,
  project: wire.project,
  title: wire.title,
  kind: wire.kind,
  fileName: wire.fileName,
  mime: wire.mime,
  fileSize: wire.fileSize,
  isOutdated: wire.isOutdated,
  tags: Array.isArray(wire.tags) ? wire.tags : [],
  timeCreated: wire.timeCreated,
  timeModified: wire.timeModified,
  body: parseDocumentBody(wire.body),
  rawBody: wire.body,
  markdown: wire.markdown ?? "",
});

export const formatFileSize = (bytes: number): string => {
  if (bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  let size = bytes;
  let idx = 0;
  while (size >= 1024 && idx < units.length - 1) {
    size /= 1024;
    idx++;
  }
  return idx === 0 ? `${size} B` : `${size.toFixed(size >= 10 ? 0 : 1)} ${units[idx]}`;
};

export const getDocumentDownloadUrl = (documentId: number): string =>
  `/api/document/${documentId}/download`;

export const triggerDocumentDownload = (documentId: number) => {
  const link = document.createElement("a");
  link.href = getDocumentDownloadUrl(documentId);
  link.download = "";
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
};

export const countActiveDocumentFilters = (filters: DocumentFilters): number => {
  let count = 0;
  if (filters.tagIds.length > 0) count += 1;
  if (filters.kind !== "") count += 1;
  if (filters.includeOutdated) count += 1;
  return count;
};
