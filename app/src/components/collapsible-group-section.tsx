import React, { useRef, useState } from "react";
import { AnimatePresence, motion } from "framer-motion";
import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { ChevronDown, ChevronRight, GripVertical } from "lucide-react";
import { EditableHeader } from "@/components/EditableHeader";
import { useFocusAndSelect } from "@/hooks/useFocusAndSelect";
import { cn } from "@/lib/utils";

type Props = {
  sortableId: string;
  sortableData: Record<string, unknown>;
  name: string;
  displayName: string;
  placeholder: string;
  isDefault: boolean;
  count: number;
  isDropTarget: boolean;
  collapsed: boolean;
  onToggleCollapsed: () => void;
  onSaveName: (newName: string) => void;
  dragAriaLabel: string;
  collapseAriaLabel: string;
  emptyMessage: string;
  actions: React.ReactNode;
  children: React.ReactNode;
};

export function CollapsibleGroupSection({
  sortableId,
  sortableData,
  name,
  displayName,
  placeholder,
  isDefault,
  count,
  isDropTarget,
  collapsed,
  onToggleCollapsed,
  onSaveName,
  dragAriaLabel,
  collapseAriaLabel,
  emptyMessage,
  actions,
  children,
}: Props) {
  const [isEditingName, setIsEditingName] = useState(false);
  const nameRef = useRef<HTMLHeadingElement>(null);
  useFocusAndSelect(nameRef, isEditingName);

  const { attributes, listeners, setNodeRef, transform, transition, isDragging } =
    useSortable({ id: sortableId, data: sortableData });

  const handleSave = (newName: string) => {
    setIsEditingName(false);
    if (newName !== name) onSaveName(newName);
  };

  return (
    <div
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      className={cn(
        "flex flex-col gap-2 rounded-lg border border-transparent py-1 transition-colors",
        isDragging && "opacity-50",
        isDropTarget && !isDragging && "border-primary/40 bg-primary/5",
      )}
    >
      <div className="flex items-center gap-1">
        <button
          className="cursor-grab touch-none select-none text-muted-foreground hover:text-foreground p-1 rounded hover:bg-accent"
          data-drag-handle=""
          {...attributes}
          {...listeners}
          aria-label={dragAriaLabel}
        >
          <GripVertical className="size-4" />
        </button>

        <button
          onClick={onToggleCollapsed}
          className="text-muted-foreground hover:text-foreground p-0.5 rounded hover:bg-accent"
          aria-label={collapseAriaLabel}
        >
          {collapsed ? <ChevronRight className="size-4" /> : <ChevronDown className="size-4" />}
        </button>

        {isEditingName && !isDefault ? (
          <div
            className="flex-1 min-w-0"
            onClick={(e) => e.stopPropagation()}
            onKeyDown={(e) => e.stopPropagation()}
          >
            <EditableHeader
              ref={nameRef}
              value={name}
              setValue={handleSave}
              onBlur={() => setIsEditingName(false)}
              placeholder={placeholder}
              className="text-sm font-medium p-0.5 min-h-0"
            />
          </div>
        ) : (
          <button
            className={cn(
              "flex-1 min-w-0 text-left text-sm font-medium truncate px-0.5 py-0.5 rounded",
              !isDefault && "hover:bg-accent cursor-text hover:underline",
              isDefault && "cursor-default",
            )}
            onClick={() => {
              if (!isDefault) setTimeout(() => setIsEditingName(true), 0);
            }}
          >
            {displayName}
            <span className="text-muted-foreground font-normal ml-1.5">({count})</span>
          </button>
        )}

        <div className="flex items-center gap-0.5 shrink-0">{actions}</div>
      </div>

      <AnimatePresence initial={false}>
        {!collapsed && (
          <motion.div
            key="grid"
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.2, ease: "easeInOut" }}
            className="overflow-hidden"
          >
            <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-3 p-1 sm:pl-7">
              {count === 0 ? (
                <div className="col-span-full flex items-center justify-center rounded-lg border border-dashed py-6 text-sm text-muted-foreground">
                  {emptyMessage}
                </div>
              ) : (
                children
              )}
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}
