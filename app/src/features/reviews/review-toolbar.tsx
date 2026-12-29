import type { FormEvent, RefObject } from "react";
import { Check, ChevronDown, RefreshCw, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Input } from "@/components/ui/input";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import {
  MORE_GROUPS,
  PRIMARY_GROUPS,
  type Group,
  type Source,
} from "@/features/reviews/review-queue";
import {
  RepositoryPopover,
  type RepoMeta,
} from "@/features/reviews/repository-popover";

export function ReviewToolbar({
  group,
  onGroupChange,
  groupCounts,
  search,
  onSearchChange,
  searchInputRef,
  refreshing,
  onRefresh,
  repos,
  selectedRepos,
  onToggleRepo,
  onClearRepoSelection,
  onAddSource,
  onRemoveSource,
  addInput,
  onAddInputChange,
  addMessage,
  sessionLogin,
  onDisconnect,
}: {
  group: Group;
  onGroupChange: (group: Group) => void;
  groupCounts: Record<Group, number>;
  search: string;
  onSearchChange: (value: string) => void;
  searchInputRef: RefObject<HTMLInputElement | null>;
  refreshing: boolean;
  onRefresh: () => void;
  repos: RepoMeta[];
  selectedRepos: string[];
  onToggleRepo: (repo: string) => void;
  onClearRepoSelection: () => void;
  onAddSource: (e: FormEvent) => void;
  onRemoveSource: (source: Source) => void;
  addInput: string;
  onAddInputChange: (value: string) => void;
  addMessage: string;
  sessionLogin: string;
  onDisconnect: () => void;
}) {
  const activeMoreGroup = (MORE_GROUPS as readonly string[]).includes(group)
    ? group
    : null;

  return (
    <div className="flex flex-wrap items-center gap-2">
      <div
        className="inline-flex items-center rounded-lg border border-border bg-muted/40 p-0.5"
        role="group"
        aria-label="Filter pull requests"
      >
        {PRIMARY_GROUPS.map((name) => {
          const active = group === name;
          return (
            <Button
              key={name}
              type="button"
              size="sm"
              variant="ghost"
              aria-pressed={active}
              className={cn(
                "h-7 gap-1.5 rounded-md px-2.5 text-xs font-medium",
                active
                  ? "bg-background text-foreground shadow-xs hover:bg-background"
                  : "text-muted-foreground hover:text-foreground",
              )}
              onClick={() => onGroupChange(name)}
            >
              {name}
              <span className="text-muted-foreground tabular-nums">
                {groupCounts[name]}
              </span>
            </Button>
          );
        })}
      </div>

      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            type="button"
            size="sm"
            variant={activeMoreGroup ? "secondary" : "outline"}
            className="h-8 gap-1.5 text-xs"
            aria-label="More pull request filters"
          >
            <span>{activeMoreGroup ?? "More"}</span>
            {activeMoreGroup && (
              <span className="text-muted-foreground tabular-nums">
                {groupCounts[activeMoreGroup]}
              </span>
            )}
            <ChevronDown className="size-3.5 text-muted-foreground" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-48">
          {MORE_GROUPS.map((name) => (
            <DropdownMenuItem
              key={name}
              onSelect={() => onGroupChange(name)}
              className="flex items-center justify-between gap-2 text-xs"
            >
              <span className="flex items-center gap-2">
                <Check
                  className={cn(
                    "size-3.5",
                    group === name ? "opacity-100" : "opacity-0",
                  )}
                />
                {name}
              </span>
              <span className="text-muted-foreground tabular-nums">
                {groupCounts[name]}
              </span>
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      </DropdownMenu>

      <div className="relative min-w-44 flex-1">
        <Search className="pointer-events-none absolute top-2 left-2.5 size-4 text-muted-foreground" />
        <Input
          ref={searchInputRef}
          type="search"
          className="h-8 pl-8 text-xs"
          value={search}
          onChange={(e) => onSearchChange(e.target.value)}
          placeholder="Find a PR, branch, or author…"
          aria-label="Search pull requests"
        />
      </div>

      <div className="flex items-center gap-1.5">
        <RepositoryPopover
          repos={repos}
          selectedRepos={selectedRepos}
          onToggleRepo={onToggleRepo}
          onClearSelection={onClearRepoSelection}
          onAddSource={onAddSource}
          onRemoveSource={onRemoveSource}
          addInput={addInput}
          onAddInputChange={onAddInputChange}
          addMessage={addMessage}
          sessionLogin={sessionLogin}
          onDisconnect={onDisconnect}
        />

        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              type="button"
              size="icon-sm"
              variant="outline"
              className="size-8"
              disabled={!repos.length || refreshing}
              onClick={onRefresh}
              aria-label={refreshing ? "Refreshing reviews" : "Refresh reviews"}
            >
              <RefreshCw className={cn("size-3.5", refreshing && "animate-spin")} />
            </Button>
          </TooltipTrigger>
          <TooltipContent>
            {refreshing ? "Refreshing…" : "Refresh reviews"}
          </TooltipContent>
        </Tooltip>
      </div>
    </div>
  );
}
