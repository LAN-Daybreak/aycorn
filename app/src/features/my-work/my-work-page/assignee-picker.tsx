import { useState } from "react";
import { Check, ChevronDown, UserRound } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { useAssigneesQuery } from "@/features/task/queries/useAssigneesQuery";

type Props = {
  userName: string;
  selected?: string;
  onChange: (name?: string) => void;
};

export function AssigneePicker({ userName, selected, onChange }: Props) {
  const [open, setOpen] = useState(false);
  const { data: names = [], isPending, isError, refetch } = useAssigneesQuery();
  const others = names.filter(
    (name) => name.toLowerCase() !== userName.toLowerCase(),
  );
  const assignee = selected ?? userName;

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button
          variant="outline"
          aria-label={`Assigned to ${assignee}`}
          className="h-auto min-h-9 max-w-full justify-start whitespace-normal text-left @xl/main:max-w-72"
        >
          <UserRound className="text-muted-foreground" />
          <span className="min-w-0 wrap-anywhere">
            {assignee}
            {!selected && " (you)"}
          </span>
          <ChevronDown className="ml-auto text-muted-foreground" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="max-w-[calc(100vw-2rem)] p-0">
        <Command label="Choose assignee">
          <CommandInput placeholder="Search assignees…" />
          <CommandList>
            {!isPending && !isError && (
              <CommandEmpty>No matching assignees.</CommandEmpty>
            )}
            {[userName, ...others].map((name) => (
              <CommandItem
                key={name}
                value={name}
                onSelect={() => {
                  onChange(name === userName ? undefined : name);
                  setOpen(false);
                }}
              >
                <span className="min-w-0 wrap-anywhere">
                  {name}
                  {name === userName && " (you)"}
                </span>
                {name.toLowerCase() === assignee.toLowerCase() && (
                  <Check className="ml-auto" />
                )}
              </CommandItem>
            ))}
          </CommandList>
          {isPending && (
            <p role="status" className="p-3 text-sm">
              Loading assignees…
            </p>
          )}
          {isError && (
            <div
              role="alert"
              className="flex items-center justify-between gap-2 p-2 text-sm"
            >
              Couldn’t load assignees.
              <Button
                variant="outline"
                size="sm"
                onClick={() => void refetch()}
              >
                Retry
              </Button>
            </div>
          )}
        </Command>
      </PopoverContent>
    </Popover>
  );
}
