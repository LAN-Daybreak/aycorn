import { toast } from "sonner";
import { isUnauthorizedError } from "@/features/auth/auth-session";

/**
 * Toasts a failed action's server message (or `fallback`). 401s are skipped:
 * the auth session handler already redirects to login.
 */
export const showErrorToast = (err: unknown, fallback: string) => {
  if (isUnauthorizedError(err)) return;
  const message = err instanceof Error && err.message ? err.message : fallback;
  toast.error(message);
};
