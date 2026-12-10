import { useMemo, useState } from "react";
import {
  KeyboardSensor,
  PointerSensor,
  closestCenter,
  useSensor,
  useSensors,
  type DragEndEvent,
  type DragOverEvent,
  type DragStartEvent,
  type DropAnimation,
  type Over,
} from "@dnd-kit/core";
import { CSS } from "@dnd-kit/utilities";
import { arrayMove, sortableKeyboardCoordinates } from "@dnd-kit/sortable";
import { useSharedSelection } from "@/hooks/useSelection";

const successDropAnimation: DropAnimation = {
  duration: 200,
  easing: "ease-out",
  keyframes: ({ transform }) => [
    { opacity: 1, transform: CSS.Transform.toString(transform.initial) },
    { opacity: 0, transform: CSS.Transform.toString(transform.initial) },
  ],
};

const cancelDropAnimation: DropAnimation = { duration: 250, easing: "ease" };

type MoveCallbacks = { onSettled: () => void };

type GroupDragOverride = {
  baseOrderKey: string;
  orderedIds: number[];
};

type Options<TGroup extends { ID: number }, TItem extends { ID: number }> = {
  groups: TGroup[];
  items: TItem[];
  search: string;
  groupPrefix: string;
  itemPrefix: string;
  getItemGroupId: (item: TItem) => number;
  matchesSearch: (item: TItem, lowerQuery: string) => boolean;
  onReorderGroups: (orderedIds: number[], revert: () => void) => void;
  onMoveSingle: (item: TItem, targetGroupId: number, callbacks: MoveCallbacks) => void;
  onMoveBulk: (itemIds: number[], targetGroupId: number, callbacks: MoveCallbacks) => void;
};

export function useGroupedSortableBoard<
  TGroup extends { ID: number },
  TItem extends { ID: number },
