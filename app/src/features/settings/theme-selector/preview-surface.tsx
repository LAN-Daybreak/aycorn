import { useAuthMeQuery } from "@/features/auth/queries/useAuthQuery";
import { normalizeColorTheme } from "@/features/theme/theme-registry";
import { cn } from "@/lib/utils";

type Props = {
  mode: "light" | "dark";
};

export function PreviewSurface({ mode }: Props) {
  const { data: user } = useAuthMeQuery();
  const activeTheme = normalizeColorTheme(user?.theme);

  return (
    <div
      data-theme-preview={activeTheme}
      className={cn(
        mode,
        "flex h-full w-full overflow-hidden bg-sidebar text-foreground",
      )}
    >
      <div className="flex w-1/4 shrink-0 flex-col gap-1.5 border-r border-sidebar-border bg-sidebar p-2">
        <div className="h-1.5 w-3/4 rounded-full bg-sidebar-foreground/30" />
        <div className="h-1.5 w-full rounded-full bg-sidebar-accent" />
        <div className="h-1.5 w-2/3 rounded-full bg-sidebar-foreground/15" />
      </div>
      <div className="flex flex-1 flex-col gap-1.5 bg-background p-2">
        <div className="h-1.5 w-10 rounded-full bg-foreground/70" />
        <div className="h-1.5 w-14 rounded-full bg-muted-foreground/35" />
        <div className="mt-auto h-3 w-10 rounded-sm bg-primary" />
      </div>
    </div>
  );
}
