import {
  ListTreeIcon,
  LocateFixedIcon,
  RotateCcwIcon,
  ZoomInIcon,
  ZoomOutIcon,
} from "lucide-react";
import { TruncatedText } from "@/components/truncated-text";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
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
import type {
  DocumentGraphNode,
  DocumentLinkType,
} from "@/features/documents/document-types";
import { cn } from "@/lib/utils";

const LINK_FILTER_OPTIONS: {
  id: "all" | DocumentLinkType;
  label: string;
}[] = [
  { id: "all", label: "All" },
  { id: "sequence", label: "Chains" },
  { id: "parent_child", label: "Hierarchy" },
  { id: "references", label: "References" },
  { id: "relates_to", label: "Related" },
];

export function DocumentGraphToolbar({
  activeLinkTypes,
  onToggleLinkType,
  nodes,
  selectedNodeId,
  onSelectNode,
  onZoomIn,
  onZoomOut,
  onFit,
  onResetLayout,
}: {
  activeLinkTypes: DocumentLinkType[];
  onToggleLinkType: (linkType: "all" | DocumentLinkType) => void;
  nodes: DocumentGraphNode[];
  selectedNodeId: number | null;
  onSelectNode: (nodeId: number) => void;
  onZoomIn: () => void;
  onZoomOut: () => void;
  onFit: () => void;
  onResetLayout: () => void;
}) {
  const isAll = activeLinkTypes.length === 0;

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 border-b bg-card/80 px-3 py-2">
      <div
        className="flex flex-wrap items-center gap-1"
        role="group"
        aria-label="Filter graph link types"
      >
        {LINK_FILTER_OPTIONS.map((opt) => {
          const active =
            opt.id === "all"
              ? isAll
              : activeLinkTypes.includes(opt.id as DocumentLinkType);
          return (
            <button
              key={opt.id}
              type="button"
              aria-pressed={active}
              onClick={() => onToggleLinkType(opt.id)}
              className={cn(
                "rounded-md border px-2 py-1 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                active
                  ? "border-primary bg-primary text-primary-foreground"
                  : "border-border bg-background text-muted-foreground hover:bg-accent hover:text-foreground",
              )}
            >
              {opt.label}
            </button>
          );
        })}
      </div>

      <div className="flex flex-wrap items-center gap-2">
        {/* Compact visual legend */}
        <div
          className="hidden items-center gap-3 text-[11px] text-muted-foreground lg:flex"
          aria-hidden="true"
        >
          <span className="inline-flex items-center gap-1">
            <span className="h-0.5 w-4 bg-primary" />
            Chain
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-0.5 w-4 bg-foreground/65" />
            Sub-doc
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-0 w-4 border-t border-dashed border-muted-foreground" />
            Reference
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-0.5 w-4 bg-muted-foreground/50" />
            Related
          </span>
        </div>

        {/* Keyboard-accessible node directory */}
        <Popover>
          <PopoverTrigger asChild>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-7 gap-1 px-2 text-xs"
              disabled={nodes.length === 0}
            >
              <ListTreeIcon className="size-3.5" />
              Nodes ({nodes.length})
            </Button>
          </PopoverTrigger>
          <PopoverContent className="w-72 p-0" align="end">
            <Command>
              <CommandInput placeholder="Jump to document node..." />
              <CommandList className="max-h-64">
                <CommandEmpty>No matching documents.</CommandEmpty>
                <CommandGroup heading="Graph nodes">
                  {nodes.map((node) => (
                    <CommandItem
                      key={node.id}
                      value={`${node.id} ${node.title}`}
                      onSelect={() => onSelectNode(node.id)}
                      className={cn(
                        "flex items-center justify-between gap-2",
                        selectedNodeId === node.id && "bg-accent",
                      )}
                    >
                      <TruncatedText
                        text={node.title}
                        fallback="Untitled Document"
                        className="flex-1 text-xs"
                      />
                      <span className="shrink-0 text-[11px] text-muted-foreground">
                        {node.inDegree + node.outDegree} links
                      </span>
                    </CommandItem>
                  ))}
                </CommandGroup>
              </CommandList>
            </Command>
          </PopoverContent>
        </Popover>

        <div className="flex items-center gap-0.5 rounded-md border bg-background p-0.5">
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                className="size-6"
                aria-label="Zoom in"
                onClick={onZoomIn}
              >
                <ZoomInIcon className="size-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Zoom in</TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                className="size-6"
                aria-label="Zoom out"
                onClick={onZoomOut}
              >
                <ZoomOutIcon className="size-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Zoom out</TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                className="size-6"
                aria-label="Fit graph to screen"
                onClick={onFit}
              >
                <LocateFixedIcon className="size-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Fit to screen</TooltipContent>
          </Tooltip>
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                className="size-6"
                aria-label="Reset layout"
                onClick={onResetLayout}
              >
                <RotateCcwIcon className="size-3.5" />
              </Button>
            </TooltipTrigger>
            <TooltipContent>Reset layout</TooltipContent>
          </Tooltip>
        </div>
      </div>
    </div>
  );
}