>({
  groups,
  items,
  search,
  groupPrefix,
  itemPrefix,
  getItemGroupId,
  matchesSearch,
  onReorderGroups,
  onMoveSingle,
  onMoveBulk,
}: Options<TGroup, TItem>) {
  const { wrapDragStart, wrapDragEnd } = useSharedSelection();

  const groupsOrderKey = groups.map((g) => g.ID).join(",");
  const [dragOrder, setDragOrder] = useState<GroupDragOverride | null>(null);
  if (dragOrder !== null && dragOrder.baseOrderKey !== groupsOrderKey) {
    setDragOrder(null);
  }

  const orderedGroups = useMemo(() => {
    if (!dragOrder || dragOrder.baseOrderKey !== groupsOrderKey) {
      return groups;
    }
    const byId = new Map(groups.map((g) => [g.ID, g]));
    const ordered: TGroup[] = [];
    for (const id of dragOrder.orderedIds) {
      const group = byId.get(id);
      if (group) {
        ordered.push(group);
        byId.delete(id);
      }
    }
    for (const remaining of byId.values()) {
      ordered.push(remaining);
    }
    return ordered;
  }, [dragOrder, groups, groupsOrderKey]);

  const [activeDragId, setActiveDragId] = useState<string | null>(null);
  const [dragOverGroupId, setDragOverGroupId] = useState<number | null>(null);
  // itemId -> optimistic groupId while a single or bulk drag move is in flight.
  const [pendingMoves, setPendingMoves] = useState<Record<number, number>>({});
  const [dropResult, setDropResult] = useState<"success" | "cancel" | null>(null);

  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 4 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const itemsByGroup = useMemo(() => {
    const map = new Map<number, TItem[]>();
    for (const item of items) {
      const groupId = pendingMoves[item.ID] ?? getItemGroupId(item);
      const bucket = map.get(groupId) ?? [];
      bucket.push(item);
      map.set(groupId, bucket);
    }
    return map;
  }, [items, pendingMoves, getItemGroupId]);

  const filteredByGroup = useMemo(() => {
    if (!search) return itemsByGroup;
    const q = search.toLowerCase();
    const filtered = new Map<number, TItem[]>();
    for (const [groupId, groupItems] of itemsByGroup) {
      const matching = groupItems.filter((item) => matchesSearch(item, q));
      if (matching.length > 0) filtered.set(groupId, matching);
    }
    return filtered;
  }, [itemsByGroup, search, matchesSearch]);

  const totalFilteredCount = useMemo(
    () => Array.from(filteredByGroup.values()).reduce((n, list) => n + list.length, 0),
    [filteredByGroup],
  );

  const clearPendingMoves = (ids: number[]) =>
    setPendingMoves((prev) => {
      const next = { ...prev };
      for (const id of ids) delete next[id];
      return next;
    });

  const handleDragStart = (e: DragStartEvent) => {
    setActiveDragId(String(e.active.id));
    setDropResult(null);
  };

  const handleDragOver = (e: DragOverEvent) => {
    const activeId = String(e.active.id);
    const overId = e.over ? String(e.over.id) : null;

    if (
      activeId.startsWith(groupPrefix) &&
      overId?.startsWith(groupPrefix) &&
      activeId !== overId
    ) {
      setDragOrder((prev) => {
        const currentIds =
          prev && prev.baseOrderKey === groupsOrderKey
            ? prev.orderedIds
            : groups.map((g) => g.ID);
        const oldIndex = currentIds.findIndex((id) => `${groupPrefix}${id}` === activeId);
        const newIndex = currentIds.findIndex((id) => `${groupPrefix}${id}` === overId);
        if (oldIndex === -1 || newIndex === -1 || oldIndex === newIndex) return prev;
        return {
          baseOrderKey: groupsOrderKey,
          orderedIds: arrayMove(currentIds, oldIndex, newIndex),
        };
      });
    }

    if (overId?.startsWith(groupPrefix) && activeId.startsWith(itemPrefix)) {
      setDragOverGroupId(parseInt(overId.slice(groupPrefix.length)));
    } else {
      setDragOverGroupId(null);
    }
  };

  const handleDragEnd = (e: DragEndEvent) => {
    const { active, over } = e;
    const activeId = String(active.id);
    setActiveDragId(null);
    setDragOverGroupId(null);

    if (!over) {
      if (activeId.startsWith(itemPrefix)) setDropResult("cancel");
      if (activeId.startsWith(groupPrefix)) setDragOrder(null);
      return;
    }

    const overId = String(over.id);

    if (activeId.startsWith(groupPrefix) && overId.startsWith(groupPrefix)) {
      const nextIds = orderedGroups.map((g) => g.ID);
      if (nextIds.join(",") === groupsOrderKey) {
        setDragOrder(null);
        return;
      }
      onReorderGroups(nextIds, () => setDragOrder(null));
    } else if (activeId.startsWith(itemPrefix) && overId.startsWith(groupPrefix)) {
      const itemId = parseInt(activeId.slice(itemPrefix.length));
      const newGroupId = parseInt(overId.slice(groupPrefix.length));
      const item = items.find((x) => x.ID === itemId);
      if (!item || getItemGroupId(item) === newGroupId) {
        setDropResult("cancel");
        return;
      }

      setDropResult("success");
      setPendingMoves((prev) => ({ ...prev, [itemId]: newGroupId }));
      onMoveSingle(item, newGroupId, {
        onSettled: () => clearPendingMoves([itemId]),
      });
    }
  };

  const handleBulkMove = (ids: Set<string>, over: Over | null) => {
    setActiveDragId(null);
    setDragOverGroupId(null);

    const overId = over ? String(over.id) : null;
    if (!overId?.startsWith(groupPrefix)) {
      setDropResult("cancel");
      return;
    }
    const newGroupId = parseInt(overId.slice(groupPrefix.length));
    const itemIds = Array.from(ids)
      .filter((id) => id.startsWith(itemPrefix))
      .map((id) => parseInt(id.slice(itemPrefix.length)))
      .filter((id) => {
        const item = items.find((x) => x.ID === id);
        return item !== undefined && getItemGroupId(item) !== newGroupId;
      });

    if (itemIds.length === 0) {
      setDropResult("cancel");
      return;
    }

    setDropResult("success");
    setPendingMoves((prev) => {
      const next = { ...prev };
      for (const id of itemIds) next[id] = newGroupId;
      return next;
    });
    onMoveBulk(itemIds, newGroupId, {
      onSettled: () => clearPendingMoves(itemIds),
    });
  };

  const handleDragCancel = () => {
    setActiveDragId(null);
    setDragOverGroupId(null);
    setDragOrder(null);
    setDropResult("cancel");
  };

  const activeDragItem = items.find((x) => activeDragId === `${itemPrefix}${x.ID}`);
  const dropAnimation =
    dropResult === "success"
      ? successDropAnimation
      : dropResult === "cancel"
        ? cancelDropAnimation
        : null;

  return {
    orderedGroups,
    itemsByGroup,
    filteredByGroup,
    totalFilteredCount,
    activeDragItem,
    isGroupDropTarget: (groupId: number) =>
      dragOverGroupId === groupId && activeDragId?.startsWith(itemPrefix) === true,
    sortableItems: orderedGroups.map((g) => `${groupPrefix}${g.ID}`),
    dropAnimation,
    dndContextProps: {
      sensors,
      collisionDetection: closestCenter,
      onDragStart: wrapDragStart(handleDragStart),
      onDragOver: handleDragOver,
      onDragEnd: wrapDragEnd(handleDragEnd, handleBulkMove),
      onDragCancel: handleDragCancel,
    },
  };
}
