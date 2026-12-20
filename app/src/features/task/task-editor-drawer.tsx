import { useContext, useRef, useState } from "react";
import { Drawer, DrawerContent, DrawerTrigger } from "@/components/ui/drawer";
import { Skeleton } from "@/components/ui/skeleton";
import { ProjectContext } from "@/contexts/project-context";
import { useIsMobile } from "@/hooks/useMobile";
import { useTaskBodyQuery } from "@/queries/useTaskQuery";
import { RichEditor } from "@/features/editor/rich-editor";
import { TaskEditorHeader } from "@/features/task/header/task-editor-header";
import type { EditableTaskNameHandle } from "@/features/task/header/editable-task-name";
import { useTaskEditorActions } from "@/features/task/use-task-editor-actions";
import { TaskPropertiesCollapsible } from "@/features/task/task-properties-collapsible";

export default function TaskEditorDrawer({
  children,
  autoFocus = false,
  onOpenChange = () => {},
}: {
  children: React.ReactNode;
  autoFocus?: boolean;
  onOpenChange?: (open: boolean) => void;
}) {
  const isMobile = useIsMobile();
  const [open, setOpen] = useState(false);
  const [propertiesOpen, setPropertiesOpen] = useState(true);
  const nameRef = useRef<EditableTaskNameHandle>(null);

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
  } = useTaskEditorActions(Project.ID);

  const { isPending, isFetching, data } = useTaskBodyQuery(task.ID, open);

  // Closing the drawer commits pending title/body edits before the wrapper's
  // onOpenChange resets TaskContext on NewTaskEditorDrawer.
  const commitPendingEdits = () => {
    nameRef.current?.commit();
    commitPendingBody();
  };

  const stage = Stages.find((s) => s.ID === task.Stage)!;

  return (
    <Drawer
      autoFocus={autoFocus}
      handleOnly={!isMobile}
      repositionInputs={!isMobile}
      direction={isMobile ? "bottom" : "right"}
      open={open}
      onOpenChange={(nextOpen) => {
        if (!nextOpen) commitPendingEdits();
        setOpen(nextOpen);
        onOpenChange(nextOpen);
        setPropertiesOpen(!isMobile || task.ID === 0);
        if (!nextOpen) resetEditor();
      }}
    >
      <DrawerTrigger asChild>{children}</DrawerTrigger>
      <DrawerContent className="md:min-w-3xl p-0 overflow-x-visible box-border rounded-lg data-[vaul-drawer-direction=bottom]:h-[calc(100dvh-var(--header-height))] data-[vaul-drawer-direction=bottom]:max-h-dvh">
        <TaskEditorHeader
          setOpen={setOpen}
          onCopyAsMarkdown={handleCopyAsMarkdown}
          onCopyAsPlainText={handleCopyAsPlainText}
          isEditorReady={editorReady}
          taskStage={stage}
        />
        <div
          className="flex-1 min-h-0 overflow-y-auto"
          data-vaul-no-drag
          onWheel={(e) => e.stopPropagation()}
        >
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
          (task.ID === 0 || (data !== undefined && !isFetching && !isPending)) ? (
            <div data-vaul-no-drag>
              <RichEditor
                key={`${task.ID}-${open}`}
                taskId={task.ID}
                onDebounceChange={handleEditorValueChange}
                onEditorReady={handleEditorReady}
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
      </DrawerContent>
    </Drawer>
  );
}
