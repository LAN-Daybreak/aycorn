import { useMemo, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import {
  ArchiveIcon,
  CheckCircle2Icon,
  CopyIcon,
  DownloadIcon,
  EllipsisIcon,
  FileIcon,
  Trash2Icon,
} from "lucide-react";
import { toast } from "sonner";
import { ConfirmDeleteDialog } from "@/components/confirm-delete-dialog";
import { EditableHeader } from "@/components/EditableHeader";
import { RelativeTimeWithTooltip } from "@/components/relative-time-with-tooltip";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Separator } from "@/components/ui/separator";
import { DocumentTagPicker } from "@/features/documents/document-tag-picker";
import {
  formatFileSize,
  triggerDocumentDownload,
  type DocumentDetail,
} from "@/features/documents/document-types";
import {
  resolveDocumentInitialBody,
  useDocumentEditorActions,
} from "@/features/documents/use-document-editor-actions";
import { RichEditor } from "@/features/editor/rich-editor";
import { stageBadgeClass } from "@/features/stage/stage-palette";

export function DocumentPage({ doc }: { doc: DocumentDetail }) {
  const navigate = useNavigate();
  const titleRef = useRef<HTMLHeadingElement>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);

  const {
    editorReady,
    updateMetadata,
    deleteDocument,
    handleEditorValueChange,
    handleEditorReady,
    handleCopyAsMarkdown,
    handleUploadImage,
  } = useDocumentEditorActions(doc);

  const initialBody = useMemo(
    () => (doc.kind === "markdown" ? resolveDocumentInitialBody(doc) : []),
    [doc],
  );

  const commitTitleIfChanged = () => {
    if (!titleRef.current) return;
    const nextTitle = (titleRef.current.textContent ?? "").trim();
    if (nextTitle !== "" && nextTitle !== doc.title) {
      updateMetadata.mutate({ documentId: doc.id, title: nextTitle });
    } else if (nextTitle === "") {
      titleRef.current.textContent = doc.title;
    }
  };

  const handleToggleOutdated = () => {
    updateMetadata.mutate({
      documentId: doc.id,
      isOutdated: !doc.isOutdated,
    });
  };

  const handleDelete = () => {
    const name = doc.title || "Untitled Document";
    deleteDocument.mutate(doc.id, {
      onSuccess: () => {
        toast(`Deleted "${name}"`);
        setDeleteOpen(false);
        void navigate({
          to: "/project/$projectId",
          params: { projectId: String(doc.project) },
          search: { view: "documents" },
        });
      },
    });
  };

  return (
    <>
      <div className="mx-auto flex w-full max-w-4xl flex-col gap-3">
        <div className="flex items-start justify-between gap-3">
          <div className="min-w-0 flex-1 space-y-2.5">
            <EditableHeader
              ref={titleRef}
              value={doc.title}
              placeholder="Untitled Document"
              onBlur={commitTitleIfChanged}
            />

            <div className="flex flex-wrap items-center gap-2">
              {doc.isOutdated && (
                <Badge variant="secondary" className={stageBadgeClass("amber")}>
                  Outdated
                </Badge>
              )}

              <DocumentTagPicker
                projectId={doc.project}
                selectedTags={doc.tags}
                onChangeTagIds={(tagIds) =>
                  updateMetadata.mutate({ documentId: doc.id, tagIds })
                }
              />
            </div>

            <div className="flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
              <span>{doc.fileName}</span>
              <span>•</span>
              <span>{formatFileSize(doc.fileSize)}</span>
              <span>•</span>
              <RelativeTimeWithTooltip
                className="text-xs"
                date={doc.timeModified}
                label="Updated"
              />
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-1">
            <Button
              type="button"
              variant={doc.isOutdated ? "secondary" : "outline"}
              size="sm"
              onClick={handleToggleOutdated}
              disabled={updateMetadata.isPending}
              className={doc.isOutdated ? stageBadgeClass("amber") : undefined}
            >
              {doc.isOutdated ? (
                <>
                  <CheckCircle2Icon className="size-4" />
                  Outdated
                </>
              ) : (
                <>
                  <ArchiveIcon className="size-4" />
                  Mark outdated
                </>
              )}
            </Button>

            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  type="button"
                  variant="outline"
                  size="icon-sm"
                  aria-label="Document actions"
                >
                  <EllipsisIcon className="size-4" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                {doc.kind === "markdown" && (
                  <DropdownMenuItem
                    disabled={!editorReady}
                    onSelect={() => void handleCopyAsMarkdown()}
                  >
                    <CopyIcon className="size-4" />
                    Copy as Markdown
                  </DropdownMenuItem>
                )}
                <DropdownMenuItem
                  onSelect={() => triggerDocumentDownload(doc.id)}
                >
                  <DownloadIcon className="size-4" />
                  Download {doc.kind === "pdf" ? "PDF" : ".md"}
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  variant="destructive"
                  onSelect={() => setDeleteOpen(true)}
                >
                  <Trash2Icon className="size-4" />
                  Delete document
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>

        <Separator />

        {doc.kind === "pdf" ? (
          <div className="flex flex-col items-center justify-center gap-4 rounded-lg border bg-muted/20 px-6 py-14 text-center">
            <div className="flex size-12 items-center justify-center rounded-full border bg-muted/50 text-muted-foreground">
              <FileIcon className="size-6" />
            </div>
            <div className="space-y-1">
              <p className="font-medium text-foreground">
                {doc.fileName || `${doc.title}.pdf`}
              </p>
              <p className="text-sm text-muted-foreground">
                PDF files cannot be previewed in-app. Download the file to view
                it locally.
              </p>
            </div>
            <Button
              type="button"
              onClick={() => triggerDocumentDownload(doc.id)}
            >
              <DownloadIcon className="size-4" />
              Download PDF ({formatFileSize(doc.fileSize)})
            </Button>
          </div>
        ) : (
          <RichEditor
            key={doc.id}
            onUploadImage={handleUploadImage}
            onDebounceChange={handleEditorValueChange}
            onEditorReady={handleEditorReady}
            debounceDuration={300}
            initialValue={initialBody}
            className="px-2"
          />
        )}
      </div>

      <ConfirmDeleteDialog
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
        title={`Delete "${doc.title}"?`}
        description="This permanently deletes the document and any embedded images."
        busy={deleteDocument.isPending}
        onConfirm={handleDelete}
      />
    </>
  );
}
