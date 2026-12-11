import { useMemo, useState, type ReactNode } from "react";
import {
  ArrowLeftIcon,
  ArrowRightIcon,
  CornerDownRightIcon,
  CornerLeftUpIcon,
  FileIcon,
  FileTextIcon,
  Link2Icon,
} from "lucide-react";
import { toast } from "sonner";
import { TruncatedText } from "@/components/truncated-text";
import { Badge } from "@/components/ui/badge";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import { Skeleton } from "@/components/ui/skeleton";
import {
  EMPTY_DOCUMENT_FILTERS,
  type DocumentLinkType,
  type DocumentSummary,
} from "@/features/documents/document-types";
import { useDocumentLinkMutations } from "@/features/documents/queries/useDocumentLinkMutations";
import { useProjectDocumentsQuery } from "@/features/documents/queries/useDocumentsQuery";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

type LinkRelationChoice =
  | "next_in_chain"
  | "prev_in_chain"
  | "sub_document"
  | "parent_document"
  | "relates_to";

const RELATION_OPTIONS: {
  id: LinkRelationChoice;
  label: string;
  short: string;
  icon: typeof ArrowRightIcon;
}[] = [
  {
    id: "next_in_chain",
    label: "Next in chain",
    short: "Next",
    icon: ArrowRightIcon,
  },
  {
    id: "prev_in_chain",
    label: "Previous in chain",
    short: "Previous",
    icon: ArrowLeftIcon,
  },
  {
    id: "sub_document",
    label: "Sub-document",
    short: "Sub-doc",
    icon: CornerDownRightIcon,
  },
  {
    id: "parent_document",
    label: "Parent document",
    short: "Parent",
    icon: CornerLeftUpIcon,
  },
  {
    id: "relates_to",
    label: "Relates to",
    short: "Related",
    icon: Link2Icon,
  },
];

const resolveLinkPayload = (
  choice: LinkRelationChoice,
  sourceDocumentId: number,
  targetDocumentId: number,
): {
  fromDocumentId: number;
  toDocumentId: number;
  linkType: DocumentLinkType;
} => {
  switch (choice) {
    case "next_in_chain":
      return {
        fromDocumentId: sourceDocumentId,
        toDocumentId: targetDocumentId,
        linkType: "sequence",
      };
    case "prev_in_chain":
      return {
        fromDocumentId: targetDocumentId,
        toDocumentId: sourceDocumentId,
        linkType: "sequence",
      };
    case "sub_document":
      return {
        fromDocumentId: sourceDocumentId,
        toDocumentId: targetDocumentId,
        linkType: "parent_child",
      };
    case "parent_document":
      return {
        fromDocumentId: targetDocumentId,
        toDocumentId: sourceDocumentId,
        linkType: "parent_child",
      };
    case "relates_to":
      return {
        fromDocumentId: sourceDocumentId,
        toDocumentId: targetDocumentId,
        linkType: "relates_to",
      };
  }
};

export function LinkDocumentPopover({
  projectId,
  documentId,
  trigger,
  align = "end",
  onLinked,
}: {
  projectId: number;
  documentId: number;
  trigger: ReactNode;
  align?: "start" | "center" | "end";
  onLinked?: (target: DocumentSummary) => void;
}) {
  const [open, setOpen] = useState(false);
  const [relation, setRelation] = useState<LinkRelationChoice>("relates_to");
  const { createLink } = useDocumentLinkMutations(projectId);

  const { data: projectDocs = [], isPending } = useProjectDocumentsQuery(
    projectId,
    { ...EMPTY_DOCUMENT_FILTERS, includeOutdated: true },
    open && projectId > 0,
  );

  const candidates = useMemo(
    () => projectDocs.filter((d) => d.id !== documentId),
    [projectDocs, documentId],
  );

  const handleSelect = (target: DocumentSummary) => {
    const payload = resolveLinkPayload(relation, documentId, target.id);
    const chosenLabel =
      RELATION_OPTIONS.find((o) => o.id === relation)?.label ?? "Linked";
    createLink.mutate(payload, {
      onSuccess: () => {
        toast(`Linked "${target.title}" (${chosenLabel})`);
        setOpen(false);
        onLinked?.(target);
      },
    });
  };

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent className="w-84 p-0" align={align}>
        <div className="border-b p-2">
          <p className="mb-1.5 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
            Relationship
          </p>
          <div className="flex flex-wrap gap-1">
            {RELATION_OPTIONS.map((opt) => {
              const Icon = opt.icon;
              const active = relation === opt.id;
              return (
                <button
                  key={opt.id}
                  type="button"
                  aria-pressed={active}
                  onClick={() => setRelation(opt.id)}
                  className={cn(
                    "inline-flex items-center gap-1 rounded-md border px-2 py-1 text-xs font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    active
                      ? "border-primary bg-primary text-primary-foreground"
                      : "border-border bg-background text-muted-foreground hover:bg-accent hover:text-foreground",
                  )}
                >
                  <Icon className="size-3" />
                  {opt.short}
                </button>
              );
            })}
          </div>
        </div>

        <Command>
          <CommandInput placeholder="Search project documents..." />
          <CommandList className="max-h-64">
            {isPending ? (
              <div className="flex flex-col gap-2 p-2">
                <Skeleton className="h-8 w-full" />
                <Skeleton className="h-8 w-full" />
              </div>
            ) : (
              <>
                <CommandEmpty>No other documents in this project.</CommandEmpty>
                {candidates.length > 0 && (
                  <CommandGroup heading="Select document">
                    {candidates.map((doc) => (
                      <CommandItem
                        key={doc.id}
                        value={`${doc.id} ${doc.title} ${doc.fileName} ${doc.tags.map((t) => t.name).join(" ")}`}
                        disabled={createLink.isPending}
                        onSelect={() => handleSelect(doc)}
                        className="flex items-center gap-2 py-2"
                      >
                        {doc.kind === "pdf" ? (
                          <FileIcon className="size-4 shrink-0 text-muted-foreground" />
                        ) : (
                          <FileTextIcon className="size-4 shrink-0 text-foreground" />
                        )}
                        <TruncatedText
                          text={doc.title}
                          fallback="Untitled Document"
                          className="flex-1 text-sm"
                        />
                        {doc.isOutdated && (
                          <Badge
                            variant="secondary"
                            className={cn(
                              "shrink-0 text-[10px]",
                              stageBadgeClass("amber"),
                            )}
                          >
                            Outdated
                          </Badge>
                        )}
                      </CommandItem>
                    ))}
                  </CommandGroup>
                )}
              </>
            )}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
