import React, { useState } from "react";
import { CircleAlert } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { TaskMappingGrid, type TaskMappingItem } from "@/components/task-mapping-grid";

type Props<T extends TaskMappingItem> = {
  allItems: T[];
  itemsToDelete: T[];
  isProtected: (item: T) => boolean;
  getLabel: (item: T) => string;
  renderIcon: (item: T) => React.ReactNode;
  renderBadge?: (item: T) => React.ReactNode;
  entitySingular: string;
  entityPlural: string;
  columnHeading: string;
  selectPlaceholder: string;
  descriptionTarget: string;
  mappingHint: string;
  skippedHint?: string;
  scrollable?: boolean;
  isPending: boolean;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onConfirm: (ids: number[], mappings: Record<number, number>, close: () => void) => void;
};

export function BulkDeleteWithTransferDialog<T extends TaskMappingItem>({
  allItems,
  itemsToDelete,
  isProtected,
  getLabel,
  renderIcon,
  renderBadge,
  entitySingular,
  entityPlural,
  columnHeading,
  selectPlaceholder,
  descriptionTarget,
  mappingHint,
  skippedHint,
  scrollable = false,
  isPending,
  open,
  onOpenChange,
  onConfirm,
}: Props<T>) {
  const deletable = itemsToDelete.filter((item) => !isProtected(item));
  const skippedCount = itemsToDelete.length - deletable.length;
  const withTasks = deletable.filter((item) => item.TaskCount > 0);
  const ordered = [...withTasks, ...deletable.filter((item) => item.TaskCount === 0)];

  const deletingIds = new Set(deletable.map((item) => item.ID));
  const surviving = allItems.filter((item) => !deletingIds.has(item.ID));
  const totalTaskCount = withTasks.reduce((sum, item) => sum + item.TaskCount, 0);

  const [mappings, setMappings] = useState<Record<number, number>>({});
  const allMapped = withTasks.every((item) => mappings[item.ID] !== undefined);
  const count = deletable.length;
  const noun = (n: number) => (n === 1 ? entitySingular : entityPlural);

  const handleOpenChange = (next: boolean) => {
    if (!next) setMappings({});
    onOpenChange(next);
  };

  const body =
    withTasks.length > 0 ? (
      <TaskMappingGrid
        sources={ordered}
        destinations={surviving}
        mappings={mappings}
        onChange={(fromId, toId) => setMappings((prev) => ({ ...prev, [fromId]: toId }))}
        fromHeading={columnHeading}
        toHeading="Move tasks to"
        selectPlaceholder={selectPlaceholder}
        getLabel={getLabel}
        renderIcon={renderIcon}
        renderBadge={renderBadge}
      />
    ) : (
      <div className="flex flex-col gap-2">
        {ordered.map((item) => (
          <div
            key={item.ID}
            className="flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2"
          >
            <span className="flex items-center gap-2">
              {renderIcon(item)}
              <span className="text-sm font-medium truncate">{getLabel(item)}</span>
            </span>
            {renderBadge?.(item)}
          </div>
        ))}
      </div>
    );

  const showSkipped = Boolean(skippedHint && skippedCount > 0);

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent
        className="sm:max-w-2xl"
        onPointerDownOutside={(e) => e.preventDefault()}
      >
        <DialogHeader>
          <DialogTitle>
            Delete {count} {noun(count)}?
          </DialogTitle>
          <DialogDescription>
            {withTasks.length > 0 ? (
              <>
                <span className="font-bold">
                  {withTasks.length} {noun(withTasks.length)}
                </span>{" "}
                {withTasks.length === 1 ? "holds" : "hold"} tasks that must be moved to {descriptionTarget} before deletion.
                This action cannot be undone.
              </>
            ) : (
              "This action cannot be undone."
            )}
          </DialogDescription>
        </DialogHeader>

        {scrollable ? (
          <div className="max-h-[50vh] overflow-y-auto -mx-1 px-1">{body}</div>
        ) : (
          body
        )}

        {(withTasks.length > 0 || showSkipped) && (
          <div className="flex items-start gap-2 rounded-md bg-muted/50 px-3 py-2 text-xs text-muted-foreground">
            <CircleAlert className="size-3.5 mt-0.5 shrink-0" />
            <span>
              {showSkipped && <>{skippedHint} </>}
              {withTasks.length > 0 && mappingHint}
            </span>
          </div>
        )}

        <DialogFooter className="flex flex-row justify-end">
          <Button variant="outline" onClick={() => handleOpenChange(false)}>
            Cancel
          </Button>
          <Button
            variant="destructive"
            disabled={count === 0 || !allMapped || isPending}
            onClick={() =>
              onConfirm(
                itemsToDelete.map((item) => item.ID),
                mappings,
                () => handleOpenChange(false),
              )
            }
          >
            {totalTaskCount > 0
              ? `Delete & move ${totalTaskCount} task${totalTaskCount !== 1 ? "s" : ""}`
              : `Delete ${count} ${noun(count)}`}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
