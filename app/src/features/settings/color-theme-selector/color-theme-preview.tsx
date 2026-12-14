import type { ColorThemeId } from "@/features/theme/theme-registry";

type Props = {
  themeId: ColorThemeId;
};

export function ColorThemePreview({ themeId }: Props) {
  return (
    <div
      data-theme-preview={themeId}
      className="relative flex h-24 w-full overflow-hidden rounded-md border border-border bg-sidebar text-foreground"
    >
      {/* Mini sidebar */}
      <div className="flex w-[26%] shrink-0 flex-col gap-1.5 border-r border-sidebar-border bg-sidebar p-2">
        <div className="flex items-center gap-1">
          <span className="size-2 rounded-full bg-brand" />
          <span className="h-1.5 w-8 rounded-full bg-sidebar-foreground/60" />
        </div>
        <div className="mt-1 h-2 w-full rounded-sm bg-sidebar-accent" />
        <div className="h-1.5 w-4/5 rounded-full bg-sidebar-foreground/25" />
        <div className="h-1.5 w-3/5 rounded-full bg-sidebar-foreground/20" />
      </div>

      {/* Mini main canvas */}
      <div className="flex flex-1 flex-col gap-1.5 bg-background p-2">
        <div className="flex items-center justify-between gap-2">
          <span className="font-heading text-[11px] font-semibold leading-none tracking-tight text-foreground">
            Documents
          </span>
          <span className="inline-flex h-3.5 items-center rounded-sm bg-primary px-1.5 text-[7px] font-medium text-primary-foreground">
            + New
          </span>
        </div>

        {/* Mini document list card */}
        <div className="flex flex-1 flex-col justify-center gap-1 rounded-sm border border-border bg-card px-2 py-1.5">
          <div className="flex items-center justify-between gap-2">
            <span className="h-1.5 w-16 rounded-full bg-card-foreground/70" />
            <span className="h-1.5 w-5 rounded-full bg-muted-foreground/35" />
          </div>
          <div className="flex items-center gap-1">
            <span className="h-1.5 w-6 rounded-full bg-brand/70" />
            <span className="h-1.5 w-10 rounded-full bg-muted-foreground/30" />
          </div>
          <div className="mt-0.5 flex items-center justify-between gap-2 border-t border-border pt-1">
            <span className="h-1.5 w-12 rounded-full bg-card-foreground/50" />
            <span className="h-1.5 w-4 rounded-full bg-success/75" />
          </div>
        </div>
      </div>
    </div>
  );
}
