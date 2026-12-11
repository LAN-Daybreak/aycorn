import { useContext, useRef, useState } from "react";
import type { TRange, Value } from "platejs";
import type { PlateEditor } from "platejs/react";
import { serializeMd } from "@platejs/markdown";
import { toast } from "sonner";
import { copyToClipboard } from "@/utils/clipboard";
import { TaskContext } from "@/contexts/task-context";
import { useTaskMutation } from "@/queries/useTaskMutation";
import {
  insertDocumentLinkIntoEditor,
  restoreEditorSelection,
  type InsertDocumentLinkOptions,
} from "@/features/editor/transforms";
import { stripTransientEditorNodes } from "@/features/editor/sanitize-editor-value";
import { extractPlainText } from "@/features/task/task-utils";
import type { Task } from "@/types/types";

export function useTaskEditorActions(projectId: number) {
  const { state: task, setState: setTask } = useContext(TaskContext);
  const { update, updateBody, deleteTask } = useTaskMutation(projectId);
  const editorRef = useRef<PlateEditor | null>(null);
  // The body as it was last persisted (or as the editor normalised it on mount).
  // Used to decide whether closing a drawer has unsaved body changes to flush.
  const savedBodyRef = useRef<Value | null>(null);
  const [editorReady, setEditorReady] = useState(false);

  const handleTaskChanges = (updatedTask: Task) => {
    // A PUT with id 0 (create still in flight, or context reset on close) targets
    // no row and silently updates nothing — the local state update is enough.
    if (updatedTask.ID === 0) return;
    update.mutate(updatedTask);
  };

  // Every body write goes through here so an open slash/emoji combobox (a
  // transient inline node) is never persisted, and unchanged bodies are skipped.
  const persistBody = (value: Value) => {
    const body = stripTransientEditorNodes(value);
    if (task.ID !== 0 && JSON.stringify(body) !== JSON.stringify(savedBodyRef.current)) {
      savedBodyRef.current = body;
      updateBody.mutate({ taskId: task.ID, body });
    }
    return body;
  };

  const handleEditorValueChange = (value: Value) => {
    setTask({ ...task, Body: persistBody(value) });
  };

  const handleCopyAsMarkdown = async () => {
    if (!editorRef.current) return;
    try {
      const bodyMd = serializeMd(editorRef.current);
      const content = task.Name ? `# ${task.Name}\n\n${bodyMd}` : bodyMd;
      await copyToClipboard(content);
      toast("Copied as markdown");
    } catch {
      toast.error("Failed to copy as markdown");
    }
  };

  const handleCopyAsPlainText = async () => {
    try {
      const bodyText = extractPlainText(task.Body);
      const content = task.Name ? `${task.Name}\n\n${bodyText}` : bodyText;
      await copyToClipboard(content);
      toast("Copied as plain text");
    } catch {
      toast.error("Failed to copy as plain text");
    }
  };

  const handleEditorReady = (editor: PlateEditor) => {
    editorRef.current = editor;
    savedBodyRef.current = editor.children;
    setEditorReady(true);
  };

  const resetEditor = () => {
    editorRef.current = null;
    setEditorReady(false);
  };

  const commitPendingBody = () => {
    // Compared against the editor's own mount baseline so plugin normalisation
    // (e.g. adding a trailing paragraph to an empty body) doesn't trigger a write.
    if (editorRef.current) persistBody(editorRef.current.children);
  };

  /** Returns false when the task editor isn't mounted yet (nothing inserted). */
  const insertDocumentLink = (
    url: string,
    label: string,
    options?: InsertDocumentLinkOptions,
  ): boolean => {
    if (!editorRef.current) return false;
    insertDocumentLinkIntoEditor(editorRef.current, url, label, options);
    setTask({ ...task, Body: persistBody(editorRef.current.children) });
    return true;
  };

  /** Returns focus to the editor (at `savedSelection` when still valid). */
  const focusEditor = (savedSelection: TRange | null = null) => {
    const editor = editorRef.current;
    if (!editor) return;
    restoreEditorSelection(editor, savedSelection);
    editor.tf.focus();
  };

  return {
    task,
    deleteTask,
    editorReady,
    handleTaskChanges,
    handleEditorValueChange,
    handleCopyAsMarkdown,
    handleCopyAsPlainText,
    handleEditorReady,
    resetEditor,
    commitPendingBody,
    insertDocumentLink,
    focusEditor,
  };
}
