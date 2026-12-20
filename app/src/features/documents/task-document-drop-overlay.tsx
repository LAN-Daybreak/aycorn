import { UploadIcon } from "lucide-react";
import { cn } from "@/lib/utils";

/** Overlay shown while files are dragged over a task (see `useTaskDocumentDrop`). */
export function TaskDocumentDropOverlay({ className }: { className?: string }) {
  return (
    <div
      aria-hidden="true"
      className={cn(
        "pointer-events-none absolute inset-0 z-20 flex flex-col items-center justify-center gap-2 bg-background/80 backdrop-blur-xs",
        className,
      )}
    >
      <UploadIcon className="size-8 text-primary" />
      <p className="text-sm font-medium text-foreground">
        Drop .md or .pdf files to attach &amp; link as documents
      </p>
    </div>
  );
}
