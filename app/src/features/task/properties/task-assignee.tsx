import { useContext, useEffect, useMemo, useRef, useState } from "react";
import { Check, ChevronDown, Plus, User, X } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
} from "@/components/ui/popover";
import { TaskContext } from "@/contexts/task-context";
import { useAuthMeQuery } from "@/features/auth/queries/useAuthQuery";
import { useAssigneesQuery } from "@/features/task/queries/useAssigneesQuery";
import { cn } from "@/lib/utils";
import type { Task } from "@/types/types";

type Props = {
  onChange?: (task: Task) => void;
  value?: string[];
  onValueChange?: (value: string[]) => void;
  isMixed?: boolean;
  placeholder?: string;
};

type AssigneeOption = {
  key: string;
  value: string;
  isCurrentUser: boolean;
  isSelected: boolean;
  isCustom: boolean;
};

const CUSTOM_OPTION_KEY = "__custom__";
const NO_SELECTION_KEY = "__none__";
// While typing, the highlight follows the text (exact match, else the custom
// "Use …" option) instead of a fixed index, so Enter never commits a different
// person whose name merely contains what was typed.
const AUTO_ACTIVE_INDEX = -2;

const orderAssignees = (assignees: string[], currentUserKey: string): string[] => {
  if (currentUserKey === "") return assignees;
  const idx = assignees.findIndex(
    (name) => name.toLowerCase() === currentUserKey,
  );
  if (idx <= 0) return assignees;
  return [
    assignees[idx],
    ...assignees.slice(0, idx),
    ...assignees.slice(idx + 1),
  ];
};

const EMPTY_ASSIGNEES: string[] = [];

