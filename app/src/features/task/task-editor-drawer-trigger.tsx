import { lazy, Suspense, useContext, useRef, useState } from "react";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerTitle,
  DrawerTrigger,
} from "@/components/ui/drawer";
import { Skeleton } from "@/components/ui/skeleton";
import { TaskContext } from "@/contexts/task-context";
import type { TaskEditorOverlay } from "@/features/task/task-editor-drawer";
import { useIsMobile } from "@/hooks/useMobile";

const TaskEditorDrawerContent = lazy(
  () => import("@/features/task/task-editor-drawer"),
);

export default function TaskEditorDrawer({
  children,
  autoFocus = false,
  onOpenChange,
  onRetryCreate,
}: {
  children: React.ReactNode;
  autoFocus?: boolean;
  onRetryCreate?: () => void;
  onOpenChange?: (open: boolean) => void;
}) {
  const isMobile = useIsMobile();
  const { state: task } = useContext(TaskContext);
  // null skips the import. Once loaded, keep the editor mounted through
  // close so pending saves and the exit animation can finish.
  const [open, setOpen] = useState<boolean | null>(null);
  const [propertiesOpen, setPropertiesOpen] = useState(true);
  const [overlay, setOverlay] = useState<TaskEditorOverlay>(null);
  const editorOpenChangeRef = useRef<(open: boolean) => Promise<boolean>>(null);

  const handleOpenChange = (nextOpen: boolean) => {
    // A dismissal during loading must not mount a closed editor later.
    setOpen(!nextOpen && !editorOpenChangeRef.current ? null : nextOpen);
    setPropertiesOpen(!isMobile || task.ID === 0);
    onOpenChange?.(nextOpen);
  };

  return (
    <Drawer
      autoFocus={autoFocus}
      handleOnly={!isMobile}
      repositionInputs={!isMobile}
      dismissible={overlay === null}
      direction={isMobile ? "bottom" : "right"}
      open={open ?? false}
      onOpenChange={(nextOpen) => {
        if (!nextOpen && overlay !== null) return;
        // Let the loaded editor commit changes before the parent resets the task.
        void (editorOpenChangeRef.current ?? handleOpenChange)(nextOpen);
      }}
    >
      <DrawerTrigger asChild>{children}</DrawerTrigger>
      {open !== null && (
        <Suspense
          fallback={
            <DrawerContent
              className="md:min-w-3xl p-6"
              onCloseAutoFocus={(event) => {
                // The real drawer takes focus when it replaces this placeholder.
                if (editorOpenChangeRef.current) event.preventDefault();
              }}
            >
              <DrawerTitle className="sr-only">Task editor</DrawerTitle>
              <DrawerDescription className="sr-only">
                Loading task
              </DrawerDescription>
              <Skeleton className="h-8 w-2/3" />
              <Skeleton className="h-48 w-full" />
            </DrawerContent>
          }
        >
          <TaskEditorDrawerContent
            ref={editorOpenChangeRef}
            open={open}
            onRetryCreate={onRetryCreate}
            onOpenChange={handleOpenChange}
            propertiesOpen={propertiesOpen}
            setPropertiesOpen={setPropertiesOpen}
            overlay={overlay}
            setOverlay={setOverlay}
          />
        </Suspense>
      )}
    </Drawer>
  );
}
