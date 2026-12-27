import { useMemo, type RefObject } from "react";
import { useNavigate } from "@tanstack/react-router";
import type { DocumentDetail } from "@/features/documents/document-types";
import { scrollToDocumentHeading } from "@/features/editor/document-headings";
import type { DocumentLinkContextValue } from "@/features/editor/document-link-context";
import { useStableCallback } from "@/hooks/useStableCallback";

/**
 * `DocumentLinkContext` value for a document's own editor (full-screen page or
 * documents drawer). Section links into this document scroll in place; links
 * to another document flush pending edits, then open it full screen at that
 * section.
 */
export function useOwnDocumentLinkContext({
  doc,
  scrollContainerRef,
  flushPendingSaves,
}: {
  doc: DocumentDetail | undefined;
  /** Scrollable ancestor of the editor; the whole page when omitted. */
  scrollContainerRef?: RefObject<HTMLElement | null>;
  flushPendingSaves: () => Promise<boolean>;
}): DocumentLinkContextValue {
  const navigate = useNavigate();

  // Headings and links read this context: keep its identity stable.
  const openDocumentLink = useStableCallback(
    async (targetId: number, slug: string | null) => {
      if (targetId === doc?.id) {
        if (slug) {
          scrollToDocumentHeading(
            scrollContainerRef?.current ?? document,
            slug,
          );
        }
        return;
      }
      if (!(await flushPendingSaves())) return;
      await navigate({
        to: "/document/$documentId",
        params: { documentId: String(targetId) },
        hash: slug ?? undefined,
      });
    },
  );

  const docId = doc?.id;
  const docTitle = doc?.title;
  return useMemo(
    () => ({
      openDocumentLink: (targetId: number, slug: string | null) =>
        void openDocumentLink(targetId, slug),
      activeDocumentId: docId,
      activeDocumentTitle: docTitle,
    }),
    [docId, docTitle, openDocumentLink],
  );
}
