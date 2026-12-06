export const copyToClipboard = async (text: string): Promise<void> => {
  if (window.isSecureContext && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return;
    } catch {
      // Fall through to execCommand fallback if the Clipboard API rejects.
    }
  }

  const prevFocused =
    document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null;
  const container =
    prevFocused?.closest('[role="dialog"], [role="alertdialog"]') ??
    document.body;

  const textarea = document.createElement("textarea");
  textarea.value = text;
  textarea.setAttribute("readonly", "");
  textarea.style.position = "fixed";
  textarea.style.top = "0";
  textarea.style.left = "0";
  textarea.style.opacity = "0";
  textarea.style.pointerEvents = "none";

  container.appendChild(textarea);
  try {
    textarea.focus({ preventScroll: true });
    textarea.select();
    textarea.setSelectionRange(0, text.length);
    if (!document.execCommand("copy")) {
      throw new Error("Copy command failed");
    }
  } finally {
    container.removeChild(textarea);
    prevFocused?.focus({ preventScroll: true });
  }
};
