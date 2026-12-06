import { useState, type ReactNode } from "react";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { cn } from "@/lib/utils";

export type TransferOption = {
  id: number;
  label: string;
  subtitle?: string;
  leading?: ReactNode;
  trailing?: ReactNode;
};

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: string;
  notice?: (selectedId: number | null) => ReactNode;
  needsTransfer: boolean;
  ready?: boolean;
  isPending: boolean;
  options: TransferOption[];
  onConfirm: (transferId: number | undefined) => void;
};

export function TransferDeleteDialog({
  open,
  onOpenChange,
  title,
  description,
  notice,
  needsTransfer,
  ready = true,
  isPending,
  options,
  onConfirm,
}: Props) {
  const [transferId, setTransferId] = useState<number | null>(null);

  const handleOpenChange = (next: boolean) => {
    if (!next) setTransferId(null);
    onOpenChange(next);
  };

  return (
    <AlertDialog open={open} onOpenChange={handleOpenChange}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>

        {notice?.(transferId)}

        {needsTransfer && (
          <div className="flex flex-col gap-2 overflow-y-auto max-h-60">
            {options.map((opt) => {
              const selected = transferId === opt.id;
              return (
                <button
                  key={opt.id}
                  type="button"
                  onClick={() => setTransferId(opt.id)}
                  className={cn(
                    "flex items-center gap-3 rounded-lg border px-4 py-3 text-left transition-colors",
                    selected
                      ? "border-primary bg-primary/5"
                      : "border-border hover:bg-muted/50",
                  )}
                >
                  {opt.leading}
                  <span className="flex-1 min-w-0">
                    <span className="block text-sm font-medium truncate">
                      {opt.label}
                    </span>
                    {opt.subtitle && (
                      <span className="block text-xs text-muted-foreground">
                        {opt.subtitle}
                      </span>
                    )}
                  </span>
                  {opt.trailing}
                  <span
                    className={cn(
                      "size-4 shrink-0 rounded-full border-2 transition-colors",
                      selected
                        ? "border-primary bg-primary"
                        : "border-muted-foreground",
                    )}
                  />
                </button>
              );
            })}
          </div>
        )}

        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            disabled={!ready || (needsTransfer && transferId === null) || isPending}
            onClick={() => onConfirm(transferId ?? undefined)}
          >
            Delete
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
