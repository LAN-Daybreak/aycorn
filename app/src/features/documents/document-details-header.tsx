import type { Ref } from "react";
import { EditableHeader } from "@/components/EditableHeader";
import { RelativeTimeWithTooltip } from "@/components/relative-time-with-tooltip";
import { Badge } from "@/components/ui/badge";
import { DocumentTagPicker } from "@/features/documents/document-tag-picker";
import {
  formatFileSize,
  type DocumentDetail,
} from "@/features/documents/document-types";
import { stageBadgeClass } from "@/features/stage/stage-palette";

/** Editable title, outdated badge, tags, and file facts for an open document. */
export function DocumentDetailsHeader({
  doc,
  titleRef,
  onTitleBlur,
  tagsBusy,
  onChangeTagIds,
}: {
  doc: DocumentDetail;
  titleRef: Ref<HTMLHeadingElement>;
  onTitleBlur: () => void;
  tagsBusy: boolean;
  onChangeTagIds: (tagIds: number[]) => void;
}) {
  return (
    <>
      <EditableHeader
        ref={titleRef}
        value={doc.title}
        placeholder="Untitled Document"
        onBlur={onTitleBlur}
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
          busy={tagsBusy}
          onChangeTagIds={onChangeTagIds}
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
    </>
  );
}
