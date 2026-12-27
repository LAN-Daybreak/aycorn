import { useCallback, useRef, useSyncExternalStore } from "react";
import type { Value } from "platejs";
import { toast } from "sonner";
import type { DocumentDetail } from "@/features/documents/document-types";
import { useDocumentAttachmentMutation } from "@/features/documents/queries/useDocumentAttachmentMutation";
import { useDocumentMutations } from "@/features/documents/queries/useDocumentMutations";
import {
  deserializeMarkdownToPlate,
  serializePlateEditorToMarkdown,
} from "@/features/editor/markdown-utils";
import type { EditorSaveQueue } from "@/features/editor/editor-save-queue";
import { useEditorAutosave } from "@/features/editor/use-editor-autosave";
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
    useDocumentMutations(projectId, doc?.id);
  const { upload: uploadAttachment } = useDocumentAttachmentMutation();

  const titleRef = useRef<HTMLHeadingElement>(null);
  const documentId = doc?.id ?? 0;

  const commitTitle = (queue: EditorSaveQueue) => {
    const el = titleRef.current;
    if (!doc || !el) return;
    const title = (el.textContent ?? "").trim();
    const current = queue.latest("title") ?? doc.title;
    if (!title) {
      el.textContent = current;
      return;
    }
    if (title === current) return;
    queue.save("title", title, (documentId) =>
      updateMetadata.mutateAsync({ documentId, title }),
    );
  };

  const {
    queue,
    editorRef,
    editorReady,
    handleEditorReady,
    persistBody,
    resetEditor,
    flushPendingSaves,
    saveFailed,
  } = useEditorAutosave({
    itemId: documentId,
    commitTitle,
    saveBody: (documentId, body, editor) =>
      updateBody.mutateAsync({
        documentId,
        body,
        markdown: serializePlateEditorToMarkdown(editor, body),
      }),
  });

  // An earlier response may update doc.title after a newer edit has blurred.
  // Keep that newer text in the heading, including after a failed save.
  const title = useSyncExternalStore(
    queue.subscribe,
    () => queue.latest("title") ?? doc?.title ?? "",
  );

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
  }, [doc, editorRef]);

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
    titleRef,
    title,
    handleEditorValueChange: persistBody,
    handleEditorReady,
    resetEditor,
    commitTitle: () => commitTitle(queue),
    saveFailed,
    flushPendingSaves,
    handleCopyAsMarkdown,
    handleUploadImage,
  };
}
