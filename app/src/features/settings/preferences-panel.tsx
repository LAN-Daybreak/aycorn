import { Download } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import { ColorThemeSelector } from "@/features/settings/color-theme-selector";
import { ThemeSelector } from "@/features/settings/theme-selector";

export function PreferencesPanel() {
  return (
    <div className="flex flex-col gap-8 pb-8">
      <section className="flex flex-col gap-3">
        <div className="flex flex-col gap-1">
          <h2 className="font-medium">Appearance</h2>
          <p className="text-sm text-muted-foreground">
            Choose light or dark mode, or follow your operating system setting.
          </p>
        </div>
        <ThemeSelector />
      </section>

      <Separator />

      <section className="flex flex-col gap-3">
        <div className="flex flex-col gap-1">
          <h2 className="font-medium">Color Theme</h2>
          <p className="text-sm text-muted-foreground">
            Personalize your workspace palette and typography. Saved to your
            account.
          </p>
        </div>
        <ColorThemeSelector />
      </section>

      <Separator />

      <section className="flex flex-col gap-3">
        <div className="flex flex-col gap-1">
          <h2 className="font-medium">Backup</h2>
          <p className="text-sm text-muted-foreground">
            Download a consistent SQLite snapshot of your database. Active
            sessions and API or OAuth tokens are removed before download.
          </p>
        </div>
        <div className="flex flex-col gap-3 rounded-lg border border-border bg-card p-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="flex flex-col gap-0.5">
            <span className="text-sm font-medium text-card-foreground">
              Database snapshot
            </span>
            <span className="text-xs text-muted-foreground">
              Includes your projects, tasks, and user accounts. Restore anytime
              with{" "}
              <code className="rounded bg-muted px-1 py-0.5 font-mono text-foreground">
                aycorn restore
              </code>
              .
            </span>
          </div>
          <Button asChild variant="outline" className="self-start sm:self-center">
            <a href="/api/backup" download>
              <Download className="size-4" />
              Download backup
            </a>
          </Button>
        </div>
      </section>
    </div>
  );
}
