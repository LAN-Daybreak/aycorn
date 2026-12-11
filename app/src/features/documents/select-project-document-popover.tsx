import { useMemo, useRef, type ChangeEvent, type ReactNode } from "react";
import { FileIcon, FileTextIcon, UploadIcon } from "lucide-react";
import { toast } from "sonner";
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
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import {
  ACCEPTED_DOCUMENT_IMPORT_ACCEPT,
  EMPTY_DOCUMENT_FILTERS,
  MAX_DOCUMENT_IMPORT_BYTES,
  type DocumentSummary,
} from "@/features/documents/document-types";
import { useProjectDocumentsQuery } from "@/features/documents/queries/useDocumentsQuery";
import { useTaskDocumentMutations } from "@/features/documents/queries/useTaskDocumentMutations";
import { deserializeMarkdownToPlate } from "@/features/editor/markdown-utils";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

const MARKDOWN_EXT_RE = /\.(md|markdown)$/i;
const PDF_EXT_RE = /\.pdf$/i;
const MAX_CLIENT_CONVERTED_MARKDOWN_BYTES = 8 * 1024 * 1024;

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

    if (!MARKDOWN_EXT_RE.test(file.name) && !PDF_EXT_RE.test(file.name)) {
      toast.error(
        `Unsupported file "${file.name}". Only .md, .markdown, and .pdf files can be imported.`,
      );
      return;
    }
    if (file.size === 0) {
      toast.error(`File "${file.name}" is empty.`);
      return;
    }
    if (file.size > MAX_DOCUMENT_IMPORT_BYTES) {
      toast.error(`File "${file.name}" exceeds the 24 MiB limit.`);
      return;
    }

    const loadingToast = toast.loading(`Importing "${file.name}"...`);
    try {
      const body =
        MARKDOWN_EXT_RE.test(file.name) &&
        file.size <= MAX_CLIENT_CONVERTED_MARKDOWN_BYTES
          ? deserializeMarkdownToPlate(await file.text())
          : undefined;
      const created = await importForTask.mutateAsync({ taskId, file, body });
      toast(`Attached "${created.title}" to task — also visible in Documents`);
      onOpenChange(false);
    } catch {
      // Mutation onError already shows toast.
    } finally {
      toast.dismiss(loadingToast);
    }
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
                          value={`${doc.title} ${doc.fileName} ${doc.tags.map((t) => t.name).join(" ")}`}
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
                          <span className="truncate flex-1 text-sm">
                            {doc.title || "Untitled Document"}
                          </span>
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
              <Separator />
              <CommandGroup>
                <CommandItem
                  value="__import_document_file__"
                  onSelect={() => fileInputRef.current?.click()}
                  disabled={importForTask.isPending}
                  className="flex items-center gap-2 text-primary"
                >
                  <UploadIcon className="size-4 shrink-0" />
                  <span>Import .md or .pdf file...</span>
                </CommandItem>
              </CommandGroup>
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
    </>
  );
}
