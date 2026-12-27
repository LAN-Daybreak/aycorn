import { useCallback, useContext, useMemo, useRef, useState } from "react";
import type { TRange } from "platejs";
import { Button } from "@/components/ui/button";
import { Drawer, DrawerContent, DrawerTrigger } from "@/components/ui/drawer";
import { Skeleton } from "@/components/ui/skeleton";
import { ProjectContext } from "@/contexts/project-context";
import { DocumentSectionPickerDialog } from "@/features/documents/document-section-picker-dialog";
import { useTaskDocumentsQuery } from "@/features/documents/queries/useDocumentsQuery";
import { TaskDocumentDropOverlay } from "@/features/documents/task-document-drop-overlay";
import { TaskDocumentModal } from "@/features/documents/task-document-modal";
import { useTaskDocumentDrop } from "@/features/documents/use-task-document-drop";
import { DocumentLinkContext } from "@/features/editor/document-link-context";
import { RichEditor } from "@/features/editor/rich-editor";
import { EditorSaveError } from "@/features/editor/editor-save-error";
import { TaskEditorHeader } from "@/features/task/header/task-editor-header";
import { TaskPropertiesCollapsible } from "@/features/task/task-properties-collapsible";
import { useTaskEditorActions } from "@/features/task/use-task-editor-actions";
import { useIsMobile } from "@/hooks/useMobile";
import { cn } from "@/lib/utils";
import { useTaskBodyQuery } from "@/queries/useTaskQuery";

type OpenDocumentTarget = {
  documentId: number;
  headingSlug: string | null;
  nonce: number;
};

