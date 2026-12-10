import { User } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

type Props = {
  assignees: string[];
  className?: string;
};

export function AssigneePills({ assignees, className }: Props) {
  if (assignees.length === 0) {
    return (
      <Badge
        variant="outline"
        className={cn("bg-background text-muted-foreground max-w-full", className)}
      >
        <User className="size-3 shrink-0" />
        <span className="truncate">Not Assigned</span>
      </Badge>
    );
  }

  const [first, ...rest] = assignees;
  const tooltipText = assignees.join(", ");

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          className={cn(
            "inline-flex items-center gap-1 min-w-0 max-w-full",
            className,
          )}
        >
          <Badge variant="secondary" className="min-w-0 max-w-full">
            <User className="size-3 shrink-0" />
            <span className="truncate">{first}</span>
          </Badge>
          {rest.length > 0 && (
            <Badge variant="secondary" className="shrink-0 px-1.5 tabular-nums">
              +{rest.length}
            </Badge>
          )}
        </span>
      </TooltipTrigger>
      <TooltipContent className="max-w-64">{tooltipText}</TooltipContent>
    </Tooltip>
  );
}
