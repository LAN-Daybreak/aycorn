import "@/styles/themes/kiln.css";
import "@/styles/themes/lamplight-atelier.css";
import "@/styles/themes/mulberry-paper.css";
import "@/styles/themes/lumen-slate.css";

export const DEFAULT_COLOR_THEME = "default" as const;

export const COLOR_THEMES = [
  {
    id: "default",
    name: "Classic Aycorn",
    description: "The original crisp slate canvas with emerald accents.",
    typography: "Geist",
  },
  {
    id: "kiln",
    name: "Kiln",
    description: "Warm ivory and charcoal surfaces with burnt sienna and apricot accents.",
    typography: "Geist",
  },
  {
    id: "lamplight-atelier",
    name: "Lamplight Atelier",
    description: "Warm vellum and espresso surfaces with cognac, brass, and editorial serif headings.",
    typography: "Geist + Newsreader",
  },
  {
    id: "mulberry-paper",
    name: "Mulberry Paper",
    description: "Quiet warm paper and graphite paired with a single mulberry and heather accent.",
    typography: "Geist",
  },
  {
    id: "lumen-slate",
    name: "Lumen Slate",
    description: "Smoked obsidian and gallery alabaster with cobalt-indigo accents and hairline borders.",
    typography: "Plus Jakarta Sans",
  },
] as const;

export type ColorThemeDefinition = (typeof COLOR_THEMES)[number];
export type ColorThemeId = ColorThemeDefinition["id"];

// Prefixed with `aycorn.` so `clearAycornLocalStorage()` automatically resets it on sign-out.
const COLOR_THEME_STORAGE_KEY = "aycorn.theme";

const VALID_THEME_IDS = new Set<string>(COLOR_THEMES.map((t) => t.id));

export const isColorThemeId = (value: unknown): value is ColorThemeId =>
  typeof value === "string" && VALID_THEME_IDS.has(value);

export const normalizeColorTheme = (value: unknown): ColorThemeId => {
  if (typeof value !== "string") {
    return DEFAULT_COLOR_THEME;
  }
  const normalized = value.trim().toLowerCase();
  return isColorThemeId(normalized) ? normalized : DEFAULT_COLOR_THEME;
};

export const applyColorTheme = (theme: ColorThemeId): void => {
  if (typeof document === "undefined") {
    return;
  }
  if (theme === DEFAULT_COLOR_THEME) {
    document.documentElement.removeAttribute("data-theme");
  } else {
    document.documentElement.setAttribute("data-theme", theme);
  }
};

export const cacheColorTheme = (theme: ColorThemeId): void => {
  try {
    window.localStorage.setItem(COLOR_THEME_STORAGE_KEY, theme);
  } catch {
    // Ignore storage errors in restricted browsing contexts.
  }
};

export const applyCachedColorTheme = (): void => {
  try {
    const cached = window.localStorage.getItem(COLOR_THEME_STORAGE_KEY);
    if (cached) {
      applyColorTheme(normalizeColorTheme(cached));
    }
  } catch {
    // Ignore storage errors in restricted browsing contexts.
  }
};

export const syncUserColorTheme = (rawTheme: string | null | undefined): void => {
  const theme = normalizeColorTheme(rawTheme);
  applyColorTheme(theme);
  if (rawTheme) {
    cacheColorTheme(theme);
  }
};
