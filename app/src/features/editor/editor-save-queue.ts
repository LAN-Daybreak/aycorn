type Write = {
  value: string;
  send: (itemId: number) => Promise<unknown>;
};

type SaveStatus = "idle" | "saving" | "error";

/**
 * One queue per edited item. A field is the unit that a PUT replaces, e.g.
 * the entire task metadata or the body. Keep the latest desired value even
 * when it matches the baseline: an intervening write may still land.
 */
export const createEditorSaveQueue = (
  itemId: number,
  isCurrent: () => boolean = () => true,
) => {
  const saved = new Map<string, string>();
  const pending = new Map<string, Write>();
  const listeners = new Set<() => void>();
  let running: Promise<boolean> | null = null;
  let status: SaveStatus = "idle";

  const notify = () => listeners.forEach((listener) => listener());
  const latest = (field: string) =>
    pending.get(field)?.value ?? saved.get(field);

  const drain = async () => {
    // Failure of one field shouldn't prevent the other fields from saving.
    // Leave failed writes queued for the next flush, without a retry loop.
    const failed = new Set<Write>();
    while (pending.size) {
      if (!isCurrent()) return false;
      const next = [...pending].find(([, write]) => !failed.has(write));
      if (!next) return false;
      const [field, write] = next;
      try {
        await write.send(itemId);
      } catch {
        // The owning mutation shows the server error.
        failed.add(write);
        continue;
      }
      saved.set(field, write.value);
      if (pending.get(field)?.value === write.value) pending.delete(field);
    }
    return true;
  };

  const flush = async (capture?: () => void): Promise<boolean> => {
    capture?.();
    while (pending.size) {
      if (!running) {
        status = "saving";
        running = drain().then((success) => {
          running = null;
          status = success ? "idle" : "error";
          notify();
          return success;
        });
        notify();
      }
      if (!(await running)) return false;
      // A keystroke during the request may still be inside the debounce window.
      capture?.();
    }
    return true;
  };

  return {
    subscribe: (listener: () => void) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    getStatus: () => status,
    latest,
    setBaseline: (field: string, value: string) => {
      if (!pending.has(field)) saved.set(field, value);
    },
    save: (field: string, value: string, send: Write["send"]) => {
      if (itemId <= 0) return;
      if (latest(field) !== value) {
        pending.set(field, { value, send });
        notify();
      }
      if (pending.has(field)) void flush();
    },
    flush,
  };
};

export type EditorSaveQueue = ReturnType<typeof createEditorSaveQueue>;
