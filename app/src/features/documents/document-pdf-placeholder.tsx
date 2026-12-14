import { DownloadIcon, FileIcon, Trash2Icon } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  formatFileSize,
  triggerDocumentDownload,
  type DocumentDetail,
} from "@/features/documents/document-types";
import { cn } from "@/lib/utils";

/** Stands in for a PDF body, which is downloaded rather than previewed. */
export function DocumentPdfPlaceholder({
  doc,
  onDelete,
  className,
}: {
  doc: DocumentDetail;
  onDelete?: () => void;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex flex-col items-center justify-center gap-4 px-6 text-center",
        className,
      )}
    >
      <div className="flex size-12 items-center justify-center rounded-full border bg-muted/50 text-muted-foreground">
        <FileIcon className="size-6" />
      </div>
      <div className="space-y-1">
        <p className="font-medium text-foreground">{doc.fileName}</p>
        <p className="text-sm text-muted-foreground">
          PDF files cannot be previewed in-app. Download the file to view it
          locally.
        </p>
      </div>
      <div className="flex flex-wrap items-center justify-center gap-2">
        <Button type="button" onClick={() => triggerDocumentDownload(doc.id)}>
          <DownloadIcon className="size-4" />
          Download PDF ({formatFileSize(doc.fileSize)})
        </Button>
        {onDelete && (
          <Button
            type="button"
            variant="outline"
            className="text-destructive hover:text-destructive"
            onClick={onDelete}
          >
            <Trash2Icon className="size-4" />
            Delete
          </Button>
        )}
      </div>
    </div>
  );
}
