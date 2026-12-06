import type { LucideIcon } from "lucide-react";
import {
  iconAliases,
  iconNames,
  loadLucideIcons,
} from "virtual:lucide-icons";

export type IconCache = {
  names: string[];
  map: Map<string, LucideIcon>;
  lookup: Map<string, LucideIcon>;
};

// `iconNames` is the authoritative kebab list (also what `stage.Icon` stores).
// Lucide's icons index is keyed PascalCase. Lucide derives those PascalCase
// names from kebab via toPascalCase, so kebab→Pascal is the lossless direction
// (Pascal→kebab is not — e.g. `AArrowDown` → "aarrow-down", whereas the real
// name is "a-arrow-down").
const toPascalCase = (s: string) =>
  s
    .split(/[-_\s]+/)
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join("");

let cachePromise: Promise<IconCache> | null = null;
let resolvedCache: IconCache | null = null;

export const getLoadedIconCache = (): IconCache | null => resolvedCache;

export const loadIcons = (): Promise<IconCache> => {
  if (!cachePromise) {
    cachePromise = loadLucideIcons().then((icons) => {
      const map = new Map<string, LucideIcon>();
      const lookup = new Map<string, LucideIcon>();
      for (const name of iconNames) {
        const Component = icons[toPascalCase(name)];
        if (Component) {
          map.set(name, Component);
          lookup.set(name, Component);
        }
      }
      for (const [alias, target] of Object.entries(iconAliases)) {
        const Component = map.get(target);
        if (Component) lookup.set(alias, Component);
      }
      const names = [...map.keys()].sort();
      resolvedCache = { names, map, lookup };
      return resolvedCache;
    });
  }
  return cachePromise;
};
