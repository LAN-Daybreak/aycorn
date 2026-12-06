/// <reference types="vite/client" />

declare module "virtual:lucide-icons" {
  import type { LucideIcon } from "lucide-react";
  export const iconNames: readonly string[];
  export const iconAliases: Readonly<Record<string, string>>;
  export const loadLucideIcons: () => Promise<Record<string, LucideIcon>>;
}

