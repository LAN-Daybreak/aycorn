import { useEffect, useMemo, useState } from "react";
import { CircleAlert } from "lucide-react";
import { toast } from "sonner";
import type { Stage } from "@/types/types";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { TaskMappingGrid } from "@/components/task-mapping-grid";
import { StageIcon } from "@/features/stage/stage-visual";
import { StageTypeBadge } from "@/features/workflows/details/stage-type-badge";
import { useWorkflowDetailsQuery } from "@/features/workflows/shared/queries/useWorkflows";
import { useProjectWorkflowMutation } from "@/features/settings/project-workflow/queries/useProjectWorkflow";

const stageName = (stage: Stage) =>
  stage.Name !== "" ? stage.Name : "Untitled stage";

export function SwitchWorkflowDialog({
  open,
  onOpenChange,
  projectId,
  currentWorkflowName,
  fromStages,
  target,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  projectId: number;
  currentWorkflowName: string;
  fromStages: Stage[];
  target: { ID: number; Name: string };
}) {
  const { data: targetWorkflow } = useWorkflowDetailsQuery(target.ID, {
    enabled: open,
  });
  const { switchWorkflow } = useProjectWorkflowMutation(projectId);

  const targetStages = useMemo(
    () => targetWorkflow?.Stages ?? [],
    [targetWorkflow?.Stages],
  );

  const withTasks = fromStages.filter((s) => s.TaskCount > 0);
  const orderedStages = [...withTasks, ...fromStages.filter((s) => s.TaskCount === 0)];
  const totalTaskCount = withTasks.reduce((sum, s) => sum + s.TaskCount, 0);

  const [mappings, setMappings] = useState<Record<number, number>>({});

  // Auto-prefill each source stage with a target stage of the same type.
  useEffect(() => {
    if (!open || targetStages.length === 0) return;
    setMappings((prev) => {
      if (Object.keys(prev).length > 0) return prev;
      const next: Record<number, number> = {};
      for (const from of withTasks) {
        const match = targetStages.find((t) => t.Type === from.Type);
        if (match) next[from.ID] = match.ID;
      }
      return next;
    });
  }, [open, targetStages, withTasks]);

  const allMapped = withTasks.every((s) => mappings[s.ID] !== undefined);

  const handleOpenChange = (next: boolean) => {
    if (!next) setMappings({});
    onOpenChange(next);
  };

  const handleConfirm = () => {
    const stageMappings: Record<string, number> = {};
    for (const [from, to] of Object.entries(mappings)) {
      stageMappings[from] = to;
    }

    switchWorkflow.mutate(
      { workflowId: target.ID, stageMappings },
      {
        onSuccess: (result) => {
          toast.success(
            `Switched to ${target.Name}. Moved ${result.success} task${
              result.success !== 1 ? "s" : ""
            }.`,
          );
          handleOpenChange(false);
        },
        onError: (err) =>
          toast.error(err.message || "Failed to switch workflow."),
      },
    );
  };

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent
        className="box-border flex-1 sm:max-w-2xl"
        onPointerDownOutside={(e) => e.preventDefault()}
      >
        <DialogHeader>
          <DialogTitle className="text-start sm:text-center">
            {currentWorkflowName} → {target.Name}
          </DialogTitle>
          <DialogDescription className="text-start sm:text-center">
            Route the{" "}
            <span className="font-bold">
              {totalTaskCount} task
              {totalTaskCount !== 1 ? "s" : ""}
            </span>{" "}
            currently in this project. Every stage that holds tasks must be
            mapped before you can switch.
          </DialogDescription>
        </DialogHeader>

        <TaskMappingGrid
          sources={orderedStages}
          destinations={targetStages}
          mappings={mappings}
          onChange={(fromId, toId) =>
            setMappings((prev) => ({ ...prev, [fromId]: toId }))
          }
          fromHeading={`From · ${currentWorkflowName}`}
          toHeading={`To · ${target.Name}`}
          selectPlaceholder="Choose a destination stage..."
          getLabel={stageName}
          renderIcon={(s) => <StageIcon stage={s} className="shrink-0" />}
          renderBadge={(s) => <StageTypeBadge type={s.Type} />}
        />

        <div className="flex items-start gap-2 rounded-md bg-muted/50 px-3 py-2 text-xs text-muted-foreground">
          <CircleAlert className="size-3.5 mt-0.5 shrink-0" />
          <span>You can map several stages to the same destination.</span>
        </div>

        <DialogFooter className="flex flex-row justify-end">
          <Button variant="outline" onClick={() => handleOpenChange(false)}>
            Cancel
          </Button>
          <Button
            disabled={!allMapped || switchWorkflow.isPending}
            onClick={handleConfirm}
          >
            Switch & move {totalTaskCount} task
            {totalTaskCount !== 1 ? "s" : ""}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
