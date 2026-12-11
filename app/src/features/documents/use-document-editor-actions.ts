import { useCallback, useRef, useState } from "react";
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
  if (doc.body && doc.body.length > 0) {
    return doc.body;
  }
  if (doc.markdown && doc.markdown.trim() !== "") {
    return deserializeMarkdownToPlate(doc.markdown);
  }
  return [];
};

export function useDocumentEditorActions(doc: DocumentDetail | undefined) {
  const projectId = doc?.project ?? 0;
  const documentId = doc?.id ?? 0;
  const { updateMetadata, updateBody, deleteDocument } =
    useDocumentMutations(projectId);
  const { upload: uploadAttachment } = useDocumentAttachmentMutation();

  const editorRef = useRef<PlateEditor | null>(null);
  const savedBodyJsonRef = useRef<string | null>(null);
  const [editorReady, setEditorReady] = useState(false);

  const persistBody = useCallback(
    (value: Value) => {
      if (!documentId || documentId <= 0 || doc?.kind !== "markdown") return;
      const sanitized = stripTransientEditorNodes(value);
      const serializedJson = JSON.stringify(sanitized);
      if (serializedJson === savedBodyJsonRef.current) return;

      savedBodyJsonRef.current = serializedJson;
      const markdown = serializePlateEditorToMarkdown(
        editorRef.current,
        sanitized,
      );
      updateBody.mutate({
        documentId,
        body: sanitized,
        markdown,
      });
    },
    [doc?.kind, documentId, updateBody],
  );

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

  const commitPendingBody = useCallback(() => {
    if (editorRef.current) {
      persistBody(editorRef.current.children);
    }
  }, [persistBody]);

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
      if (!documentId || documentId <= 0) {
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
    commitPendingBody,
    handleCopyAsMarkdown,
    handleUploadImage,
  };
}
