import React from "react";
import { ArrowLeftRightIcon } from "lucide-react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";

export type TaskMappingItem = {
  ID: number;
  TaskCount: number;
};

type Props<T extends TaskMappingItem> = {
  sources: T[];
  destinations: T[];
  mappings: Record<number, number>;
  onChange: (fromId: number, toId: number) => void;
  fromHeading: string;
  toHeading: string;
  selectPlaceholder: string;
  getLabel: (item: T) => string;
  renderIcon: (item: T) => React.ReactNode;
  renderBadge?: (item: T) => React.ReactNode;
};

/**
 * Responsive 3-column task remapping grid shared by bulk delete-with-transfer
 * dialogs and workflow switching. Empty sources span full width with "No tasks".
 */
export function TaskMappingGrid<T extends TaskMappingItem>({
  sources,
  destinations,
  mappings,
  onChange,
  fromHeading,
  toHeading,
  selectPlaceholder,
  getLabel,
  renderIcon,
  renderBadge,
}: Props<T>) {
  return (
    <div className="grid grid-cols-[1fr] sm:grid-cols-[1fr_auto_1fr] items-center gap-x-3 gap-y-4 sm:gap-y-2">
      <p className="hidden sm:inline text-xs font-medium text-muted-foreground">
        {fromHeading}
      </p>
      <span className="hidden sm:inline" />
      <p className="hidden sm:inline text-xs font-medium text-muted-foreground">
        {toHeading}
      </p>

      {sources.map((item) => {
        if (item.TaskCount === 0) {
          return (
            <div
              key={item.ID}
              className="col-span-1 sm:col-span-3 flex items-center justify-between gap-2 rounded-md border border-border px-3 py-2"
            >
              <span className="flex items-center gap-2">
                {renderIcon(item)}
                <span className="text-sm font-medium truncate">{getLabel(item)}</span>
                <span className="text-xs text-muted-foreground">No tasks</span>
              </span>
              {renderBadge?.(item)}
            </div>
          );
        }

        const selector = (
          <Select
            value={mappings[item.ID]?.toString() ?? ""}
            onValueChange={(val) => onChange(item.ID, Number(val))}
          >
            <SelectTrigger className="w-full">
              <SelectValue placeholder={selectPlaceholder} />
            </SelectTrigger>
            <SelectContent>
              {destinations.map((dest) => (
                <SelectItem key={dest.ID} value={dest.ID.toString()}>
                  <span className="flex items-center gap-2">
                    {renderIcon(dest)}
                    <span className="truncate">{getLabel(dest)}</span>
                    {renderBadge?.(dest)}
                  </span>
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        );

        return (
          <React.Fragment key={item.ID}>
            <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4 sm:gap-2 rounded-md border border-border px-3 py-2">
              <span className="flex justify-between w-full">
                <span className="flex items-center gap-2">
                  {renderIcon(item)}
                  <span className="text-sm font-medium truncate">{getLabel(item)}</span>
                  <span className="text-xs text-muted-foreground">
                    {item.TaskCount} task{item.TaskCount !== 1 ? "s" : ""}
                  </span>
                </span>
                {renderBadge?.(item)}
              </span>
              <div className="flex sm:hidden">{selector}</div>
            </div>

            <ArrowLeftRightIcon className="hidden sm:flex text-muted-foreground size-4" />
            <div className="hidden sm:flex">{selector}</div>
          </React.Fragment>
        );
      })}
    </div>
  );
}
