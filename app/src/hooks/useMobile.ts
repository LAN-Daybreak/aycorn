import { useSyncExternalStore } from "react";

const mobile = globalThis.matchMedia?.("(width < 768px)");

const subscribe = (onChange: () => void) => {
  mobile?.addEventListener("change", onChange);
  return () => mobile?.removeEventListener("change", onChange);
};

const getSnapshot = () => mobile?.matches ?? false;

export function useIsMobile() {
  return useSyncExternalStore(subscribe, getSnapshot, () => false);
}
