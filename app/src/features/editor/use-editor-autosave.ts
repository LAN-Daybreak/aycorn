import {
  createRef,
  useCallback,
  useLayoutEffect,
  useMemo,
  useState,
  useSyncExternalStore,
} from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useBlocker } from "@tanstack/react-router";
import type { Value } from "platejs";
import type { PlateEditor } from "platejs/react";
import {
  getAuthEpoch,
  isAuthSessionCurrent,
} from "@/features/auth/auth-session";
import {
  createEditorSaveQueue,
  type EditorSaveQueue,
} from "@/features/editor/editor-save-queue";
import { stripTransientEditorNodes } from "@/features/editor/sanitize-editor-value";
import { useStableCallback } from "@/hooks/useStableCallback";

export const useEditorAutosave = ({
  itemId,
  commitTitle,
  saveBody,
}: {
  /** Zero for a closed drawer or an item that hasn't loaded yet. */
  itemId: number;
  commitTitle: (queue: EditorSaveQueue) => void;
  saveBody: (id: number, body: Value, editor: PlateEditor) => Promise<unknown>;
}) => {
  const queryClient = useQueryClient();
  const { queue, editorRef } = useMemo(() => {
    const epoch = getAuthEpoch();
    return {
      queue: createEditorSaveQueue(itemId, () =>
        isAuthSessionCurrent(queryClient, epoch),
      ),
      editorRef: createRef<PlateEditor>(),
    };
  }, [itemId, queryClient]);
  const status = useSyncExternalStore(queue.subscribe, queue.getStatus);
  const [readyId, setReadyId] = useState(0);

  const handleEditorReady = (editor: PlateEditor) => {
    if (!itemId) return;
    editorRef.current = editor;
    // Plate normalizes the initial value, including empty trailing paragraphs.
    queue.setBaseline(
      "body",
      JSON.stringify(stripTransientEditorNodes(editor.children)),
    );
    setReadyId(itemId);
  };

  const persistBody = (value: Value) => {
    const editor = editorRef.current;
    const body = stripTransientEditorNodes(value);
    if (editor && itemId) {
      queue.save("body", JSON.stringify(body), (id) =>
        saveBody(id, body, editor),
      );
    }
    return body;
  };

  const capture = useStableCallback((source: EditorSaveQueue) => {
    // Never read a replacement editor's DOM into the outgoing item's queue.
    if (source !== queue || !itemId) return;
    commitTitle(queue);
    if (editorRef.current) persistBody(editorRef.current.children);
  });
  const flushPendingSaves = useCallback(
    () => queue.flush(() => capture(queue)),
    [queue, capture],
  );

  useBlocker({
    disabled: !itemId,
    shouldBlockFn: async () => !(await flushPendingSaves()),
    enableBeforeUnload: () => {
      void flushPendingSaves();
      return queue.getStatus() !== "idle";
    },
  });

  // Layout cleanup can still read the focused title before React detaches it.
  useLayoutEffect(() => {
    if (!itemId) return;
    const flush = () => void flushPendingSaves();
    window.addEventListener("pagehide", flush);
    return () => {
      window.removeEventListener("pagehide", flush);
      flush();
      // An outstanding flush must not re-read a destroyed Plate instance.
      editorRef.current = null;
    };
  }, [itemId, editorRef, flushPendingSaves]);

  const resetEditor = () => {
    editorRef.current = null;
    setReadyId(0);
  };

  return {
    queue,
    editorRef,
    editorReady: itemId > 0 && readyId === itemId,
    handleEditorReady,
    persistBody,
    resetEditor,
    flushPendingSaves,
    saveFailed: status === "error",
  };
};
