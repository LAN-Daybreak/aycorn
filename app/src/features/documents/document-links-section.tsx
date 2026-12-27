import {
  ArrowLeftIcon,
  ArrowRightIcon,
  CornerDownRightIcon,
  CornerLeftUpIcon,
  Link2Icon,
  PlusIcon,
  type LucideIcon,
} from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import type {
  DocumentLinkNeighbor,
  DocumentLinksView,
} from "@/features/documents/document-types";
import { LinkNeighborChips } from "@/features/documents/document-links-section/link-neighbor-chips";
import { LinkDocumentPopover } from "@/features/documents/link-document-popover";
import { useDocumentLinkMutations } from "@/features/documents/queries/useDocumentLinkMutations";
import { useDocumentLinksQuery } from "@/features/documents/queries/useDocumentLinksQuery";

const LINK_GROUPS: {
  key: keyof DocumentLinksView;
  label: string;
  icon?: LucideIcon;
}[] = [
  { key: "previous", label: "Previous", icon: ArrowLeftIcon },
  { key: "next", label: "Next", icon: ArrowRightIcon },
  { key: "parents", label: "Parent", icon: CornerLeftUpIcon },
  { key: "subDocuments", label: "Sub-documents", icon: CornerDownRightIcon },
  { key: "outgoing", label: "Related & references" },
  { key: "backlinks", label: "Backlinks" },
];

export function DocumentLinksSection({
  projectId,
  documentId,
  onBeforeMutate,
  onNavigateDocument,
}: {
  projectId: number;
  documentId: number;
  onBeforeMutate?: () => Promise<boolean>;
  onNavigateDocument: (targetDocId: number, isNew?: boolean) => Promise<void> | void;
}) {
  const { data: links } = useDocumentLinksQuery(documentId, documentId > 0);
  const { deleteLink, createSubDocument, createNextDocument } =
    useDocumentLinkMutations(projectId);

  const handleUnlink = (item: DocumentLinkNeighbor) => {
    deleteLink.mutate(item.linkId, {
      onSuccess: () => {
        toast(`Unlinked "${item.title}"`);
      },
    });
  };

  const createAndOpen = async (
    create: () => Promise<{ id: number }>,
    message: string,
  ) => {
    try {
      if (onBeforeMutate && !(await onBeforeMutate())) return;
      const created = await create();
      toast(message);
      await onNavigateDocument(created.id, true);
    } catch {
      // The mutation's onError already toasted.
    }
  };

  const handleCreateSubDoc = () =>
    void createAndOpen(
      () =>
        createSubDocument.mutateAsync({
          parentDocumentId: documentId,
          insertReference: true,
        }),
      "Created sub-document and added reference",
    );

  const handleCreateNext = () =>
    void createAndOpen(
      () => createNextDocument.mutateAsync({ documentId }),
      "Created next document in chain",
    );

  const groups = links
    ? LINK_GROUPS.filter((group) => links[group.key].length > 0)
    : [];
  const hasChain = (links?.previous.length ?? 0) + (links?.next.length ?? 0) > 0;

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
          <Link2Icon className="size-3.5" />
          Linked documents
        </span>

        <div className="flex flex-wrap items-center gap-1">
          {!hasChain && (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-6 gap-1 px-2 text-xs text-muted-foreground hover:text-foreground"
              disabled={createNextDocument.isPending}
              onClick={handleCreateNext}
            >
              <ArrowRightIcon className="size-3" />
              Next in Chain
            </Button>
          )}
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="h-6 gap-1 px-2 text-xs text-muted-foreground hover:text-foreground"
            disabled={createSubDocument.isPending}
            onClick={handleCreateSubDoc}
          >
            <CornerDownRightIcon className="size-3" />
            Sub-document
          </Button>
          <LinkDocumentPopover
            projectId={projectId}
            documentId={documentId}
            align="end"
            trigger={
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="h-6 gap-1 px-2 text-xs"
              >
                <PlusIcon className="size-3" />
                Link Document
              </Button>
            }
          />
        </div>
      </div>

      {links && groups.length > 0 && (
        <div className="space-y-2 rounded-md border bg-muted/20 p-2.5">
          {groups.map(({ key, label, icon: Icon }) => (
            <div key={key} className="space-y-1">
              <p className="inline-flex items-center gap-1 text-[11px] font-medium uppercase tracking-wide text-muted-foreground">
                {Icon && <Icon className="size-3" />}
                {label}
              </p>
              <LinkNeighborChips
                items={links[key]}
                unlinkBusy={deleteLink.isPending}
                onOpenDocument={(id) => void onNavigateDocument(id)}
                onUnlink={handleUnlink}
              />
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
