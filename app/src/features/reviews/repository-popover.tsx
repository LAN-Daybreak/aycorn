import { useState, type FormEvent } from "react";
import {
  AlertCircle,
  Check,
  ChevronDown,
  FolderGit2,
  Loader2,
  LogOut,
  Plus,
  X,
} from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { Input } from "@/components/ui/input";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { cn } from "@/lib/utils";
import type { Source } from "@/features/reviews/review-queue";

export type RepoMeta = {
  source: Source;
  count: number;
  isLoading: boolean;
  isError: boolean;
};

export function RepositoryPopover({
  repos,
  selectedRepos,
  onToggleRepo,
  onClearSelection,
  onAddSource,
  onRemoveSource,
  addInput,
  onAddInputChange,
  addMessage,
  sessionLogin,
  onDisconnect,
}: {
  repos: RepoMeta[];
  selectedRepos: string[];
  onToggleRepo: (repo: string) => void;
  onClearSelection: () => void;
  onAddSource: (e: FormEvent) => void;
  onRemoveSource: (source: Source) => void;
  addInput: string;
  onAddInputChange: (value: string) => void;
  addMessage: string;
  sessionLogin: string;
  onDisconnect: () => void;
}) {
  const [open, setOpen] = useState(false);
  const selectedSet = new Set(selectedRepos);
  const totalCount = repos.reduce((sum, r) => sum + r.count, 0);
  const isFiltered = selectedRepos.length > 0;
  const sortedRepos = [...repos].sort(
    (a, b) =>
      b.count - a.count || a.source.repo.localeCompare(b.source.repo),
  );

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          size="sm"
          variant={isFiltered ? "secondary" : "outline"}
          className="h-8 gap-1.5 text-xs"
          aria-label="Filter or manage repositories"
        >
          <FolderGit2 className="size-3.5 text-muted-foreground" />
          <span>Repositories</span>
          <span className="text-muted-foreground tabular-nums">
            {isFiltered
              ? `${selectedRepos.length}/${repos.length}`
              : repos.length}
          </span>
          <ChevronDown className="size-3.5 text-muted-foreground" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-80 p-0">
        <Command>
          <CommandInput placeholder="Search repositories…" />
          <CommandList className="max-h-60">
            <CommandEmpty>No matching repositories.</CommandEmpty>
            <CommandGroup>
              <CommandItem
                value="__all__ All repositories"
                onSelect={() => onClearSelection()}
                className="flex items-center justify-between gap-2"
              >
                <span className="flex items-center gap-2 font-medium">
                  <Check
                    className={cn(
                      "size-3.5",
                      !isFiltered ? "opacity-100" : "opacity-0",
                    )}
                  />
                  All repositories
                </span>
                <span className="text-xs text-muted-foreground tabular-nums">
                  {totalCount}
                </span>
              </CommandItem>
              {sortedRepos.map(({ source, count, isLoading, isError }) => {
                const selected = selectedSet.has(source.repo);
                return (
                  <CommandItem
                    key={source.repo}
                    value={source.repo}
                    onSelect={() => onToggleRepo(source.repo)}
                    className="group/repo flex items-center gap-2 pr-1"
                  >
                    <Check
                      className={cn(
                        "size-3.5 shrink-0",
                        selected ? "opacity-100" : "opacity-0",
                      )}
                    />
                    <span className="min-w-0 flex-1 truncate font-mono text-xs">
                      {source.repo}
                    </span>
                    <span className="inline-flex shrink-0 items-center gap-1 text-xs text-muted-foreground tabular-nums">
                      {isLoading && (
                        <Loader2
                          className="size-3 animate-spin"
                          aria-label="Loading"
                        />
                      )}
                      {isError && (
                        <AlertCircle
                          className="size-3 text-destructive"
                          aria-label="Refresh failed"
                        />
                      )}
                      {count}
                    </span>
                    <button
                      type="button"
                      className="inline-flex size-6 shrink-0 items-center justify-center rounded-sm text-muted-foreground opacity-70 hover:bg-accent hover:text-foreground hover:opacity-100 focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ring"
                      aria-label={`Remove ${source.repo}`}
                      onPointerDown={(e) => e.stopPropagation()}
                      onClick={(e) => {
                        e.stopPropagation();
                        onRemoveSource(source);
                      }}
                    >
                      <X className="size-3.5" />
                    </button>
                  </CommandItem>
                );
              })}
            </CommandGroup>
          </CommandList>
        </Command>
        <div className="space-y-2 border-t border-border p-2.5">
          <form onSubmit={onAddSource} className="flex gap-1.5">
            <Input
              aria-label="Repository or pull request URL"
              placeholder="owner/repo or PR URL"
              className="h-8 text-xs"
              value={addInput}
              onChange={(e) => onAddInputChange(e.target.value)}
            />
            <Button size="sm" className="h-8 shrink-0 px-2.5 text-xs" disabled={!addInput.trim()}>
              <Plus className="size-3.5" />
              Add
            </Button>
          </form>
          {addMessage && (
            <p role="alert" className="text-xs text-destructive">
              {addMessage}
            </p>
          )}
        </div>
        <div className="flex items-center justify-between gap-2 border-t border-border bg-muted/30 px-2.5 py-2 text-xs text-muted-foreground">
          <span className="min-w-0 truncate">Read-only · @{sessionLogin}</span>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            className="h-6 gap-1 px-2 text-xs text-muted-foreground hover:text-foreground"
            onClick={() => {
              setOpen(false);
              onDisconnect();
            }}
          >
            <LogOut className="size-3" />
            Disconnect
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  );
}
