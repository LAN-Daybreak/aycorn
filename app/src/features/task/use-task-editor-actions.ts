import { useContext, useRef, useState } from "react";
import type { Value } from "platejs";
import type { PlateEditor } from "platejs/react";
import { serializeMd } from "@platejs/markdown";
import { toast } from "sonner";
import { copyToClipboard } from "@/utils/clipboard";
import { TaskContext } from "@/contexts/task-context";
import { useTaskMutation } from "@/queries/useTaskMutation";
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

  const handleEditorValueChange = (value: Value) => {
    const sanitized = stripTransientEditorNodes(value);
    setTask({ ...task, Body: sanitized });
    if (task.ID !== 0) {
      if (JSON.stringify(sanitized) === JSON.stringify(savedBodyRef.current)) {
        return;
      }
      savedBodyRef.current = sanitized;
      updateBody.mutate({ taskId: task.ID, body: sanitized });
    }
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
    savedBodyRef.current = stripTransientEditorNodes(editor.children);
    setEditorReady(true);
  };

  const resetEditor = () => {
    editorRef.current = null;
    setEditorReady(false);
  };

  const commitPendingBody = () => {
    const editor = editorRef.current;
    if (!editor || task.ID === 0) return;
    // Compare against the editor's own mount baseline so plugin normalisation
    // (e.g. adding a trailing paragraph to an empty body) doesn't trigger a write.
    const body = stripTransientEditorNodes(editor.children);
    if (JSON.stringify(body) !== JSON.stringify(savedBodyRef.current)) {
      savedBodyRef.current = body;
      updateBody.mutate({ taskId: task.ID, body });
    }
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
  };
}
