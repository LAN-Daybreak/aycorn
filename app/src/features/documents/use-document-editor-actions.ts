import { useCallback, useEffect, useRef, useState } from "react";
import type { Value } from "platejs";
import type { PlateEditor } from "platejs/react";
import { toast } from "sonner";
import type { DocumentDetail } from "@/features/documents/document-types";
import { useDocumentAttachmentMutation } from "@/features/documents/queries/useDocumentAttachmentMutation";
import { useDocumentMutations } from "@/features/documents/queries/useDocumentMutations";
import {
  deserializeMarkdownToPlate,
  serializePlateEditorToMarkdown,
} from "@/features/editor/markdown-utils";
import { stripTransientEditorNodes } from "@/features/editor/sanitize-editor-value";
import { copyToClipboard } from "@/utils/clipboard";

export const resolveDocumentInitialBody = (doc: DocumentDetail): Value => {
  if (doc.body.length > 0) {
    return doc.body;
  }
  if (doc.markdown.trim() !== "") {
    return deserializeMarkdownToPlate(doc.markdown);
  }
  return [];
};

/**
 * Editing state shared by the document drawer and full-screen page: title and
 * body auto-save, plus a flush that resolves once every pending save has
 * reached the server (before navigating, closing, or unmounting).
 */
export function useDocumentEditorActions(
  doc: DocumentDetail | undefined,
  projectId: number,
) {
  const { updateMetadata, updateBody, deleteDocument } =
    useDocumentMutations(projectId);
  const { upload: uploadAttachment } = useDocumentAttachmentMutation();

  const editorRef = useRef<PlateEditor | null>(null);
  const savedBodyJsonRef = useRef<string | null>(null);
  const committedTitleRef = useRef<{ id: number; title: string } | null>(null);
  const inFlightRef = useRef(new Set<Promise<unknown>>());
  const [editorReady, setEditorReady] = useState(false);

  const documentId = doc?.id ?? 0;
  const isMarkdown = doc?.kind === "markdown";

  // Errors are toasted by the owning mutation; the tracked promise only
  // signals completion to flushPendingSaves.
  const track = useCallback((promise: Promise<unknown>) => {
    const settled = promise.catch(() => undefined);
    inFlightRef.current.add(settled);
    void settled.finally(() => inFlightRef.current.delete(settled));
    return settled;
  }, []);

  const persistBody = useCallback(
    (value: Value) => {
      if (documentId <= 0 || !isMarkdown) return;
      const sanitized = stripTransientEditorNodes(value);
      const serializedJson = JSON.stringify(sanitized);
      if (serializedJson === savedBodyJsonRef.current) return;

      savedBodyJsonRef.current = serializedJson;
      const markdown = serializePlateEditorToMarkdown(
        editorRef.current,
        sanitized,
      );
      track(
        updateBody.mutateAsync({ documentId, body: sanitized, markdown }),
      );
    },
    [documentId, isMarkdown, track, updateBody],
  );

  const commitPendingBody = useCallback(() => {
    if (editorRef.current) {
      persistBody(editorRef.current.children);
    }
  }, [persistBody]);

  /** Saves the title element's text when it differs from the last saved title. */
  const commitTitle = useCallback(
    (titleEl: HTMLElement | null) => {
      if (!doc || !titleEl) return;
      const nextTitle = (titleEl.textContent ?? "").trim();
      if (nextTitle === "") {
        titleEl.textContent = doc.title;
        return;
      }
      const lastTitle =
        committedTitleRef.current?.id === doc.id
          ? committedTitleRef.current.title
          : doc.title;
      if (nextTitle === lastTitle) return;

      committedTitleRef.current = { id: doc.id, title: nextTitle };
      track(
        updateMetadata
          .mutateAsync({ documentId: doc.id, title: nextTitle })
          .catch((err: unknown) => {
            committedTitleRef.current = null;
            throw err;
          }),
      );
    },
    [doc, track, updateMetadata],
  );

  const flushPendingSaves = useCallback(
    async (titleEl: HTMLElement | null) => {
      commitTitle(titleEl);
      commitPendingBody();
      await Promise.all(inFlightRef.current);
    },
    [commitPendingBody, commitTitle],
  );

  // Save the last keystrokes (still inside the debounce window) when the
  // editor unmounts or the page is hidden.
  const commitPendingBodyRef = useRef(commitPendingBody);
  useEffect(() => {
    commitPendingBodyRef.current = commitPendingBody;
  }, [commitPendingBody]);
  useEffect(() => {
    const flush = () => commitPendingBodyRef.current();
    window.addEventListener("pagehide", flush);
    return () => {
      window.removeEventListener("pagehide", flush);
      flush();
    };
  }, []);

  const handleEditorReady = useCallback((editor: PlateEditor) => {
    editorRef.current = editor;
    savedBodyJsonRef.current = JSON.stringify(
      stripTransientEditorNodes(editor.children),
    );
    setEditorReady(true);
  }, []);

  const resetEditor = useCallback(() => {
    editorRef.current = null;
    savedBodyJsonRef.current = null;
    setEditorReady(false);
  }, []);

  const handleCopyAsMarkdown = useCallback(async () => {
    if (!doc) return;
    try {
      const md = editorRef.current
        ? serializePlateEditorToMarkdown(editorRef.current)
        : doc.markdown;
      await copyToClipboard(md);
      toast("Copied as markdown");
    } catch {
      toast.error("Failed to copy as markdown");
    }
  }, [doc]);

  const handleUploadImage = useCallback(
    async (file: File): Promise<{ url: string }> => {
      if (documentId <= 0) {
        throw new Error("Document is not ready for image uploads.");
      }
      return uploadAttachment.mutateAsync({ documentId, file });
    },
    [documentId, uploadAttachment],
  );

  return {
    editorReady,
    updateMetadata,
    deleteDocument,
    handleEditorValueChange: persistBody,
    handleEditorReady,
    resetEditor,
    commitTitle,
    commitPendingBody,
    flushPendingSaves,
    handleCopyAsMarkdown,
    handleUploadImage,
  };
}
