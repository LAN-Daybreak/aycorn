import React from "react";

import type { DropdownMenuItemProps } from "@radix-ui/react-dropdown-menu";
import { CheckIcon } from "lucide-react";

import { buttonVariants } from "@/components/ui/button-variants";
import { DropdownMenuItem } from "@/components/ui/dropdown-menu";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

type TColor = {
  isBrightColor: boolean;
  name: string;
  value: string;
};

function ColorDropdownMenuItem({
  className,
  isBrightColor,
  isSelected,
  name,
  updateColor,
  value,
  ...props
}: {
  isBrightColor: boolean;
  isSelected: boolean;
  value: string;
  updateColor: (color: string) => void;
  name?: string;
} & DropdownMenuItemProps) {
  const content = (
    <DropdownMenuItem
      className={cn(
        buttonVariants({ size: "icon", variant: "outline" }),
        "my-1 flex size-6 items-center justify-center rounded-full border border-muted border-solid p-0 transition-all hover:scale-125",
        !isBrightColor && "border-transparent text-white",
        className,
      )}
      style={{ backgroundColor: value }}
      onSelect={(e) => {
        e.preventDefault();
        updateColor(value);
      }}
      {...props}
    >
      {isSelected ? <CheckIcon className="!size-3" strokeWidth={3} /> : null}
    </DropdownMenuItem>
  );

  return name ? (
    <Tooltip>
      <TooltipTrigger>{content}</TooltipTrigger>
      <TooltipContent className="mb-1 capitalize">{name}</TooltipContent>
    </Tooltip>
  ) : (
    content
  );
}

export function ColorDropdownMenuItems({
  className,
  color,
  colors,
  updateColor,
  ...props
}: {
  colors: TColor[];
  updateColor: (color: string) => void;
  color?: string;
} & React.ComponentProps<"div">) {
  const selected = color?.toLowerCase();
  return (
    <div
      className={cn(
        "grid grid-cols-[repeat(10,1fr)] place-items-center gap-x-1",
        className,
      )}
      {...props}
    >
      <TooltipProvider>
        {colors.map(({ isBrightColor, name, value }) => (
          <ColorDropdownMenuItem
            key={name ?? value}
            name={name}
            value={value}
            isBrightColor={isBrightColor}
            isSelected={!!selected && selected === value.toLowerCase()}
            updateColor={updateColor}
          />
        ))}
        {props.children}
      </TooltipProvider>
    </div>
  );
}

const RAW_COLORS: [string, string, boolean?][] = [
  ["black", "#000000"], ["dark grey 4", "#434343"], ["dark grey 3", "#666666"], ["dark grey 2", "#999999"], ["dark grey 1", "#B7B7B7"],
  ["grey", "#CCCCCC"], ["light grey 1", "#D9D9D9"], ["light grey 2", "#EFEFEF", true], ["light grey 3", "#F3F3F3", true], ["white", "#FFFFFF", true],
  ["red berry", "#980100"], ["red", "#FE0000"], ["orange", "#FE9900"], ["yellow", "#FEFF00", true], ["green", "#00FF00"],
  ["cyan", "#00FFFF"], ["cornflower blue", "#4B85E8"], ["blue", "#1300FF"], ["purple", "#9900FF"], ["magenta", "#FF00FF"],
  ["light red berry 3", "#E6B8AF"], ["light red 3", "#F4CCCC"], ["light orange 3", "#FCE4CD", true], ["light yellow 3", "#FFF2CC", true], ["light green 3", "#D9EAD3", true],
  ["light cyan 3", "#D0DFE3"], ["light cornflower blue 3", "#C9DAF8"], ["light blue 3", "#CFE1F3", true], ["light purple 3", "#D9D2E9", true], ["light magenta 3", "#EAD1DB", true],
  ["light red berry 2", "#DC7E6B"], ["light red 2", "#EA9999"], ["light orange 2", "#F9CB9C"], ["light yellow 2", "#FFE598", true], ["light green 2", "#B7D6A8"],
  ["light cyan 2", "#A1C4C9"], ["light cornflower blue 2", "#A4C2F4"], ["light blue 2", "#9FC5E8"], ["light purple 2", "#B5A7D5"], ["light magenta 2", "#D5A6BD"],
  ["light red berry 1", "#CC4125"], ["light red 1", "#E06666"], ["light orange 1", "#F6B26B"], ["light yellow 1", "#FFD966"], ["light green 1", "#93C47D"],
  ["light cyan 1", "#76A5AE"], ["light cornflower blue 1", "#6C9EEB"], ["light blue 1", "#6FA8DC"], ["light purple 1", "#8D7CC3"], ["light magenta 1", "#C27BA0"],
  ["dark red berry 1", "#A61B00"], ["dark red 1", "#CC0000"], ["dark orange 1", "#E59138"], ["dark yellow 1", "#F1C231"], ["dark green 1", "#6AA74F"],
  ["dark cyan 1", "#45818E"], ["dark cornflower blue 1", "#3B78D8"], ["dark blue 1", "#3E84C6"], ["dark purple 1", "#664EA6"], ["dark magenta 1", "#A64D78"],
  ["dark red berry 2", "#84200D"], ["dark red 2", "#990001"], ["dark orange 2", "#B45F05"], ["dark yellow 2", "#BF9002"], ["dark green 2", "#38761D"],
  ["dark cyan 2", "#124F5C"], ["dark cornflower blue 2", "#1155CB"], ["dark blue 2", "#0C5394"], ["dark purple 2", "#351C75"], ["dark magenta 2", "#741B47"],
  ["dark red berry 3", "#5B0F00"], ["dark red 3", "#660000"], ["dark orange 3", "#783F04"], ["dark yellow 3", "#7E6000"], ["dark green 3", "#274E12"],
  ["dark cyan 3", "#0D343D"], ["dark cornflower blue 3", "#1B4487"], ["dark blue 3", "#083763"], ["dark purple 3", "#1F124D"], ["dark magenta 3", "#4C1130"],
];

export const DEFAULT_COLORS: TColor[] = RAW_COLORS.map(([name, value, isBrightColor = false]) => ({
  name,
  value,
  isBrightColor,
}));
