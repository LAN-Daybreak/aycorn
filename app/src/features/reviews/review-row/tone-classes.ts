import type { ReviewTone } from "@/features/reviews/review-status";

export const toneText: Record<ReviewTone, string> = {
  ready: "text-emerald-700 dark:text-emerald-400",
  attention: "text-amber-700 dark:text-amber-400",
  blocked: "text-destructive",
  muted: "text-muted-foreground",
};

// Mid-tones that stay legible on the inverted tooltip surface in both modes.
export const toneDot: Record<ReviewTone, string> = {
  ready: "bg-emerald-500",
  attention: "bg-amber-500",
  blocked: "bg-red-500",
  muted: "bg-current opacity-50",
};
