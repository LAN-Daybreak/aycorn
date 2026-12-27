import { useContext, useRef } from "react";
import type { TRange, Value } from "platejs";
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
import { useEditorAutosave } from "@/features/editor/use-editor-autosave";
import type { EditableTaskNameHandle } from "@/features/task/header/editable-task-name";
import { extractPlainText } from "@/features/task/task-utils";
import type { Task } from "@/types/types";

export function useTaskEditorActions(projectId: number, open = true) {
  const { state: task, setState: setTask } = useContext(TaskContext);
  const { update, updateBody, deleteTask } = useTaskMutation(projectId, task.ID);
  const nameRef = useRef<EditableTaskNameHandle>(null);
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
    itemId: open ? task.ID : 0,
    commitTitle: () => nameRef.current?.commit(),
    saveBody: (taskId, body) => updateBody.mutateAsync({ taskId, body }),
  });

  const handleTaskChanges = (updatedTask: Task) => {
    if (!open || !updatedTask.ID || updatedTask.ID !== task.ID) return;
    // The general PUT replaces all properties except the separately saved body.
    const metadata = JSON.stringify({ ...updatedTask, Body: undefined });
    queue.save("metadata", metadata, () => update.mutateAsync(updatedTask));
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
    nameRef,
    flushPendingSaves,
    saveFailed,
    insertDocumentLink,
    focusEditor,
  };
}