export function TaskAssignee({
  onChange = () => {},
  value,
  onValueChange,
  isMixed = false,
  placeholder = "Add assignees...",
}: Props) {
  const { state: task, setState: setTask } = useContext(TaskContext);
  const isControlled = onValueChange !== undefined;
  const selectedAssignees = isControlled
    ? (value ?? EMPTY_ASSIGNEES)
    : (task.Assignees ?? EMPTY_ASSIGNEES);

  const [query, setQuery] = useState("");
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(-1);
  const [prevTaskId, setPrevTaskId] = useState(task.ID);

  const anchorRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const popoverContentRef = useRef<HTMLDivElement>(null);
  // State (not a ref) so the effect below re-runs once the portalled list
  // actually mounts, which can be a commit after `open` flips.
  const [listEl, setListEl] = useState<HTMLDivElement | null>(null);
  // When the highlighted item unmounts (e.g. the custom "Use …" option after
  // it is picked), cmdk moves its own selection to the first item and only
  // re-reads a controlled `value` when that prop changes. Remounting Command
  // restores our highlight so the list never shows an item Enter won't pick.
  const [commandKey, setCommandKey] = useState(0);

  if (!isControlled && task.ID !== prevTaskId) {
    setPrevTaskId(task.ID);
    setQuery("");
    setActiveIndex(-1);
    setOpen(false);
  }

  const { data: assignees = [] } = useAssigneesQuery();
  const { data: me } = useAuthMeQuery();
  const currentUserKey = (me?.name ?? "").trim().toLowerCase();

  // Merge server-known assignees with any just-added custom selections so
  // custom entries immediately show up with checkmarks and never duplicate.
  const allKnownAssignees = useMemo(() => {
    const ordered = orderAssignees(assignees, currentUserKey);
    const seen = new Set(ordered.map((n) => n.toLowerCase()));
    const extras: string[] = [];
    for (const name of selectedAssignees) {
      const key = name.toLowerCase();
      if (!seen.has(key)) {
        seen.add(key);
        extras.push(name);
      }
    }
    return extras.length > 0 ? [...ordered, ...extras] : ordered;
  }, [assignees, currentUserKey, selectedAssignees]);

  const canonicalByLower = useMemo(() => {
    const map = new Map<string, string>();
    for (const name of allKnownAssignees) {
      map.set(name.toLowerCase(), name);
    }
    return map;
  }, [allKnownAssignees]);

  const selectedLowerSet = useMemo(
    () => new Set(selectedAssignees.map((n) => n.toLowerCase())),
    [selectedAssignees],
  );

  const trimmedQuery = query.trim();
  const filterQuery = trimmedQuery.toLowerCase();

  // An exact (case-insensitive) match is listed first so it is the natural
  // Enter target; the rest keep their order (signed-in user first).
  const matchedAssignees =
    filterQuery === ""
      ? allKnownAssignees
      : [
          ...allKnownAssignees.filter(
            (name) => name.toLowerCase() === filterQuery,
          ),
          ...allKnownAssignees.filter((name) => {
            const lower = name.toLowerCase();
            return lower !== filterQuery && lower.includes(filterQuery);
          }),
        ];

  const suggestionOptions: AssigneeOption[] = matchedAssignees.map((name) => {
    const lower = name.toLowerCase();
    return {
      key: `suggestion:${lower}`,
      value: name,
      isCurrentUser: currentUserKey !== "" && lower === currentUserKey,
      isSelected: selectedLowerSet.has(lower),
      isCustom: false,
    };
  });

  const hasExactMatch =
    filterQuery !== "" && canonicalByLower.has(filterQuery);

  const customOption: AssigneeOption | null =
    trimmedQuery !== "" && !hasExactMatch
      ? {
          key: CUSTOM_OPTION_KEY,
          value: trimmedQuery,
          isCurrentUser: false,
          isSelected: false,
          isCustom: true,
        }
      : null;

  const options: AssigneeOption[] = customOption
    ? [...suggestionOptions, customOption]
    : suggestionOptions;

  const autoActiveIndex = hasExactMatch
    ? 0
    : customOption
      ? options.length - 1
      : -1;

  const effectiveActiveIndex =
    activeIndex === AUTO_ACTIVE_INDEX
      ? autoActiveIndex
      : activeIndex >= 0 && activeIndex < options.length
        ? activeIndex
        : activeIndex >= options.length && options.length > 0
          ? 0
          : -1;

  const activeOptionKey =
    effectiveActiveIndex >= 0 ? options[effectiveActiveIndex].key : "";

  // cmdk owns the ids of its List and Items (it overwrites any `id` prop) and
  // only wires aria-activedescendant onto its own Command.Input, so mirror its
  // ids onto our external input. Items are looked up by our own
  // data-option-index rather than cmdk's aria-selected, which can lag a commit.
  useEffect(() => {
    const input = inputRef.current;
    if (!input) return;
    const activeItem =
      listEl && effectiveActiveIndex >= 0
        ? listEl.querySelector<HTMLElement>(
            `[data-option-index="${effectiveActiveIndex}"]`,
          )
        : null;

    if (listEl?.id) {
      input.setAttribute("aria-controls", listEl.id);
    } else {
      input.removeAttribute("aria-controls");
    }
    if (activeItem?.id) {
      input.setAttribute("aria-activedescendant", activeItem.id);
    } else {
      input.removeAttribute("aria-activedescendant");
    }
    activeItem?.scrollIntoView({ block: "nearest" });
  }, [listEl, effectiveActiveIndex, activeOptionKey]);

  const persist = (nextAssignees: string[]) => {
    if (isControlled) {
      onValueChange(nextAssignees);
      return;
    }
    const updated = { ...task, Assignees: nextAssignees };
    setTask(updated);
    onChange(updated);
  };

  const toggleAssignee = (rawName: string) => {
    const trimmed = rawName.trim();
    if (trimmed === "") return;
    const lower = trimmed.toLowerCase();
    const canonical = canonicalByLower.get(lower) ?? trimmed;
    const nextAssignees = selectedLowerSet.has(lower)
      ? selectedAssignees.filter((name) => name.toLowerCase() !== lower)
      : [...selectedAssignees, canonical];

    setQuery("");
    setActiveIndex(-1);
    persist(nextAssignees);
    inputRef.current?.focus();
  };

  const removeAssignee = (nameToRemove: string) => {
    const lower = nameToRemove.toLowerCase();
    const nextAssignees = selectedAssignees.filter(
      (name) => name.toLowerCase() !== lower,
    );
    persist(nextAssignees);
    inputRef.current?.focus();
  };

  const handleClearAll = () => {
    setQuery("");
    setActiveIndex(-1);
    persist([]);
    inputRef.current?.focus();
  };

  const handleInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const next = e.target.value;
    setQuery(next);
    setOpen(true);
    setActiveIndex(next.trim() !== "" ? AUTO_ACTIVE_INDEX : -1);
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    e.stopPropagation();
    if (e.nativeEvent.isComposing) return;

    switch (e.key) {
      case "ArrowDown": {
        e.preventDefault();
        if (!open) {
          setOpen(true);
          setActiveIndex(options.length > 0 ? 0 : -1);
          return;
        }
        if (options.length === 0) return;
        setActiveIndex(
          effectiveActiveIndex < 0 || effectiveActiveIndex >= options.length - 1
            ? 0
            : effectiveActiveIndex + 1,
        );
        return;
      }
      case "ArrowUp": {
        e.preventDefault();
        if (!open) {
          setOpen(true);
          setActiveIndex(options.length > 0 ? options.length - 1 : -1);
          return;
        }
        if (options.length === 0) return;
        setActiveIndex(
          effectiveActiveIndex <= 0
            ? options.length - 1
            : effectiveActiveIndex - 1,
        );
        return;
      }
      case "Enter": {
        e.preventDefault();
        if (open && effectiveActiveIndex >= 0) {
          toggleAssignee(options[effectiveActiveIndex].value);
        } else if (trimmedQuery !== "") {
          toggleAssignee(trimmedQuery);
        }
        return;
      }
      case "Backspace": {
        if (query === "" && selectedAssignees.length > 0) {
          e.preventDefault();
          persist(selectedAssignees.slice(0, -1));
        }
        return;
      }
      case "Escape": {
        if (open || query !== "") {
          e.preventDefault();
          e.nativeEvent.stopPropagation();
          setQuery("");
          setOpen(false);
          setActiveIndex(-1);
        }
        return;
      }
      case "Tab": {
        if (open) {
          setOpen(false);
          setActiveIndex(-1);
        }
        if (query !== "") {
          setQuery("");
        }
        return;
      }
    }
  };

  const handleBlur = (e: React.FocusEvent<HTMLInputElement>) => {
    const nextTarget = e.relatedTarget;
    if (
      nextTarget instanceof Node &&
      (popoverContentRef.current?.contains(nextTarget) ||
        anchorRef.current?.contains(nextTarget))
    ) {
      return;
    }
    setQuery("");
    setOpen(false);
    setActiveIndex(-1);
  };

  const handleToggleOpen = () => {
    inputRef.current?.focus();
    if (open) {
      setOpen(false);
      setActiveIndex(-1);
      return;
    }
    setOpen(true);
    setActiveIndex(-1);
  };

  // cmdk's Item attaches its own onPointerMove after our props (and disables it
  // via disablePointerSelection), so hover is tracked on the list instead.
  const handleListPointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    const item =
      e.target instanceof Element
        ? e.target.closest<HTMLElement>("[data-option-index]")
        : null;
    if (!item) return;
    setActiveIndex(Number(item.dataset.optionIndex));
  };

  const handleOpenChange = (nextOpen: boolean) => {
    setOpen(nextOpen);
    if (!nextOpen) {
      setQuery("");
      setActiveIndex(-1);
    }
  };

  const showClearButton = selectedAssignees.length > 0 || isMixed;

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <PopoverAnchor asChild>
        <InputGroup
          ref={anchorRef}
          className="h-auto min-h-9 items-center"
          onKeyDown={(e) => e.stopPropagation()}
          onClick={(e) => {
            if ((e.target as HTMLElement).closest("button")) return;
            inputRef.current?.focus();
            if (!open) {
              setOpen(true);
              setActiveIndex(-1);
            }
          }}
        >
          <InputGroupAddon className="self-start py-2">
            <User />
          </InputGroupAddon>
          <div className="flex flex-1 flex-wrap items-center gap-1 py-1 pl-1.5 min-w-0">
            {selectedAssignees.map((name) => (
              <Badge
                key={name.toLowerCase()}
                variant="secondary"
                className="gap-1 pr-1 max-w-full"
              >
                <span className="truncate max-w-36">{name}</span>
                <button
                  type="button"
                  aria-label={`Remove ${name}`}
                  className="rounded-full p-0.5 hover:bg-muted-foreground/20 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring cursor-pointer"
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={(e) => {
                    e.stopPropagation();
                    removeAssignee(name);
                  }}
                >
                  <X className="size-3" />
                </button>
              </Badge>
            ))}
            <InputGroupInput
              ref={inputRef}
              id={!isControlled ? "assignee" : undefined}
              role="combobox"
              aria-expanded={open}
              aria-autocomplete="list"
              aria-label={isControlled ? "Assignees" : undefined}
              autoComplete="off"
              value={query}
              placeholder={selectedAssignees.length === 0 ? placeholder : ""}
              className={cn(
                "h-7 min-w-20 flex-1 px-1 py-0 placeholder:text-muted-foreground",
                !isControlled && "text-sm",
              )}
              onClick={(e) => {
                e.stopPropagation();
                if (!open) {
                  setOpen(true);
                  setActiveIndex(-1);
                }
              }}
              onChange={handleInputChange}
              onKeyDown={handleKeyDown}
              onBlur={handleBlur}
            />
          </div>
          <InputGroupAddon align="inline-end" className="gap-1 self-start py-2">
            {showClearButton && (
              <button
                type="button"
                tabIndex={-1}
                aria-label="Clear assignees"
                className="rounded-full p-0.5 hover:bg-muted-foreground/20 cursor-pointer"
                onMouseDown={(e) => e.preventDefault()}
                onClick={(e) => {
                  e.stopPropagation();
                  handleClearAll();
                }}
              >
                <X className="size-3.5" />
              </button>
            )}
            <button
              type="button"
              tabIndex={-1}
              aria-label="Toggle assignee suggestions"
              className="rounded-full p-0.5 text-muted-foreground hover:bg-muted-foreground/20 cursor-pointer"
              onMouseDown={(e) => e.preventDefault()}
              onClick={(e) => {
                e.stopPropagation();
                handleToggleOpen();
              }}
            >
              <ChevronDown className="size-3.5" />
            </button>
          </InputGroupAddon>
        </InputGroup>
      </PopoverAnchor>
      <PopoverContent
        ref={popoverContentRef}
        align="start"
        className="w-(--radix-popover-trigger-width) min-w-56 p-0"
        onOpenAutoFocus={(e) => e.preventDefault()}
        onCloseAutoFocus={(e) => e.preventDefault()}
        onMouseDown={(e) => e.preventDefault()}
        // Inside the modal task drawer, its scroll lock listens for wheel /
        // touchmove on document and blocks anything outside the drawer — this
        // portalled list included. Stopping propagation here keeps the list
        // scrollable without changing where the popover renders.
        onWheel={(e) => e.stopPropagation()}
        onTouchMove={(e) => e.stopPropagation()}
        onEscapeKeyDown={() => {
          setQuery("");
          setActiveIndex(-1);
        }}
        onInteractOutside={(e) => {
          if (anchorRef.current?.contains(e.target as Node)) {
            e.preventDefault();
          }
        }}
      >
        <Command
          key={commandKey}
          shouldFilter={false}
          disablePointerSelection
          value={activeOptionKey || NO_SELECTION_KEY}
          onValueChange={(next) => {
            if (next !== (activeOptionKey || NO_SELECTION_KEY)) {
              setCommandKey((k) => k + 1);
            }
          }}
        >
          <CommandList
            ref={setListEl}
            onPointerMove={handleListPointerMove}
          >
            <CommandEmpty>No assignees yet.</CommandEmpty>
            {suggestionOptions.length > 0 && (
              <CommandGroup>
                {suggestionOptions.map((option, idx) => (
                  <CommandItem
                    key={option.key}
                    value={option.key}
                    data-option-index={idx}
                    onSelect={() => toggleAssignee(option.value)}
                  >
                    <Check
                      className={cn(
                        "size-4 shrink-0",
                        option.isSelected ? "opacity-100" : "opacity-0",
                      )}
                    />
                    <span className="flex-1 truncate">{option.value}</span>
                    {option.isCurrentUser && (
                      <span className="text-xs text-muted-foreground shrink-0">
                        (you)
                      </span>
                    )}
                  </CommandItem>
                ))}
              </CommandGroup>
            )}
            {customOption && (
              <CommandGroup>
                <CommandItem
                  key={customOption.key}
                  value={customOption.key}
                  data-option-index={suggestionOptions.length}
                  onSelect={() => toggleAssignee(customOption.value)}
                >
                  <Plus className="size-4 shrink-0" />
                  <span>
                    Use{" "}
                    <span className="font-medium">
                      &ldquo;{customOption.value}&rdquo;
                    </span>
                  </span>
                </CommandItem>
              </CommandGroup>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
