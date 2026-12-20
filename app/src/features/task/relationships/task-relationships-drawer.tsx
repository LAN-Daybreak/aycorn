import { useContext, useMemo, useState } from "react";
import {
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
} from "@/components/ui/drawer";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import { Skeleton } from "@/components/ui/skeleton";
import { Button } from "@/components/ui/button";
import { LinkIcon, PlusIcon, SearchIcon } from "lucide-react";
import { ProjectContext } from "@/contexts/project-context";
import { TaskContext } from "@/contexts/task-context";
import { useTaskDocumentsQuery } from "@/features/documents/queries/useDocumentsQuery";
import { useTaskDocumentMutations } from "@/features/documents/queries/useTaskDocumentMutations";
import { SelectProjectDocumentPopover } from "@/features/documents/select-project-document-popover";
import { TaskLinkedDocumentsSection } from "@/features/documents/task-linked-documents-section";
import {
  useTaskRelationshipsQuery,
  useCreateTaskRelationshipMutation,
} from "@/features/task/relationships/queries/useTaskRelationships";
import {
  groupRelationshipsByType,
  toRelationshipSections,
} from "@/features/task/relationships/relationships-grouping";
import { RelationshipCategorySection } from "@/features/task/relationships/task-relationships-drawer/relationship-category";
import { SelectRelationshipTask } from "@/features/task/relationships/select-relationship-task";
import { SelectRelationshipTypeAndDirection } from "@/features/task/relationships/select-relationship-type-and-direction";
import type { TaskWithProject } from "@/types/types";

type NewRelState =
  | null
  | { step: "category" }
  | { step: "task"; typeId: number; direction: "from" | "to" }
  | { step: "document" };

