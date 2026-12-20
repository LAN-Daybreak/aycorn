import { useLocalStorage } from "@/hooks/useLocalStorage";

// Tracks which group IDs are collapsed, persisted in localStorage.
// Bulk ops merge into the existing set so collapsing groups visible under one
// tab or search term doesn't clobber the state of hidden groups.
export function useCollapsedIds(storageKey: string) {
  const [collapsedIds, setCollapsedIds] = useLocalStorage<number[]>(storageKey, []);

  const isCollapsed = (id: number) => collapsedIds.includes(id);

  const toggle = (id: number) =>
    setCollapsedIds((prev) =>
      prev.includes(id) ? prev.filter((i) => i !== id) : [...prev, id],
    );

  const collapseIds = (ids: number[]) =>
    setCollapsedIds((prev) => Array.from(new Set([...prev, ...ids])));

  const expandIds = (ids: number[]) =>
    setCollapsedIds((prev) => prev.filter((id) => !ids.includes(id)));

  return { collapsedIds, isCollapsed, toggle, collapseIds, expandIds };
}
