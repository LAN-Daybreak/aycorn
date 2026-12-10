import * as React from "react";

import {
  type ResizeHandleProps,
  Resizable as ResizablePrimitive,
  ResizeHandle as ResizeHandlePrimitive,
} from "@platejs/resizable";
import { type VariantProps, cva } from "class-variance-authority";

import { cn } from "@/lib/utils";

const mediaResizeHandleVariants = cva(
  cn(
    "top-0 flex w-6 select-none flex-col justify-center",
    "after:flex after:h-16 after:w-[3px] after:rounded-[6px] after:bg-ring after:opacity-0 after:content-['_'] group-hover:after:opacity-100",
  ),
  {
    variants: {
      direction: {
        left: "-left-3 -ml-3 pl-3",
        right: "-right-3 -mr-3 items-end pr-3",
      },
    },
  },
);

const resizeHandleVariants = cva("absolute z-40", {
  variants: {
    direction: {
      bottom: "w-full cursor-row-resize",
      left: "h-full cursor-col-resize",
      right: "h-full cursor-col-resize",
      top: "w-full cursor-row-resize",
    },
  },
});

const resizableVariants = cva("max-w-full", {
  variants: {
    align: {
      center: "mx-auto",
      left: "mr-auto",
      right: "ml-auto",
    },
  },
});

export function MediaResizeHandle({
  className,
  direction,
  options,
  ...props
}: ResizeHandleProps & VariantProps<typeof mediaResizeHandleVariants>) {
  return (
    <ResizeHandlePrimitive
      className={cn(
        resizeHandleVariants({ direction }),
        mediaResizeHandleVariants({ direction }),
        className,
      )}
      options={{ direction: direction ?? "left", ...options }}
      {...props}
    />
  );
}

export function Resizable({
  align,
  className,
  ...props
}: React.ComponentProps<typeof ResizablePrimitive> &
  VariantProps<typeof resizableVariants>) {
  return (
    <ResizablePrimitive
      {...props}
      className={cn(resizableVariants({ align }), className)}
    />
  );
}
