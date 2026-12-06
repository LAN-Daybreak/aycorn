import { useEffect, useRef, useState } from "react";
import { type Value } from "platejs";
import { Plate, usePlateEditor } from "platejs/react";
import type { PlateEditor } from "platejs/react";

import { Editor, EditorContainer } from "@/components/ui/editor";
import {
  BASE_EDITOR_PLUGINS,
  DESKTOP_EDITOR_PLUGINS,
} from "@/features/editor/editor-plugins";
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

  const editor = usePlateEditor({
    plugins: [
      ...BASE_EDITOR_PLUGINS,
      ...(isMobile ? [] : DESKTOP_EDITOR_PLUGINS),
    ],
    value: initialValue,
  });

  const [value, setValue] = useState<Value>(initialValue);
  const hasEmitted = useRef(false);

  useEffect(() => {
    onEditorReady?.(editor);
  }, []);

  const debouncedValue = useDebounce(value, debounceDuration);
  useEffect(() => {
    // Skip initial mount emission so mounting never writes back stale/empty body.
    if (!hasEmitted.current) {
      hasEmitted.current = true;
      return;
    }
    onDebounceChange?.(debouncedValue);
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