export default function TaskEditorDrawer({
  children,
  autoFocus = false,
  onRetryCreate,
  onOpenChange = () => {},
}: {
  children: React.ReactNode;
  autoFocus?: boolean;
  onRetryCreate?: () => void;
  onOpenChange?: (open: boolean) => void;
}) {
  const isMobile = useIsMobile();
  const [open, setOpen] = useState(false);
  const [propertiesOpen, setPropertiesOpen] = useState(true);
  const [openDoc, setOpenDoc] = useState<OpenDocumentTarget | null>(null);
  const [sectionPickerOpen, setSectionPickerOpen] = useState(false);
  const savedSelectionRef = useRef<TRange | null>(null);
  const drawerBodyRef = useRef<HTMLDivElement>(null);

  const { Project, Stages } = useContext(ProjectContext);
  const {
    task,
    editorReady,
    handleTaskChanges,
    handleEditorValueChange,
    handleCopyAsMarkdown,
    handleCopyAsPlainText,
    handleEditorReady,
    resetEditor,
    nameRef,
    flushPendingSaves,
    saveFailed,
    insertDocumentLink,
    focusEditor,
  } = useTaskEditorActions(Project.ID, open);

  const { isFetching, isError, data, refetch } = useTaskBodyQuery(task.ID, open);
  const { data: linkedDocuments = [] } = useTaskDocumentsQuery(task.ID, open);

  const { isDragOver, dropZoneProps, attachDocumentFiles, clearDragState } =
    useTaskDocumentDrop({
      taskId: task.ID,
      projectId: Project.ID,
      containerRef: drawerBodyRef,
    });

  const openDocumentLink = useCallback(
    (documentId: number, headingSlug: string | null) => {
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

  const hasOverlayOpen = openDoc !== null || sectionPickerOpen;
  const stage = Stages.find((s) => s.ID === task.Stage)!;

  const handleCloseDrawer = async (nextOpen: boolean) => {
    if (!nextOpen) {
      // The new-task wrapper resets TaskContext on close. Don't release the
      // live title or body until both have been acknowledged.
      if (!(await flushPendingSaves())) return false;
      clearDragState();
      setOpenDoc(null);
      setSectionPickerOpen(false);
    }
    setOpen(nextOpen);
    onOpenChange(nextOpen);
    setPropertiesOpen(!isMobile || task.ID === 0);
    if (!nextOpen) resetEditor();
    return true;
  };

  return (
    <>
      <Drawer
        autoFocus={autoFocus}
        handleOnly={!isMobile}
        repositionInputs={!isMobile}
        dismissible={!hasOverlayOpen}
        direction={isMobile ? "bottom" : "right"}
        open={open}
        onOpenChange={(nextOpen) => {
          if (!nextOpen && hasOverlayOpen) return;
          void handleCloseDrawer(nextOpen);
        }}
      >
        <DrawerTrigger asChild>{children}</DrawerTrigger>
        <DrawerContent
          className="md:min-w-3xl p-0 overflow-x-visible box-border rounded-lg data-[vaul-drawer-direction=bottom]:h-[calc(100dvh-var(--header-height))] data-[vaul-drawer-direction=bottom]:max-h-dvh"
          onEscapeKeyDown={(e) => {
            if (hasOverlayOpen) e.preventDefault();
          }}
          onPointerDownOutside={(e) => {
            if (hasOverlayOpen) e.preventDefault();
          }}
          onInteractOutside={(e) => {
            if (hasOverlayOpen) e.preventDefault();
          }}
        >
          <TaskEditorHeader
            setOpen={handleCloseDrawer}
            flushPendingSaves={flushPendingSaves}
            onCopyAsMarkdown={handleCopyAsMarkdown}
            onCopyAsPlainText={handleCopyAsPlainText}
            isEditorReady={editorReady}
            taskStage={stage}
          />
          {saveFailed && <EditorSaveError onRetry={flushPendingSaves} />}
          <DocumentLinkContext.Provider value={documentLinkContextValue}>
            <div
              ref={drawerBodyRef}
              className={cn(
                "relative flex-1 min-h-0 overflow-y-auto",
                isDragOver && "bg-accent/20 ring-2 ring-inset ring-ring/60",
              )}
              data-vaul-no-drag
              onWheel={(e) => e.stopPropagation()}
              {...dropZoneProps}
            >
              {isDragOver && <TaskDocumentDropOverlay />}

              {task.ID > 0 && (
                <TaskPropertiesCollapsible
                  task={task}
                  stage={stage}
                  open={propertiesOpen}
                  onOpenChange={setPropertiesOpen}
                  onTaskChange={handleTaskChanges}
                  nameRef={nameRef}
                  headerClassName="mx-3 sm:mx-6 mt-3 sm:mt-6"
                  badgesClassName="mx-3 sm:mx-6"
                  contentClassName="mx-3 sm:mx-6 mb-2"
                />
              )}

              {open && data !== undefined && (editorReady || !isFetching) ? (
                <div data-vaul-no-drag>
                  <RichEditor
                    key={`${task.ID}-${open}`}
                    taskId={task.ID}
                    onDebounceChange={handleEditorValueChange}
                    onEditorReady={handleEditorReady}
                    onDropDocumentFiles={(files) =>
                      void attachDocumentFiles(files)
                    }
                    onOpenDocumentSectionPicker={(sel) => {
                      savedSelectionRef.current = sel;
                      setSectionPickerOpen(true);
                    }}
                    debounceDuration={250}
                    initialValue={data}
                  />
                </div>
              ) : onRetryCreate || isError ? (
                <div role="alert" className="flex items-center gap-3 px-6 py-4 text-sm">
                  {onRetryCreate ? "Failed to create task." : "Failed to load task body."}
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    onClick={onRetryCreate ?? (() => void refetch())}
                  >
                    Retry
                  </Button>
                </div>
              ) : (
                <div className="flex w-full flex-col gap-2 py-4 px-8">
                  <Skeleton className="h-4 w-full" />
                  <Skeleton className="h-4 w-full" />
                  <Skeleton className="h-4 w-3/4" />
                </div>
              )}
            </div>
          </DocumentLinkContext.Provider>
        </DrawerContent>
      </Drawer>

      <TaskDocumentModal
        projectId={Project.ID}
        documentId={openDoc?.documentId ?? null}
        headingSlug={openDoc?.headingSlug ?? null}
        scrollNonce={openDoc?.nonce ?? 0}
        linkedDocuments={linkedDocuments}
        open={open && openDoc !== null}
        onOpenChange={(nextOpen) => {
          if (!nextOpen) setOpenDoc(null);
        }}
        onOpenDocument={openDocumentLink}
        onInsertLink={(url, label) =>
          insertDocumentLink(url, label, { focus: false })
        }
        onDropDocumentFiles={(files) => void attachDocumentFiles(files)}
        onRestoreFocus={() => focusEditor()}
      />

      <DocumentSectionPickerDialog
        taskId={task.ID}
        open={open && sectionPickerOpen}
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
    </>
  );
}
