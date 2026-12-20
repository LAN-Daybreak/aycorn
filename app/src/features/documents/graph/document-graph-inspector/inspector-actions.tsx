import { useNavigate } from "@tanstack/react-router";
import {
  CornerDownRightIcon,
  Link2Icon,
  Maximize2Icon,
  PanelRightOpenIcon,
  PlusIcon,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { LinkDocumentPopover } from "@/features/documents/link-document-popover";
import { useDocumentLinkMutations } from "@/features/documents/queries/useDocumentLinkMutations";

/** Inspector footer: open the document, or grow the graph from it. */
export function InspectorActions({
  projectId,
  documentId,
  onCreated,
  onOpenEditor,
}: {
  projectId: number;
  documentId: number;
  onCreated: (docId: number) => void;
  onOpenEditor: (docId: number, isNew?: boolean) => void;
}) {
  const navigate = useNavigate();
  const { createNextDocument, createSubDocument } =
    useDocumentLinkMutations(projectId);

  const openCreated = (createdId: number, message: string) => {
    toast(message);
    onCreated(createdId);
    onOpenEditor(createdId, true);
  };

  const handleCreateNext = () =>
    createNextDocument.mutate(
      { documentId },
      {
        onSuccess: (created) =>
          openCreated(created.id, "Created next document in chain"),
      },
    );

  const handleCreateSub = () =>
    createSubDocument.mutate(
      { parentDocumentId: documentId, insertReference: true },
      {
        onSuccess: (created) => openCreated(created.id, "Created sub-document"),
      },
    );

  return (
    <div className="space-y-1.5 border-t bg-muted/20 p-2.5">
      <div className="grid grid-cols-2 gap-1.5">
        <Button
          type="button"
          size="sm"
          className="h-7 gap-1 text-xs"
          onClick={() => onOpenEditor(documentId)}
        >
          <PanelRightOpenIcon className="size-3.5" />
          Open Editor
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 gap-1 text-xs"
          onClick={() =>
            void navigate({
              to: "/document/$documentId",
              params: { documentId: String(documentId) },
            })
          }
        >
          <Maximize2Icon className="size-3.5" />
          Full Screen
        </Button>
      </div>

      <div className="flex flex-wrap gap-1.5">
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 flex-1 gap-1 px-2 text-xs"
          disabled={createNextDocument.isPending}
          onClick={handleCreateNext}
        >
          <PlusIcon className="size-3" />
          Next in Chain
        </Button>
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="h-7 flex-1 gap-1 px-2 text-xs"
          disabled={createSubDocument.isPending}
          onClick={handleCreateSub}
        >
          <CornerDownRightIcon className="size-3" />
          Sub-doc
        </Button>
        <LinkDocumentPopover
          projectId={projectId}
          documentId={documentId}
          align="end"
          trigger={
            <Button
              type="button"
              size="sm"
              variant="outline"
              className="h-7 gap-1 px-2 text-xs"
            >
              <Link2Icon className="size-3" />
              Link to...
            </Button>
          }
        />
      </div>
    </div>
  );
}
