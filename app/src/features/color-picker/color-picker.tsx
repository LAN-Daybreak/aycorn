import { useState, type ReactNode } from "react";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { Button } from "@/components/ui/button";
import { ColorGrid } from "@/features/color-picker/color-grid";
import { stageSwatchClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

type ColorPickerProps = {
  value: string;
  onSelect: (color: string) => void;
  align?: "start" | "center" | "end";
  trigger?: ReactNode;
};

/**
 * Swatch button (or custom trigger) + color grid in a popover. Used standalone,
 * as the headerSlot of IconColorPicker, and in bulk action toolbars.
 */
export function ColorPicker({
  value,
  onSelect,
  align = "start",
  trigger,
}: ColorPickerProps) {
  const [open, setOpen] = useState(false);

  const handleSelect = (color: string) => {
    onSelect(color);
    setOpen(false);
  };

  return (
    <Popover open={open} onOpenChange={setOpen}>
      {trigger ? (
        <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      ) : (
        <Tooltip>
          <TooltipTrigger asChild>
            <PopoverTrigger asChild>
              <Button variant="ghost" size="icon-sm" aria-label="Change color">
                <span
                  aria-label={`${value} color`}
                  className={cn("inline-block size-4 rounded-sm", stageSwatchClass(value))}
                />
              </Button>
            </PopoverTrigger>
          </TooltipTrigger>
          <TooltipContent>{value || "Pick a color"}</TooltipContent>
        </Tooltip>
      )}
      {/* Picking a color must never reach an ancestor's onClick — the picker
          is used inside cards that navigate on click. */}
      <PopoverContent
        className="w-auto p-2"
        align={align}
        onClick={(e) => e.stopPropagation()}
      >
        <ColorGrid value={value} onSelect={handleSelect} />
      </PopoverContent>
    </Popover>
  );
}
