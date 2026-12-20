import { useState } from "react";
import type { TImageElement } from "platejs";
import type { PlateElementProps } from "platejs/react";

import { useMediaState } from "@platejs/media/react";
import { ResizableProvider } from "@platejs/resizable";
import { ImageOffIcon, Trash2Icon } from "lucide-react";
import { PlateElement, usePath } from "platejs/react";

import { Button } from "@/components/ui/button";
import { MediaResizeHandle, Resizable } from "@/components/ui/resize-handle";
import { cn } from "@/lib/utils";

function ImageElementInner(props: PlateElementProps<TImageElement>) {
  const { editor, element } = props;
  const path = usePath();
  const { align = "left", focused, readOnly, selected } = useMediaState();
  const [failedUrl, setFailedUrl] = useState<string | null>(null);
  const loadError = failedUrl === element.url;

  const handleRemove = () => {
    editor.tf.removeNodes({ at: path });
    editor.tf.focus();
  };

  return (
    <PlateElement {...props} className="my-2.5">
      <figure
        className="group relative m-0 max-w-full select-none"
        contentEditable={false}
      >
        <Resizable
          align={align}
          options={{
            align,
            maxWidth: "100%",
            minWidth: 92,
            readOnly,
          }}
        >
          {!readOnly && (
            <MediaResizeHandle
              direction="left"
              className="hidden sm:flex"
            />
          )}

          <div className="relative max-w-full">
            {loadError ? (
              <div
                className={cn(
                  "flex items-center gap-2 rounded-sm border border-border bg-muted/50 px-3 py-6 text-sm text-muted-foreground",
                  focused &&
                    selected &&
                    "ring-2 ring-ring ring-offset-2 ring-offset-background",
                )}
              >
                <ImageOffIcon className="size-4 shrink-0" />
                <span>Image could not be loaded</span>
              </div>
            ) : (
              <img
                src={element.url}
                alt={typeof element.alt === "string" ? element.alt : ""}
                loading="lazy"
                referrerPolicy="no-referrer"
                draggable={false}
                onError={() => setFailedUrl(element.url)}
                className={cn(
                  "block h-auto max-w-full w-full rounded-sm border border-border/60 object-contain",
                  !readOnly && "cursor-pointer",
                  focused &&
                    selected &&
                    "ring-2 ring-ring ring-offset-2 ring-offset-background",
                )}
              />
            )}

            {!readOnly && (
              <Button
                type="button"
                variant="secondary"
                size="icon-sm"
                aria-label="Remove image"
                className={cn(
                  "absolute top-2 right-2 size-7 border border-border/80 bg-background/90 text-muted-foreground shadow-xs transition-opacity hover:text-destructive",
                  selected
                    ? "opacity-100"
                    : "opacity-0 group-hover:opacity-100 focus-visible:opacity-100 pointer-coarse:opacity-100",
                )}
                onMouseDown={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                }}
                onClick={(e) => {
                  e.stopPropagation();
                  handleRemove();
                }}
              >
                <Trash2Icon className="size-3.5" />
              </Button>
            )}
          </div>

          {!readOnly && (
            <MediaResizeHandle
              direction="right"
              className="hidden sm:flex"
            />
          )}
        </Resizable>
      </figure>
      {props.children}
    </PlateElement>
  );
}

export function ImageElement(props: PlateElementProps<TImageElement>) {
  return (
    <ResizableProvider>
      <ImageElementInner {...props} />
    </ResizableProvider>
  );
}
