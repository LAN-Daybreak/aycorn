import { ChevronDown, GitCompare } from "lucide-react";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import type { StackSummary } from "@/features/reviews/review-queue";
import { toneDot, toneText } from "@/features/reviews/review-row/tone-classes";

export function StackTrigger({
  number,
  stack,
  open,
  controls,
  onToggle,
}: {
  number: number;
  stack: StackSummary;
  open: boolean;
  controls?: string;
  onToggle: () => void;
}) {
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <button
          type="button"
          aria-expanded={open}
          aria-controls={controls}
          aria-label={`${stack.ready}/${stack.total} ready in stack for PR #${number}`}
          onClick={onToggle}
          className={cn(
            "-my-0.5 -mr-1.5 inline-flex shrink-0 items-center gap-1 rounded-md px-1.5 py-0.5 text-xs leading-5 font-semibold whitespace-nowrap tabular-nums hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
            toneText[stack.tone],
          )}
        >
          <GitCompare className="size-3" />
          {stack.ready}/{stack.total}
          <ChevronDown
            className={cn(
              "size-3 transition-transform motion-reduce:transition-none",
              open && "rotate-180",
            )}
          />
        </button>
      </TooltipTrigger>
      <TooltipContent side="bottom" align="end">
        <span className="flex items-center gap-2.5 whitespace-nowrap">
          {stack.breakdown.map(({ label, tone, count }) => (
            <span key={label} className="inline-flex items-center gap-1">
              <span
                aria-hidden="true"
                className={cn("size-1.5 rounded-full", toneDot[tone])}
              />
              {count} {label}
            </span>
          ))}
        </span>
      </TooltipContent>
    </Tooltip>
  );
}
