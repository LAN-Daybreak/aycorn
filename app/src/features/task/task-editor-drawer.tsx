import { useCallback, useContext, useMemo, useRef, useState } from "react";
import type { TRange } from "platejs";
import { UploadIcon } from "lucide-react";
import { Drawer, DrawerContent, DrawerTrigger } from "@/components/ui/drawer";
import { Skeleton } from "@/components/ui/skeleton";
import { ProjectContext } from "@/contexts/project-context";
import { DocumentLinkContext } from "@/features/documents/document-link-context";
import { DocumentSectionPickerDialog } from "@/features/documents/document-section-picker-dialog";
import { useTaskDocumentsQuery } from "@/features/documents/queries/useDocumentsQuery";
import { TaskDocumentModal } from "@/features/documents/task-document-modal";
import { useTaskDocumentDrop } from "@/features/documents/use-task-document-drop";
import { RichEditor } from "@/features/editor/rich-editor";
import type { EditableTaskNameHandle } from "@/features/task/header/editable-task-name";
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
  onOpenChange = () => {},
}: {
  children: React.ReactNode;
  onOpenChange?: (open: boolean) => void;
}) {
  const isMobile = useIsMobile();
  const [open, setOpen] = useState(false);
  const [propertiesOpen, setPropertiesOpen] = useState(true);
  const [openDoc, setOpenDoc] = useState<OpenDocumentTarget | null>(null);
  const [sectionPickerOpen, setSectionPickerOpen] = useState(false);
  const nameRef = useRef<EditableTaskNameHandle>(null);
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
    commitPendingBody,
    insertDocumentLink,
  } = useTaskEditorActions(Project.ID);

  const { isPending, isFetching, data } = useTaskBodyQuery(task.ID, open);
  const { data: linkedDocuments = [] } = useTaskDocumentsQuery(task.ID, open);

  const { isDragOver, dropZoneProps, importDocumentFiles, clearDragState } =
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

  // Closing the drawer commits pending title/body edits before the wrapper's
  // onOpenChange resets TaskContext on NewTaskEditorDrawer.
  const commitPendingEdits = () => {
    nameRef.current?.commit();
    commitPendingBody();
  };

  const hasOverlayOpen = openDoc !== null || sectionPickerOpen;
  const stage = Stages.find((s) => s.ID === task.Stage)!;

  const handleCloseDrawer = (nextOpen: boolean) => {
    if (!nextOpen) {
      commitPendingEdits();
      clearDragState();
      setOpenDoc(null);
      setSectionPickerOpen(false);
    }
    setOpen(nextOpen);
    onOpenChange(nextOpen);
    setPropertiesOpen(!isMobile || task.ID === 0);
    if (!nextOpen) resetEditor();
  };

  return (
    <>
      <Drawer
        handleOnly={!isMobile}
        repositionInputs={!isMobile}
        dismissible={!hasOverlayOpen}
        direction={isMobile ? "bottom" : "right"}
        open={open}
        onOpenChange={(nextOpen) => {
          if (!nextOpen && hasOverlayOpen) return;
          handleCloseDrawer(nextOpen);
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
            onCopyAsMarkdown={handleCopyAsMarkdown}
            onCopyAsPlainText={handleCopyAsPlainText}
            isEditorReady={editorReady}
            taskStage={stage}
          />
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
              {isDragOver && (
                <div
                  aria-hidden="true"
                  className="pointer-events-none absolute inset-0 z-20 flex flex-col items-center justify-center gap-2 bg-background/80 backdrop-blur-xs"
                >
                  <UploadIcon className="size-8 text-primary" />
                  <p className="text-sm font-medium text-foreground">
                    Drop .md file to attach &amp; link as document
                  </p>
                </div>
              )}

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

              {open &&
              (task.ID === 0 ||
                (data !== undefined && !isFetching && !isPending)) ? (
                <div data-vaul-no-drag>
                  <RichEditor
                    key={`${task.ID}-${open}`}
                    taskId={task.ID}
                    onDebounceChange={handleEditorValueChange}
                    onEditorReady={handleEditorReady}
                    onDropDocumentFiles={(files) =>
                      void importDocumentFiles(files, { allowPdf: false })
                    }
                    onOpenDocumentSectionPicker={(sel) => {
                      savedSelectionRef.current = sel;
                      setSectionPickerOpen(true);
                    }}
                    debounceDuration={250}
                    initialValue={data}
                  />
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
        onSelectDocument={(nextId) => openDocumentLink(nextId, null)}
        onInsertLink={(url, label) => insertDocumentLink(url, label)}
      />

      <DocumentSectionPickerDialog
        taskId={task.ID}
        open={open && sectionPickerOpen}
        onOpenChange={setSectionPickerOpen}
        onSelectLink={(url, label) => {
          insertDocumentLink(url, label, savedSelectionRef.current);
          savedSelectionRef.current = null;
        }}
      />
    </>
  );
}
