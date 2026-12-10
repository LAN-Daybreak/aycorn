import { useEffect, useEffectEvent, useRef, useState } from "react";
import { type Value } from "platejs";
import { Plate, usePlateEditor } from "platejs/react";
import type { PlateEditor } from "platejs/react";

import { Editor, EditorContainer } from "@/components/ui/editor";
import {
  BASE_EDITOR_PLUGINS,
  DESKTOP_EDITOR_PLUGINS,
} from "@/features/editor/editor-plugins";
import { stripTransientEditorNodes } from "@/features/editor/sanitize-editor-value";
import { useDebounce } from "@/hooks/use-debounce";
import { useIsMobile } from "@/hooks/useMobile";
import { cn } from "@/lib/utils";

const DEFAULT_VALUE = [{ type: "p", children: [{ text: "" }] }];

export function RichEditor({
  initialValue = DEFAULT_VALUE,
  onDebounceChange,
  onEditorReady,
  debounceDuration = 250,
  className = "",
}: {
  initialValue?: Value;
  onDebounceChange?: (value: Value) => void;
  onEditorReady?: (editor: PlateEditor) => void;
  debounceDuration?: number;
  className?: string;
}) {
  const isMobile = useIsMobile();
  // A body saved before transient nodes were stripped on save could still
  // hold a dangling slash/emoji combobox; never mount one.
  const [value, setValue] = useState<Value>(() =>
    stripTransientEditorNodes(initialValue),
  );

  const editor = usePlateEditor({
    plugins: [
      ...BASE_EDITOR_PLUGINS,
      ...(isMobile ? [] : DESKTOP_EDITOR_PLUGINS),
    ],
    value,
  });

  const hasEmitted = useRef(false);

  const emitEditorReady = useEffectEvent((readyEditor: PlateEditor) => {
    onEditorReady?.(readyEditor);
  });

  const emitDebounceChange = useEffectEvent((nextValue: Value) => {
    onDebounceChange?.(nextValue);
  });

  useEffect(() => {
    emitEditorReady(editor);
  }, [editor]);

  const debouncedValue = useDebounce(value, debounceDuration);
  useEffect(() => {
    // Skip initial mount emission so mounting never writes back stale/empty body.
    if (!hasEmitted.current) {
      hasEmitted.current = true;
      return;
    }
    emitDebounceChange(debouncedValue);
  }, [debouncedValue]);

  return (
    <Plate editor={editor} onChange={({ value }) => setValue(value)}>
      <EditorContainer className="h-auto">
        <Editor
          placeholder="Type or press '/' for commands..."
          className={cn("h-auto min-h-64 pb-16", className)}
        />
      </EditorContainer>
    </Plate>
  );
}
