import { useMemo, useState } from "react";
import {
  ArrowLeftIcon,
  ChevronRightIcon,
  FileIcon,
  FileTextIcon,
  HashIcon,
} from "lucide-react";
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
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import {
  buildDocumentLinkHref,
  buildDocumentSectionLabel,
  extractDocumentHeadings,
} from "@/features/editor/document-headings";
import type { DocumentSummary } from "@/features/documents/document-types";
import {
  useDocumentQuery,
  useTaskDocumentsQuery,
} from "@/features/documents/queries/useDocumentsQuery";
import { stageBadgeClass } from "@/features/stage/stage-palette";
import { cn } from "@/lib/utils";

/**
 * Searchable dialog for inserting a link to a task's linked document or any
 * heading section inside it into the task description. On close, focus goes
 * back to the editor through `onRestoreFocus`.
 */
export function DocumentSectionPickerDialog({
  taskId,
  open,
  onOpenChange,
  onSelectLink,
  onRestoreFocus,
}: {
  taskId: number;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSelectLink: (url: string, label: string) => void;
  onRestoreFocus: () => void;
}) {
  const [selectedDoc, setSelectedDoc] = useState<DocumentSummary | null>(null);
  const {
    data: linkedDocs = [],
    isPending: docsPending,
    isError: docsError,
  } = useTaskDocumentsQuery(taskId, open);
  const {
    data: docDetail,
    isPending: detailPending,
    isError: detailError,
  } = useDocumentQuery(
    selectedDoc?.id ?? 0,
    open && selectedDoc !== null && selectedDoc.kind === "markdown",
  );

  const headings = useMemo(() => {
    if (!docDetail) return [];
    return extractDocumentHeadings(docDetail.body, docDetail.markdown);
  }, [docDetail]);

  const handleClose = (nextOpen: boolean) => {
    if (!nextOpen) {
      setSelectedDoc(null);
    }
    onOpenChange(nextOpen);
  };

  const handleChooseDocument = (doc: DocumentSummary) => {
    if (doc.kind === "pdf") {
      onSelectLink(
        buildDocumentLinkHref(doc.id),
        buildDocumentSectionLabel(doc.title),
      );
      handleClose(false);
      return;
    }
    setSelectedDoc(doc);
  };

  const handleChooseRoot = () => {
    if (!selectedDoc) return;
    onSelectLink(
      buildDocumentLinkHref(selectedDoc.id),
      buildDocumentSectionLabel(selectedDoc.title),
    );
    handleClose(false);
  };

  const handleChooseHeading = (headingText: string, slug: string) => {
    if (!selectedDoc) return;
    onSelectLink(
      buildDocumentLinkHref(selectedDoc.id, slug),
      buildDocumentSectionLabel(selectedDoc.title, headingText),
    );
    handleClose(false);
  };

  return (
    <Dialog open={open} onOpenChange={handleClose}>
      <DialogContent
        className="max-w-lg p-0 gap-0 overflow-hidden"
        onOpenAutoFocus={(e) => e.stopPropagation()}
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          onRestoreFocus();
        }}
      >
        <DialogHeader className="border-b px-4 py-3">
          <div className="flex items-center gap-2 pr-6">
            {selectedDoc && (
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="Back to documents"
                onClick={() => setSelectedDoc(null)}
              >
                <ArrowLeftIcon className="size-4" />
              </Button>
            )}
            <div className="min-w-0">
              <DialogTitle className="flex text-base">
                {selectedDoc ? (
                  <TruncatedText
                    text={selectedDoc.title}
                    fallback="Untitled Document"
                  />
                ) : (
                  "Link document section"
                )}
              </DialogTitle>
              <DialogDescription className="text-xs">
                {selectedDoc
                  ? "Link to the whole document or jump directly to a heading."
                  : "Choose a document linked to this task."}
              </DialogDescription>
            </div>
          </div>
        </DialogHeader>

        {/* Keyed so each step remounts and cmdk pre-selects its first item. */}
        {!selectedDoc ? (
          <Command key="documents" className="rounded-none border-0">
            <CommandInput placeholder="Search linked documents..." autoFocus />
            <CommandList className="max-h-72">
              {docsPending ? (
                <div className="flex flex-col gap-2 p-3">
                  <Skeleton className="h-8 w-full" />
                  <Skeleton className="h-8 w-full" />
                </div>
              ) : docsError ? (
                <div className="px-4 py-8 text-center text-sm text-muted-foreground">
                  Failed to load linked documents.
                </div>
              ) : linkedDocs.length === 0 ? (
                <div className="px-4 py-8 text-center text-sm text-muted-foreground">
                  No documents linked to this task yet. Link a document from the
                  Links section or drop a .md file onto the task first.
                </div>
              ) : (
                <>
                  <CommandEmpty>No matching documents.</CommandEmpty>
                  <CommandGroup heading="Linked documents">
                    {linkedDocs.map((doc) => (
                      <CommandItem
                        key={doc.id}
                        value={`${doc.title} ${doc.fileName} ${doc.id}`}
                        onSelect={() => handleChooseDocument(doc)}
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
                          className="flex-1 font-medium"
                        />
                        {doc.isOutdated && (
                          <Badge
                            variant="secondary"
                            className={cn("text-[10px]", stageBadgeClass("amber"))}
                          >
                            Outdated
                          </Badge>
                        )}
                        {doc.kind === "markdown" && (
                          <ChevronRightIcon className="size-3.5 shrink-0 text-muted-foreground" />
                        )}
                      </CommandItem>
                    ))}
                  </CommandGroup>
                </>
              )}
            </CommandList>
          </Command>
        ) : (
          <Command
            key={`sections-${selectedDoc.id}`}
            className="rounded-none border-0"
          >
            <CommandInput placeholder="Search sections..." autoFocus />
            <CommandList className="max-h-72">
              <CommandEmpty>No matching sections.</CommandEmpty>
              <CommandGroup heading="Document">
                <CommandItem
                  value={`__root__ ${selectedDoc.title}`}
                  onSelect={handleChooseRoot}
                  className="flex items-center gap-2 py-2"
                >
                  <FileTextIcon className="size-4 shrink-0 text-primary" />
                  <span className="font-medium">Link to whole document</span>
                </CommandItem>
              </CommandGroup>
              <CommandGroup heading="Sections">
                {detailPending ? (
                  <div className="flex flex-col gap-2 p-3">
                    <Skeleton className="h-7 w-full" />
                    <Skeleton className="h-7 w-4/5" />
                  </div>
                ) : detailError ? (
                  <div className="px-3 py-4 text-xs text-muted-foreground">
                    Failed to load this document&apos;s sections.
                  </div>
                ) : headings.length === 0 ? (
                  <div className="px-3 py-4 text-xs text-muted-foreground">
                    This document has no headings yet.
                  </div>
                ) : (
                  headings.map((heading) => (
                    <CommandItem
                      key={heading.slug}
                      value={`${heading.text} ${heading.slug}`}
                      onSelect={() =>
                        handleChooseHeading(heading.text, heading.slug)
                      }
                      className="flex items-center gap-2 py-1.5"
                      style={{
                        paddingLeft: `${Math.min(heading.level - 1, 5) * 12 + 8}px`,
                      }}
                    >
                      <HashIcon className="size-3.5 shrink-0 text-muted-foreground" />
                      <TruncatedText text={heading.text} className="flex-1" />
                      <span className="shrink-0 text-[10px] uppercase text-muted-foreground">
                        H{heading.level}
                      </span>
                    </CommandItem>
                  ))
                )}
              </CommandGroup>
            </CommandList>
          </Command>
        )}
      </DialogContent>
    </Dialog>
  );
}