export function TaskRelationshipsDrawer({
  onCloseDrawer,
}: {
  onCloseDrawer?: () => void;
} = {}) {
  const { Project } = useContext(ProjectContext);
  const { state: task } = useContext(TaskContext);
  const { data, isLoading } = useTaskRelationshipsQuery(task.ID);
  const { data: linkedDocs = [], isLoading: docsLoading } =
    useTaskDocumentsQuery(task.ID);
  const createRelationship = useCreateTaskRelationshipMutation();
  const { linkDocument } = useTaskDocumentMutations(Project.ID);

  const [newRelState, setNewRelState] = useState<NewRelState>(null);
  const [search, setSearch] = useState("");

  const filteredRelationships = useMemo(() => {
    const query = search.trim().toLowerCase();
    if (!query) return data ?? [];
    return (data ?? []).filter((rel) =>
      rel.Other.Name.toLowerCase().includes(query),
    );
  }, [data, search]);

  const filteredDocuments = useMemo(() => {
    const query = search.trim().toLowerCase();
    if (!query) return linkedDocs;
    return linkedDocs.filter(
      (doc) =>
        doc.title.toLowerCase().includes(query) ||
        doc.fileName.toLowerCase().includes(query) ||
        doc.tags.some((t) => t.name.toLowerCase().includes(query)),
    );
  }, [linkedDocs, search]);

  const categories = toRelationshipSections(
    groupRelationshipsByType(filteredRelationships),
  );

  const allLinkedDocIds = useMemo(
    () => linkedDocs.map((d) => d.id),
    [linkedDocs],
  );
  const excludeDocIds = useMemo(
    () => new Set(allLinkedDocIds),
    [allLinkedDocIds],
  );

  // IDs of tasks already linked with the selected type+direction (for dedup),
  // plus the current task itself so it can't be linked to itself.
  const newRelExcludeIds = useMemo(() => {
    if (!newRelState || newRelState.step !== "task") return new Set<number>();
    const { typeId, direction } = newRelState;
    const excluded = new Set<number>([task.ID]);
    for (const rel of data ?? []) {
      if (rel.Type.ID === typeId && rel.Direction === direction) {
        excluded.add(rel.Other.ID);
      }
    }
    return excluded;
  }, [newRelState, data, task.ID]);

  const handleCategorySelect = (typeId: number, direction: "from" | "to") => {
    setNewRelState({ step: "task", typeId, direction });
  };

  const handleNewTaskSelect = (selectedTask: TaskWithProject) => {
    if (!newRelState || newRelState.step !== "task") return;
    const { typeId, direction } = newRelState;
    const fromTaskId = direction === "from" ? task.ID : selectedTask.ID;
    const toTaskId = direction === "from" ? selectedTask.ID : task.ID;
    createRelationship.mutate({ fromTaskId, toTaskId, typeId });
    setNewRelState(null);
  };

  const totalLinks = (data?.length ?? 0) + linkedDocs.length;
  const isBusyLoading = isLoading || docsLoading;
  const hasVisibleContent =
    categories.length > 0 || filteredDocuments.length > 0;

  return (
    <DrawerContent className="sm:min-w-2xl p-4 gap-4">
      <DrawerHeader className="p-0 shrink-0">
        <DrawerTitle className="flex gap-2 items-center">
          <LinkIcon className="size-4 stroke-muted-foreground" />
          Links
        </DrawerTitle>
        <DrawerDescription className="text-start">
          View and edit linked tasks and documents
        </DrawerDescription>
      </DrawerHeader>
      <div className="flex flex-col gap-2 flex-1 min-h-0">
        <div className="flex gap-2 shrink-0">
          <InputGroup>
            <InputGroupInput
              placeholder="Search linked tasks & documents..."
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
            <InputGroupAddon>
              <SearchIcon />
            </InputGroupAddon>
            <InputGroupAddon align="inline-end">
              {totalLinks} link{totalLinks === 1 ? "" : "s"}
            </InputGroupAddon>
          </InputGroup>

          {newRelState?.step === "task" ? (
            <SelectRelationshipTask
              open={true}
              onOpenChange={(open) => {
                if (!open) setNewRelState(null);
              }}
              excludeTaskIds={newRelExcludeIds}
              onSelect={handleNewTaskSelect}
              trigger={
                <Button className="hover:cursor-pointer">
                  <PlusIcon />
                  Add
                </Button>
              }
            />
          ) : newRelState?.step === "document" ? (
            <SelectProjectDocumentPopover
              projectId={Project.ID}
              taskId={task.ID}
              open={true}
              onOpenChange={(open) => {
                if (!open) setNewRelState(null);
              }}
              excludeDocumentIds={excludeDocIds}
              onSelectDocument={(doc) => {
                linkDocument.mutate({ taskId: task.ID, documentId: doc.id });
                setNewRelState(null);
              }}
              trigger={
                <Button className="hover:cursor-pointer">
                  <PlusIcon />
                  Add
                </Button>
              }
            />
          ) : (
            <SelectRelationshipTypeAndDirection
              open={newRelState?.step === "category"}
              onOpenChange={(open) =>
                setNewRelState(open ? { step: "category" } : null)
              }
              onSelect={handleCategorySelect}
              onSelectDocument={
                Project.ID > 0 && task.ID > 0
                  ? () => setNewRelState({ step: "document" })
                  : undefined
              }
              trigger={
                <Button className="hover:cursor-pointer">
                  <PlusIcon />
                  Link
                </Button>
              }
            />
          )}
        </div>
        <div
          className="flex flex-col gap-3 overflow-y-auto -mr-2 pr-2"
          onWheel={(e) => e.stopPropagation()}
        >
          {isBusyLoading ? (
            <div className="flex flex-col gap-2">
              <Skeleton className="h-6 w-32" />
              <Skeleton className="h-14 w-full" />
              <Skeleton className="h-14 w-full" />
            </div>
          ) : !hasVisibleContent ? (
            <div className="flex flex-col items-center justify-center gap-2 rounded-lg border border-dashed py-12 text-muted-foreground">
              <LinkIcon className="size-6" />
              <p className="text-sm">
                {search.trim()
                  ? "No matching linked tasks or documents"
                  : "No links yet"}
              </p>
            </div>
          ) : (
            <>
              {filteredDocuments.length > 0 && (
                <TaskLinkedDocumentsSection
                  projectId={Project.ID}
                  taskId={task.ID}
                  documents={filteredDocuments}
                  allLinkedDocumentIds={allLinkedDocIds}
                  onAfterOpenDocument={onCloseDrawer}
                />
              )}
              {categories.map((category) => (
                <RelationshipCategorySection
                  key={category.key}
                  category={category}
                />
              ))}
            </>
          )}
        </div>
      </div>
    </DrawerContent>
  );
}
