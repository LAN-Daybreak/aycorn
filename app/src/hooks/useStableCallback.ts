import { useCallback, useLayoutEffect, useRef } from "react";

/**
 * Stable-identity wrapper that always runs the latest `fn`, for handlers
 * placed in context values that should not change on every render. Call it
 * from events, never during render.
 */
export function useStableCallback<Args extends unknown[], Result>(
  fn: (...args: Args) => Result,
): (...args: Args) => Result {
  const fnRef = useRef(fn);
  useLayoutEffect(() => {
    fnRef.current = fn;
  });
  return useCallback((...args: Args) => fnRef.current(...args), []);
}
