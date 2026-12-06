import { useContext, useEffect, useRef, useState } from "react";
import { Check, ChevronDown, Plus, User, X } from "lucide-react";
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
import { TaskContext } from "@/contexts/task/TaskContext";
import { useAuthMeQuery } from "@/features/auth/queries/useAuthQuery";
import { useAssigneesQuery } from "@/features/task/queries/useAssigneesQuery";
import { cn } from "@/lib/utils";
import type { Task } from "@/types/types";

type Props = {
  onChange?: (task: Task) => void;
  value?: string;
  onValueChange?: (value: string) => void;
  placeholder?: string;
};

type AssigneeOption = {
  key: string;
  value: string;
  isCurrentUser: boolean;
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
  return [assignees[idx], ...assignees.slice(0, idx), ...assignees.slice(idx + 1)];
};

export function TaskAssignee({
  onChange = () => {},
  value,
  onValueChange,
  placeholder = "Assignee",
}: Props) {
  const { state: task, setState: setTask } = useContext(TaskContext);
  const isControlled = onValueChange !== undefined;
  const externalValue = isControlled ? (value ?? "") : task.Assignee;

  const [draft, setDraft] = useState(externalValue);
  const [prevExternalValue, setPrevExternalValue] = useState(externalValue);
  const [open, setOpen] = useState(false);
  const [hasTyped, setHasTyped] = useState(false);
  const [activeIndex, setActiveIndex] = useState(-1);

  const anchorRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const popoverContentRef = useRef<HTMLDivElement>(null);
  // State (not a ref) so the effect below re-runs once the portalled list
  // actually mounts, which can be a commit after `open` flips.
  const [listEl, setListEl] = useState<HTMLDivElement | null>(null);

  // Refs track the latest draft and committed value synchronously so selecting
  // a suggestion or pressing Enter never double-saves when blur fires later.
  const lastCommittedRef = useRef(externalValue);
  const draftRef = useRef(externalValue);

  if (externalValue !== prevExternalValue) {
    setPrevExternalValue(externalValue);
    setDraft(externalValue);
    setHasTyped(false);
    setActiveIndex(-1);
    setOpen(false);
  }

  useEffect(() => {
    lastCommittedRef.current = externalValue;
    draftRef.current = externalValue;
  }, [externalValue]);

  const { data: assignees = [] } = useAssigneesQuery();
  const { data: me } = useAuthMeQuery();
  const currentUserKey = (me?.name ?? "").trim().toLowerCase();

  const orderedAssignees = orderAssignees(assignees, currentUserKey);

  const trimmedDraft = draft.trim();
  const filterQuery = hasTyped ? trimmedDraft.toLowerCase() : "";

  // An exact (case-insensitive) match is listed first so it is the natural
  // Enter target; the rest keep their order (signed-in user first).
  const matchedAssignees =
    filterQuery === ""
      ? orderedAssignees
      : [
          ...orderedAssignees.filter(
            (name) => name.toLowerCase() === filterQuery,
          ),
          ...orderedAssignees.filter((name) => {
            const lower = name.toLowerCase();
            return lower !== filterQuery && lower.includes(filterQuery);
          }),
        ];

  const suggestionOptions: AssigneeOption[] = matchedAssignees.map((name) => ({
    key: `suggestion:${name}`,
    value: name,
    isCurrentUser:
      currentUserKey !== "" && name.toLowerCase() === currentUserKey,
    isCustom: false,
  }));

  const hasExactMatch =
    trimmedDraft !== "" &&
    orderedAssignees.some(
      (name) => name.toLowerCase() === trimmedDraft.toLowerCase(),
    );

  const customOption: AssigneeOption | null =
    hasTyped && trimmedDraft !== "" && !hasExactMatch
      ? {
          key: CUSTOM_OPTION_KEY,
          value: trimmedDraft,
          isCurrentUser: false,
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

  const persist = (nextValue: string) => {
    if (isControlled) {
      onValueChange(nextValue);
      return;
    }
    const updated = { ...task, Assignee: nextValue };
    setTask(updated);
    onChange(updated);
  };

  const commit = (rawValue: string) => {
    const nextValue = rawValue.trim();
    draftRef.current = nextValue;
    setDraft(nextValue);
    setOpen(false);
    setHasTyped(false);
    setActiveIndex(-1);

    if (nextValue === lastCommittedRef.current) {
      return;
    }
    lastCommittedRef.current = nextValue;
    persist(nextValue);
  };

  const handleInputChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const next = e.target.value;
    draftRef.current = next;
    setDraft(next);
    setHasTyped(true);
    setOpen(true);
    setActiveIndex(next.trim() !== "" ? AUTO_ACTIVE_INDEX : -1);
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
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
          commit(options[effectiveActiveIndex].value);
        } else {
          commit(draftRef.current);
        }
        return;
      }
      case "Escape": {
        if (open || draftRef.current !== lastCommittedRef.current) {
          e.preventDefault();
          e.stopPropagation();
          e.nativeEvent.stopPropagation();
          draftRef.current = lastCommittedRef.current;
          setDraft(lastCommittedRef.current);
          setOpen(false);
          setHasTyped(false);
          setActiveIndex(-1);
        }
        return;
      }
      case "Tab": {
        if (open) {
          setOpen(false);
        }
        return;
      }
    }
  };

  const handleBlur = (e: React.FocusEvent<HTMLInputElement>) => {
    if (
      popoverContentRef.current &&
      e.relatedTarget instanceof Node &&
      popoverContentRef.current.contains(e.relatedTarget)
    ) {
      return;
    }
    commit(draftRef.current);
  };

  const handleClear = () => {
    commit("");
  };

  const handleToggleOpen = () => {
    inputRef.current?.focus();
    if (open) {
      setOpen(false);
      setHasTyped(false);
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
      setHasTyped(false);
      setActiveIndex(-1);
    }
  };

  return (
    <Popover open={open} onOpenChange={handleOpenChange}>
      <PopoverAnchor asChild>
        <InputGroup ref={anchorRef}>
          <InputGroupAddon
            onClick={() => {
              setOpen(true);
              setActiveIndex(-1);
            }}
          >
            <User />
          </InputGroupAddon>
          <InputGroupInput
            ref={inputRef}
            id="assignee"
            role="combobox"
            aria-expanded={open}
            aria-autocomplete="list"
            autoComplete="off"
            value={draft}
            placeholder={placeholder}
            className={cn(
              "placeholder:text-muted-foreground",
              !isControlled && "text-sm",
            )}
            onClick={() => {
              if (!open) {
                setOpen(true);
                setActiveIndex(-1);
              }
            }}
            onChange={handleInputChange}
            onKeyDown={handleKeyDown}
            onBlur={handleBlur}
          />
          <InputGroupAddon align="inline-end" className="gap-1">
            {draft && (
              <button
                type="button"
                tabIndex={-1}
                aria-label="Clear assignee"
                className="rounded-full p-0.5 hover:bg-muted-foreground/20 cursor-pointer"
                onMouseDown={(e) => e.preventDefault()}
                onClick={handleClear}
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
              onClick={handleToggleOpen}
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
          draftRef.current = lastCommittedRef.current;
          setDraft(lastCommittedRef.current);
          setHasTyped(false);
          setActiveIndex(-1);
        }}
        onInteractOutside={(e) => {
          if (anchorRef.current?.contains(e.target as Node)) {
            e.preventDefault();
          }
        }}
      >
        <Command
          shouldFilter={false}
          disablePointerSelection
          value={activeOptionKey || NO_SELECTION_KEY}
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
                    onSelect={() => commit(option.value)}
                  >
                    <Check
                      className={cn(
                        "size-4 shrink-0",
                        option.value === externalValue
                          ? "opacity-100"
                          : "opacity-0",
                      )}
                    />
                    <span className="flex-1">{option.value}</span>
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
                  onSelect={() => commit(customOption.value)}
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
