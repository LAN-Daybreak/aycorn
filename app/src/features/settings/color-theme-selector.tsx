import { Check } from "lucide-react";
import { useAuthMeQuery } from "@/features/auth/queries/useAuthQuery";
import { ColorThemePreview } from "@/features/settings/color-theme-selector/color-theme-preview";
import { useUserThemeMutation } from "@/features/theme/queries/useUserThemeMutation";
import {
  COLOR_THEMES,
  type ColorThemeId,
  normalizeColorTheme,
} from "@/features/theme/theme-registry";
import { cn } from "@/lib/utils";

export function ColorThemeSelector() {
  const { data: user } = useAuthMeQuery();
  const updateTheme = useUserThemeMutation();

  const currentTheme = normalizeColorTheme(user?.theme);
  const pendingTheme = updateTheme.isPending ? updateTheme.variables : null;

  const handleSelect = (themeId: ColorThemeId) => {
    if (themeId === currentTheme || updateTheme.isPending) {
      return;
    }
    updateTheme.mutate(themeId);
  };

  return (
    <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
      {COLOR_THEMES.map((theme) => {
        const selected = currentTheme === theme.id;
        const saving = pendingTheme === theme.id;

        return (
          <button
            key={theme.id}
            type="button"
            onClick={() => handleSelect(theme.id)}
            aria-pressed={selected}
            aria-busy={saving}
            className={cn(
              "relative flex flex-col items-start gap-3 rounded-lg border bg-card p-4 text-left transition-colors hover:bg-accent/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              selected
                ? "border-primary ring-2 ring-primary/30"
                : "border-border",
            )}
          >
            <ColorThemePreview themeId={theme.id} />

            <div className="flex w-full items-start justify-between gap-2">
              <div className="flex flex-col gap-1">
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="text-sm font-medium text-card-foreground">
                    {theme.name}
                  </span>
                  <span className="rounded bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
                    {theme.typography}
                  </span>
                </div>
                <span className="text-xs text-muted-foreground">
                  {theme.description}
                </span>
              </div>
              {selected && (
                <Check className="mt-0.5 size-4 shrink-0 text-primary" />
              )}
            </div>
          </button>
        );
      })}
    </div>
  );
}
