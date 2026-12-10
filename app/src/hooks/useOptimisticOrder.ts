import { useCallback, useState } from "react";

type OrderOverride<T> = {
  base: readonly T[];
  items: T[];
};

/**
 * Holds a transient client-side ordering (a dnd-kit drag or an in-flight
 * reorder mutation) on top of a server-owned list. The override is tied to the
 * `serverItems` reference it was made from and is ignored once that reference
 * changes (e.g. after a refetch), so no `useEffect` mirroring or render-time
 * `setState` is needed. Call `resetOrder` to revert, e.g. when a mutation fails.
 */
export const useOptimisticOrder = <T>(serverItems: T[]) => {
  const [override, setOverride] = useState<OrderOverride<T> | null>(null);

  const items = override?.base === serverItems ? override.items : serverItems;

  const setOrder = useCallback(
    (updater: T[] | ((current: T[]) => T[])) => {
      setOverride((prev) => {
        const current = prev?.base === serverItems ? prev.items : serverItems;
        const next = typeof updater === "function" ? updater(current) : updater;
        return next === current ? prev : { base: serverItems, items: next };
      });
    },
    [serverItems],
  );

  const resetOrder = useCallback(() => setOverride(null), []);

  return { items, setOrder, resetOrder };
};
