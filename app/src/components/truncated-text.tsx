import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

/**
 * Single-line truncated text with a tooltip carrying the full value. Shows
 * `fallback` (without a tooltip) when `text` is empty.
 */
export function TruncatedText({
  text,
  fallback = "",
  className,
}: {
  text: string;
  fallback?: string;
  className?: string;
}) {
  const label = (
    <span className={cn("min-w-0 truncate", className)}>{text || fallback}</span>
  );
  if (!text) return label;
  return (
    <Tooltip>
      <TooltipTrigger asChild>{label}</TooltipTrigger>
      <TooltipContent className="max-w-xs break-words">{text}</TooltipContent>
    </Tooltip>
  );
}
