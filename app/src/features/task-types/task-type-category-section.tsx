import React, { useState } from "react";
import { MoreHorizontal, Plus, Trash2Icon } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { CollapsibleGroupSection } from "@/components/collapsible-group-section";
import { DeleteTaskTypeCategoryDialog } from "@/features/task-types/delete-task-type-category-dialog";
import { useTaskTypeCategoryMutation } from "@/features/task-types/queries/useTaskTypes";
import { useTaskTypeMutation } from "@/features/task-types/queries/useTaskTypes";
import type { TaskTypeCategory, TaskTypeGlobal } from "@/types/types";

type Props = {
  category: TaskTypeCategory;
  allCategories: TaskTypeCategory[];
  types: TaskTypeGlobal[];
  isDropTarget: boolean;
  collapsed: boolean;
  onToggleCollapsed: () => void;
  onExpand: () => void;
  renderTypeCard: (type: TaskTypeGlobal) => React.ReactNode;
};

export function TaskTypeCategorySection({
  category,
  allCategories,
  types,
  isDropTarget,
  collapsed,
  onToggleCollapsed,
  onExpand,
  renderTypeCard,
}: Props) {
  const [deleteOpen, setDeleteOpen] = useState(false);

  const { updateCategory } = useTaskTypeCategoryMutation();
  const { createTaskType } = useTaskTypeMutation();

  const handleCreateType = () => {
    createTaskType.mutate(
      { Category: category.ID },
      { onError: () => toast.error("Failed to create type.") },
    );
    if (collapsed) onExpand();
  };

  return (
    <>
      <CollapsibleGroupSection
        sortableId={`cat-${category.ID}`}
        sortableData={{ type: "category", categoryId: category.ID }}
        name={category.Name}
        displayName={category.Name !== "" ? category.Name : "Untitled Category"}
        placeholder="Untitled Category"
        isDefault={category.IsDefault}
        count={types.length}
        isDropTarget={isDropTarget}
        collapsed={collapsed}
        onToggleCollapsed={onToggleCollapsed}
        onSaveName={(name) =>
          updateCategory.mutate(
            { id: category.ID, name },
            { onError: () => toast.error("Failed to rename category.") },
          )
        }
        dragAriaLabel="Drag to reorder category"
        collapseAriaLabel={collapsed ? "Expand category" : "Collapse category"}
        emptyMessage="No types in this category."
        actions={
          <>
            <Button
              variant="ghost"
              size="icon"
              className="size-7"
              onClick={handleCreateType}
              disabled={createTaskType.isPending}
              aria-label="Add type to category"
            >
              <Plus className="size-4" />
            </Button>

            {!category.IsDefault && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="size-7"
                    aria-label="Category options"
                  >
                    <MoreHorizontal className="size-4" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem
                    variant="destructive"
                    onClick={() => setDeleteOpen(true)}
                  >
                    <Trash2Icon />
                    Delete
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </>
        }
      >
        {!collapsed &&
          types.map((type) => (
            <React.Fragment key={type.ID}>{renderTypeCard(type)}</React.Fragment>
          ))}
      </CollapsibleGroupSection>

      <DeleteTaskTypeCategoryDialog
        category={category}
        allCategories={allCategories}
        typeCount={types.length}
        open={deleteOpen}
        onOpenChange={setDeleteOpen}
      />
    </>
  );
}
