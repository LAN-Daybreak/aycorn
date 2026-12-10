import { useMemo, useState } from "react";
import { arrayMove } from "@dnd-kit/sortable";

type OrderOverride = { baseKey: string; ids: number[] };

/**
 * Optimistic drag-reorder over server-ordered items (the dnd reorder
 * carve-out). The override is tied to the server order it was made against:
 * once the server list's ID order changes (refetch, add, delete) it is dropped,
 * so the server always wins. Renames keep the override and show fresh data.
 */
export const useOptimisticOrder = <T extends { ID: number }>(items: T[]) => {
  const baseKey = items.map((i) => i.ID).join(",");
  const [override, setOverride] = useState<OrderOverride | null>(null);
  if (override !== null && override.baseKey !== baseKey) {
    setOverride(null);
  }

  const ordered = useMemo(() => {
    if (override === null || override.baseKey !== baseKey) return items;
    const byId = new Map(items.map((i) => [i.ID, i]));
    const result: T[] = [];
    for (const id of override.ids) {
      const item = byId.get(id);
      if (item) result.push(item);
    }
    return result;
  }, [override, items, baseKey]);

  /** Moves `activeId` to `overId`'s position; returns the new ID order, or null if nothing moved. */
  const move = (activeId: number, overId: number) => {
    const ids = ordered.map((i) => i.ID);
    const from = ids.indexOf(activeId);
    const to = ids.indexOf(overId);
    if (from === -1 || to === -1 || from === to) return null;
    const next = arrayMove(ids, from, to);
    setOverride({ baseKey, ids: next });
    return next;
  };

  const reset = () => setOverride(null);

  return {
    ordered,
    isReordered: ordered.map((i) => i.ID).join(",") !== baseKey,
    move,
    reset,
  };
};
