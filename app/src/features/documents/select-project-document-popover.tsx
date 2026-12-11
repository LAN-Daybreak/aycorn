import { useMemo, useRef, type ChangeEvent, type ReactNode } from "react";
import { FileIcon, FileTextIcon, UploadIcon } from "lucide-react";
import { toast } from "sonner";
import { TruncatedText } from "@/components/truncated-text";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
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
import { importDocumentFiles } from "@/features/documents/document-import";
import {
  ACCEPTED_DOCUMENT_IMPORT_ACCEPT,
  EMPTY_DOCUMENT_FILTERS,
  type DocumentSummary,
} from "@/features/documents/document-types";
import { useProjectDocumentsQuery } from "@/features/documents/queries/useDocumentsQuery";
import { useTaskDocumentMutations } from "@/features/documents/queries/useTaskDocumentMutations";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

/**
 * Searchable picker for linking an existing project document (or importing a
 * new .md/.pdf file directly) onto a task.
 */
export function SelectProjectDocumentPopover({
  projectId,
  taskId,
  open,
  onOpenChange,
  excludeDocumentIds,
  onSelectDocument,
  trigger,
}: {
  projectId: number;
  taskId: number;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  excludeDocumentIds: Set<number>;
  onSelectDocument: (doc: DocumentSummary) => void;
  trigger: ReactNode;
}) {
  const fileInputRef = useRef<HTMLInputElement>(null);
  const { importForTask } = useTaskDocumentMutations(projectId);

  const { data: projectDocs = [], isPending } = useProjectDocumentsQuery(
    projectId,
    { ...EMPTY_DOCUMENT_FILTERS, includeOutdated: true },
    open && projectId > 0,
  );

  const availableDocs = useMemo(
    () => projectDocs.filter((d) => !excludeDocumentIds.has(d.id)),
    [projectDocs, excludeDocumentIds],
  );

  const handleImportFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file || taskId <= 0) return;

    const [attached] = await importDocumentFiles([file], (f, body) =>
      importForTask.mutateAsync({ taskId, file: f, body }),
    );
    if (!attached) return;
    toast(`Attached "${attached.title}" to task — also visible in Documents`);
    onOpenChange(false);
  };

  return (
    <>
      <input
        ref={fileInputRef}
        type="file"
        accept={ACCEPTED_DOCUMENT_IMPORT_ACCEPT}
        aria-label="Import document and link to task"
        tabIndex={-1}
        className="sr-only"
        onChange={(e) => void handleImportFile(e)}
      />

      <Popover open={open} onOpenChange={onOpenChange}>
        <PopoverTrigger asChild>{trigger}</PopoverTrigger>
        <PopoverContent className="w-80 p-0" align="end">
          <Command>
            <CommandInput placeholder="Search project documents..." />
            <CommandList className="max-h-72">
              {isPending ? (
                <div className="flex flex-col gap-2 p-2">
                  <Skeleton className="h-8 w-full" />
                  <Skeleton className="h-8 w-full" />
                </div>
              ) : (
                <>
                  <CommandEmpty>No linkable documents found.</CommandEmpty>
                  {availableDocs.length > 0 && (
                    <CommandGroup heading="Project documents">
                      {availableDocs.map((doc) => (
                        <CommandItem
                          key={doc.id}
                          value={`${doc.id} ${doc.title} ${doc.fileName} ${doc.tags.map((t) => t.name).join(" ")}`}
                          onSelect={() => {
                            onSelectDocument(doc);
                            onOpenChange(false);
                          }}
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
          {/* Outside the filtered list so it stays available while searching. */}
          <div className="border-t p-1">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="w-full justify-start text-primary"
              disabled={importForTask.isPending}
              onClick={() => fileInputRef.current?.click()}
            >
              <UploadIcon className="size-4 shrink-0" />
              Import .md or .pdf file...
            </Button>
          </div>
        </PopoverContent>
      </Popover>
    </>
  );
}
