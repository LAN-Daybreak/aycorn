import { useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import type { TRange } from "platejs";
import { toast } from "sonner";
import { Skeleton } from "@/components/ui/skeleton";
import { ProjectContext } from "@/contexts/project-context";
import { DocumentSectionPickerDialog } from "@/features/documents/document-section-picker-dialog";
import { useTaskDocumentsQuery } from "@/features/documents/queries/useDocumentsQuery";
import { TaskDocumentDropOverlay } from "@/features/documents/task-document-drop-overlay";
import type { TaskDocumentViewerHandle } from "@/features/documents/task-document-viewer-body";
import { TaskDocumentSplitPane } from "@/features/documents/task-document-split-pane";
import { useTaskDocumentDrop } from "@/features/documents/use-task-document-drop";
import { EditorSaveError } from "@/features/editor/editor-save-error";
import { DocumentLinkContext } from "@/features/editor/document-link-context";
import { RichEditor } from "@/features/editor/rich-editor";
import { useProjectDetailsQuery } from "@/features/projects/queries/useProjects";
import { EMPTY_FILTERS } from "@/features/task-filters/task-filters";
import { TaskActionsMenu } from "@/features/task/header/task-actions-menu";
import TaskTypeBadge from "@/features/task/properties/task-type-badge";
import { TaskPropertiesCollapsible } from "@/features/task/task-properties-collapsible";
import { useTaskEditorActions } from "@/features/task/use-task-editor-actions";
import { WorkflowStageChip } from "@/features/workflows/shared/workflow-stage-chip";
import { cn } from "@/lib/utils";

type OpenDocumentTarget = {
  documentId: number;
  headingSlug: string | null;
  nonce: number;
};

export function TaskPage({ projectId }: { projectId: number }) {
  const {
    SetProject,
    SetWorkflow,
    SetStages,
    SetChecklists,
    SetTasks,
    Stages,
  } = useContext(ProjectContext);
  const [propertiesOpen, setPropertiesOpen] = useState(true);
  const [openDoc, setOpenDoc] = useState<OpenDocumentTarget | null>(null);
  const [sectionPickerOpen, setSectionPickerOpen] = useState(false);
  const savedSelectionRef = useRef<TRange | null>(null);
  const containerRef = useRef<HTMLDivElement>(null);
  const splitPaneRef = useRef<HTMLElement>(null);
  const viewerRef = useRef<TaskDocumentViewerHandle>(null);

  const {
    task,
    deleteTask,
    editorReady,
    nameRef,
    flushPendingSaves,
    saveFailed,
    handleTaskChanges,
    handleEditorValueChange,
    handleCopyAsMarkdown,
    handleCopyAsPlainText,
    handleEditorReady,
    insertDocumentLink,
    focusEditor,
  } = useTaskEditorActions(projectId);

  const { isPending, isFetching, data } = useProjectDetailsQuery(
    projectId,
    EMPTY_FILTERS,
    true,
  );
  const { data: linkedDocuments = [] } = useTaskDocumentsQuery(task.ID);

  const { isDragOver, dropZoneProps, attachDocumentFiles } =
    useTaskDocumentDrop({
      taskId: task.ID,
      projectId,
      containerRef,
    });

  useEffect(() => {
    if (data && !isPending && !isFetching) {
      SetTasks(data.Tasks);
      SetChecklists(data.Checklists);
      SetProject(data.Project);
      SetWorkflow(data.Workflow);
      SetStages(data.Stages);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data, isFetching, isPending]);

  const openDocumentLink = useCallback(
    async (documentId: number, headingSlug: string | null) => {
      if (viewerRef.current && !(await viewerRef.current.flushPendingSaves())) return;
      setOpenDoc((prev) => ({
        documentId,
        headingSlug,
        nonce: (prev?.nonce ?? 0) + 1,
      }));
    },
    [],
  );

  const documentLinkContextValue = useMemo(
    () => ({ openDocumentLink }),
    [openDocumentLink],
  );

  // Below `lg` the pane stacks under the task body; bring it into view.
  const openDocNonce = openDoc?.nonce;
  useEffect(() => {
    if (openDocNonce === undefined) return;
    if (window.matchMedia("(min-width: 64rem)").matches) return;
    splitPaneRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
  }, [openDocNonce]);

  const stage = Stages.find((s) => s.ID === task.Stage);

  const handleDelete = async () => {
    if (!(await flushPendingSaves())) return;
    const taskName = task.Name === "" ? "Untitled Task" : task.Name;
    deleteTask.mutate(task.ID, {
      onSuccess: () => {
        toast(`Deleted '${taskName}'`);
        window.history.back();
      },
      onError: () => toast.error(`Failed deleting '${taskName}'`),
    });
  };

  if (isPending) {
    return (
      <div className="flex flex-col gap-4 p-3 sm:p-6 max-w-4xl w-full">
        <Skeleton className="h-8 w-2/3" />
        <Skeleton className="h-4 w-full" />
        <Skeleton className="h-4 w-full" />
        <Skeleton className="h-4 w-3/4" />
      </div>
    );
  }

  return (
    <DocumentLinkContext.Provider value={documentLinkContextValue}>
      <div
        ref={containerRef}
        className={cn(
          "relative w-full rounded-lg border-2 border-transparent transition-colors",
          isDragOver && "border-dashed border-ring bg-accent/20",
        )}
        {...dropZoneProps}
      >
        {isDragOver && <TaskDocumentDropOverlay className="rounded-lg" />}

        <div
          className={cn(
            "w-full",
            openDoc
              ? "grid grid-cols-1 gap-4 lg:grid-cols-2 items-start"
              : "flex flex-col gap-2",
          )}
        >
          <div className="flex min-w-0 flex-col gap-2 w-full">
            {saveFailed && <EditorSaveError onRetry={flushPendingSaves} />}
            <TaskPropertiesCollapsible
              nameRef={nameRef}
              task={task}
              stage={stage}
              open={propertiesOpen}
              onOpenChange={setPropertiesOpen}
              onTaskChange={handleTaskChanges}
              contentClassName="my-2"
              headerActions={
                <TaskActionsMenu
                  task={task}
                  projectId={projectId}
                  onDelete={handleDelete}
                  flushPendingSaves={flushPendingSaves}
                  onCopyAsMarkdown={handleCopyAsMarkdown}
                  onCopyAsPlainText={handleCopyAsPlainText}
                  isEditorReady={editorReady}
                  triggerClassName="shrink-0 self-start"
                />
              }
              leadingBadges={
                <>
                  <TaskTypeBadge type={task.Type} />
                  {stage && (
                    <WorkflowStageChip className="rounded-full" stage={stage} />
                  )}
                </>
              }
            />

            <RichEditor
              key={task.ID}
              taskId={task.ID}
              onDebounceChange={handleEditorValueChange}
              onEditorReady={handleEditorReady}
              onDropDocumentFiles={(files) => void attachDocumentFiles(files)}
              onOpenDocumentSectionPicker={(sel) => {
                savedSelectionRef.current = sel;
                setSectionPickerOpen(true);
              }}
              debounceDuration={250}
              initialValue={task.Body && task.Body.length > 0 ? task.Body : []}
              className="px-2"
            />
          </div>

          {openDoc && (
            <TaskDocumentSplitPane
              ref={splitPaneRef}
              viewerRef={viewerRef}
              projectId={projectId}
              documentId={openDoc.documentId}
              headingSlug={openDoc.headingSlug}
              scrollNonce={openDoc.nonce}
              linkedDocuments={linkedDocuments}
              onOpenDocument={openDocumentLink}
              onInsertLink={(url, label) =>
                insertDocumentLink(url, label, { focus: false })
              }
              onDropDocumentFiles={(files) => void attachDocumentFiles(files)}
              onClose={() => setOpenDoc(null)}
            />
          )}
        </div>
      </div>

      <DocumentSectionPickerDialog
        taskId={task.ID}
        open={sectionPickerOpen}
        onOpenChange={setSectionPickerOpen}
        onSelectLink={(url, label) => {
          insertDocumentLink(url, label, {
            savedSelection: savedSelectionRef.current,
            focus: false,
          });
          savedSelectionRef.current = null;
        }}
        onRestoreFocus={() => focusEditor(savedSelectionRef.current)}
      />
    </DocumentLinkContext.Provider>
  );
}
