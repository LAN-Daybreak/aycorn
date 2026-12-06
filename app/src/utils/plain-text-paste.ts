import type { ClipboardEvent } from "react";

export const handlePlainTextPaste = (
  e: ClipboardEvent<HTMLElement>,
  { singleLine = true }: { singleLine?: boolean } = {},
): void => {
  e.preventDefault();
  const rawText = e.clipboardData.getData("text/plain");
  if (!rawText) {
    return;
  }

  const text = singleLine ? rawText.replace(/[\r\n]+/g, " ") : rawText;

  // Prefer execCommand("insertText") so the native browser undo stack stays intact.
  if (
    typeof document.execCommand === "function" &&
    document.execCommand("insertText", false, text)
  ) {
    return;
  }

  const selection = window.getSelection();
  if (!selection || selection.rangeCount === 0) {
    return;
  }

  const range = selection.getRangeAt(0);
  range.deleteContents();
  const textNode = document.createTextNode(text);
  range.insertNode(textNode);
  range.setStartAfter(textNode);
  range.collapse(true);
  selection.removeAllRanges();
  selection.addRange(range);
};
