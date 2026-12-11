import { createContext, useContext } from "react";

export type DocumentLinkContextValue = {
  /** Opens a linked document (and optionally scrolls to a heading slug) in the host viewer. */
  openDocumentLink?: (documentId: number, headingSlug: string | null) => void;
  /** Document ID currently being rendered in a document editor/viewer (enables heading slugs & copy-link actions). */
  activeDocumentId?: number;
  /** Document title for building human-readable section link labels. */
  activeDocumentTitle?: string;
  /** Inserts a section link directly into the currently open task description. */
  onInsertSectionLink?: (
    documentId: number,
    docTitle: string,
    headingText: string,
    headingSlug: string,
  ) => void;
};

export const DocumentLinkContext = createContext<DocumentLinkContextValue>({});

export const useDocumentLinkContext = () => useContext(DocumentLinkContext);
