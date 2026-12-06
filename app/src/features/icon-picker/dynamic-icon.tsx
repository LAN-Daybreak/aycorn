import {
  createElement,
  useEffect,
  useState,
  type ComponentType,
} from "react";
import type { LucideProps } from "lucide-react";
import {
  getLoadedIconCache,
  loadIcons,
  type IconCache,
} from "@/features/icon-picker/icon-loader";

export type IconName = string;

type DynamicIconProps = LucideProps & {
  name: IconName;
  fallback?: ComponentType;
};

export function DynamicIcon({
  name,
  fallback: Fallback,
  ...props
}: DynamicIconProps) {
  const [cache, setCache] = useState<IconCache | null>(getLoadedIconCache);

  useEffect(() => {
    if (cache) return;
    let cancelled = false;
    loadIcons().then((loaded) => {
      if (!cancelled) setCache(loaded);
    });
    return () => {
      cancelled = true;
    };
  }, [cache]);

  const Icon = cache?.lookup.get(name);
  if (!Icon) {
    return Fallback ? createElement(Fallback) : null;
  }

  return createElement(Icon, props);
}
