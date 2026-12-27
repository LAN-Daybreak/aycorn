import { cva } from "class-variance-authority";

export const blockSelectionVariants = cva(
  "pointer-events-none absolute inset-0 z-1 bg-primary/15 ring-1 ring-inset ring-primary rounded-xs transition-opacity",
  {
    defaultVariants: {
      active: true,
    },
    variants: {
      active: {
        false: "opacity-0",
        true: "opacity-100",
      },
    },
  },
);
