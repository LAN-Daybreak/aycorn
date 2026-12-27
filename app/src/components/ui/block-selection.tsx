import { DndPlugin } from "@platejs/dnd";
import { useBlockSelectable, useBlockSelected } from "@platejs/selection/react";
import { type PlateElementProps, usePluginOption } from "platejs/react";

import { blockSelectionVariants } from "@/components/ui/block-selection-variants";

export function BlockSelection(props: PlateElementProps) {
  const { props: selectableProps } = useBlockSelectable();
  const isBlockSelected = useBlockSelected();
  const isDragging = usePluginOption(DndPlugin, "isDragging");

  if (
    !selectableProps.className ||
    props.plugin.key === "tr" ||
    props.plugin.key === "table"
  )
    return null;

  return (
    <div
      className={blockSelectionVariants({
        active: isBlockSelected && !isDragging,
      })}
      data-slot="block-selection"
    />
  );
}
