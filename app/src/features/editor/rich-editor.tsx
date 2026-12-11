import {
  type ChangeEvent,
  type ClipboardEvent,
  type DragEvent,
  useCallback,
  useEffect,
  useEffectEvent,
  useMemo,
  useRef,
  useState,
} from "react";
import {
  type TImageElement,
  type TRange,
  type Value,
  KEYS,
  PathApi,
} from "platejs";
import { Plate, usePlateEditor } from "platejs/react";
import type { PlateEditor } from "platejs/react";
import { toast } from "sonner";

import { Editor, EditorContainer } from "@/components/ui/editor";
import { EditorDocumentSectionPickerContext } from "@/features/editor/document-section-picker-context";
import {
  BASE_EDITOR_PLUGINS,
  DESKTOP_EDITOR_PLUGINS,
} from "@/features/editor/editor-plugins";
import { EditorImageUploadContext } from "@/features/editor/image-upload-context";
import { stripTransientEditorNodes } from "@/features/editor/sanitize-editor-value";
import {
  ACCEPTED_IMAGE_ACCEPT,
  ACCEPTED_IMAGE_MIME_TYPES,
  MAX_ATTACHMENT_BYTES,
  useAttachmentMutation,
} from "@/features/task/queries/useAttachmentMutation";
import { useDebounce } from "@/hooks/use-debounce";
import { useIsMobile } from "@/hooks/useMobile";
import { cn } from "@/lib/utils";

const DEFAULT_VALUE = [{ type: "p", children: [{ text: "" }] }];
const IMAGE_EXTENSION_RE =
  /\.(png|jpe?g|gif|webp|svg|bmp|ico|heic|heif|avif|tiff?)$/i;
const MARKDOWN_EXTENSION_RE = /\.(md|markdown)$/i;

const isAcceptedImageMime = (mime: string): boolean =>
  (ACCEPTED_IMAGE_MIME_TYPES as readonly string[]).includes(mime);

const isImageLikeFile = (file: File): boolean =>
  file.type.startsWith("image/") || IMAGE_EXTENSION_RE.test(file.name);

const isMarkdownDocumentFile = (file: File): boolean =>
  MARKDOWN_EXTENSION_RE.test(file.name) ||
  file.type === "text/markdown" ||
  file.type === "text/x-markdown";

const extractImageFiles = (dataTransfer: DataTransfer | null): File[] => {
  if (!dataTransfer) return [];
  const files: File[] = [];
  if (dataTransfer.files && dataTransfer.files.length > 0) {
    for (const file of Array.from(dataTransfer.files)) {
      if (isImageLikeFile(file)) {
        files.push(file);
      }
    }
    return files;
  }
  if (dataTransfer.items) {
    for (const item of Array.from(dataTransfer.items)) {
      if (item.kind === "file" && item.type.startsWith("image/")) {
        const file = item.getAsFile();
        if (file) files.push(file);
      }
    }
  }
  return files;
};

const extractMarkdownFiles = (dataTransfer: DataTransfer | null): File[] => {
  if (!dataTransfer?.files || dataTransfer.files.length === 0) return [];
  return Array.from(dataTransfer.files).filter(isMarkdownDocumentFile);
};

const hasDraggedFiles = (
  dataTransfer: DataTransfer | null,
  acceptDocuments: boolean,
): boolean => {
  if (!dataTransfer) return false;
  if (dataTransfer.items && dataTransfer.items.length > 0) {
    for (const item of Array.from(dataTransfer.items)) {
      if (item.kind !== "file") continue;
      if (acceptDocuments) return true;
      if (!item.type || item.type.startsWith("image/")) {
        return true;
      }
    }
    return false;
  }
  return Array.from(dataTransfer.types).includes("Files");
};

// Restores the caret saved before focus left the editor (e.g. the file picker).
const restoreSelection = (
  editor: PlateEditor,
  savedSelection: TRange | null,
) => {
  if (
    savedSelection &&
    editor.api.hasPath(savedSelection.anchor.path) &&
    editor.api.hasPath(savedSelection.focus.path)
  ) {
    editor.tf.select(savedSelection);
  }
};

// Intrinsic pixel width, so small images aren't stretched to the editor width
// (Resizable clamps wider ones to 100%). Undefined falls back to full width.
const readImageWidth = async (file: File): Promise<number | undefined> => {
  try {
    const bitmap = await createImageBitmap(file);
    const { width } = bitmap;
    bitmap.close();
    return width;
  } catch {
    return undefined;
  }
};

const insertUploadedImage = (
  editor: PlateEditor,
  url: string,
  width: number | undefined,
  savedSelection: TRange | null,
) => {
  const image: TImageElement = {
    type: editor.getType(KEYS.img),
    url,
    ...(width ? { width } : {}),
    children: [{ text: "" }],
  };

  editor.tf.withoutNormalizing(() => {
    restoreSelection(editor, savedSelection);

    const currentBlock = editor.api.block();
    const shouldReplaceEmptyParagraph =
      currentBlock !== undefined &&
      currentBlock[0].type === KEYS.p &&
      editor.api.isEmpty(currentBlock[0]);

    if (editor.selection) {
      editor.tf.insertNodes(image, { nextBlock: true, select: true });
      if (shouldReplaceEmptyParagraph) {
        editor.tf.removeNodes({ previousEmptyBlock: true });
      }
    } else {
      editor.tf.insertNodes(image, {
        at: [editor.children.length],
        select: true,
      });
    }
  });

  // Move selection to the block following the inserted image so the user can
  // immediately continue typing (TrailingBlockPlugin ensures one exists).
  const insertedBlock = editor.api.block();
  if (insertedBlock) {
    const nextPath = PathApi.next(insertedBlock[1]);
    if (editor.api.hasPath(nextPath)) {
      editor.tf.select(editor.api.start(nextPath) ?? nextPath);
    }
  }
  editor.tf.focus();
};

export function RichEditor({
  taskId,
  onUploadImage,
  onDropDocumentFiles,
  onOpenDocumentSectionPicker,
  initialValue = DEFAULT_VALUE,
  onDebounceChange,
  onEditorReady,
  debounceDuration = 250,
  className = "",
}: {
  taskId?: number;
  onUploadImage?: (file: File) => Promise<{ url: string }>;
  onDropDocumentFiles?: (files: File[]) => void;
  onOpenDocumentSectionPicker?: (savedSelection: TRange | null) => void;
  initialValue?: Value;
  onDebounceChange?: (value: Value) => void;
  onEditorReady?: (editor: PlateEditor) => void;
  debounceDuration?: number;
  className?: string;
}) {
  const isMobile = useIsMobile();
  const { upload } = useAttachmentMutation();
  // A body saved before transient nodes were stripped on save could still
  // hold a dangling slash/emoji combobox; never mount one.
  const [value, setValue] = useState<Value>(() =>
    stripTransientEditorNodes(initialValue),
  );
  const [isDragOver, setIsDragOver] = useState(false);

  const editor = usePlateEditor({
    plugins: [
      ...BASE_EDITOR_PLUGINS,
      ...(isMobile ? [] : DESKTOP_EDITOR_PLUGINS),
    ],
    value,
  });
  const hasEmitted = useRef(false);
  const isMountedRef = useRef(true);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const savedSelectionRef = useRef<TRange | null>(null);
  const taskIdRef = useRef(taskId);
  const onUploadImageRef = useRef(onUploadImage);
  const uploadMutateAsyncRef = useRef(upload.mutateAsync);

  useEffect(() => {
    taskIdRef.current = taskId;
  }, [taskId]);

  useEffect(() => {
    onUploadImageRef.current = onUploadImage;
  }, [onUploadImage]);

  useEffect(() => {
    uploadMutateAsyncRef.current = upload.mutateAsync;
  }, [upload.mutateAsync]);

  useEffect(() => {
    isMountedRef.current = true;
    return () => {
      isMountedRef.current = false;
    };
  }, []);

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

  const uploadImageFiles = useCallback(
    async (files: File[]) => {
      if (files.length === 0) return;
      const customUpload = onUploadImageRef.current;
      const activeTaskId = taskIdRef.current;
      if (!customUpload && (!activeTaskId || activeTaskId <= 0)) {
        toast.error("Task is still being created — please try again in a moment.");
        return;
      }

      const validFiles: File[] = [];
      for (const file of files) {
        if (file.size === 0) {
          toast.error("Image file is empty.");
          continue;
        }
        if (file.size > MAX_ATTACHMENT_BYTES) {
          toast.error("Image must be 10 MiB or smaller.");
          continue;
        }
        if (file.type && !isAcceptedImageMime(file.type)) {
          toast.error(
            "Unsupported image type. Allowed types are PNG, JPEG, GIF, and WebP.",
          );
          continue;
        }
        validFiles.push(file);
      }

      if (validFiles.length === 0) return;

      const loadingToastId = toast.loading(
        validFiles.length === 1
          ? "Uploading image..."
          : `Uploading ${validFiles.length} images...`,
      );

      try {
        for (const file of validFiles) {
          try {
            const [uploaded, width] = await Promise.all([
              customUpload
                ? customUpload(file)
                : uploadMutateAsyncRef.current({ taskId: activeTaskId!, file }),
              readImageWidth(file),
            ]);
            if (!isMountedRef.current) return;
            insertUploadedImage(
              editor,
              uploaded.url,
              width,
              savedSelectionRef.current,
            );
            savedSelectionRef.current = editor.selection;
          } catch {
            // Upload mutation onError already surfaces the server error toast.
          }
        }
      } finally {
        toast.dismiss(loadingToastId);
      }
    },
    [editor],
  );

  const openImagePicker = useCallback(() => {
    savedSelectionRef.current = editor.selection;
    fileInputRef.current?.click();
  }, [editor]);

  // The slash menu leaves focus on the drawer/page once the picker opens;
  // return it to the saved caret whether a file was chosen or not.
  const refocusEditor = useCallback(() => {
    restoreSelection(editor, savedSelectionRef.current);
    editor.tf.focus();
  }, [editor]);

  const hasImageUpload = taskId !== undefined || onUploadImage !== undefined;

  useEffect(() => {
    const input = fileInputRef.current;
    if (!input) return;
    input.addEventListener("cancel", refocusEditor);
    return () => input.removeEventListener("cancel", refocusEditor);
  }, [hasImageUpload, refocusEditor]);

  const handleFileInputChange = (e: ChangeEvent<HTMLInputElement>) => {
    const selected = e.target.files ? Array.from(e.target.files) : [];
    e.target.value = "";
    refocusEditor();
    if (selected.length > 0) {
      void uploadImageFiles(selected);
    }
  };

  const handlePasteCapture = (e: ClipboardEvent<HTMLDivElement>) => {
    if (!hasImageUpload) return;
    const files = extractImageFiles(e.clipboardData);
    if (files.length === 0) return;
    e.preventDefault();
    e.stopPropagation();
    savedSelectionRef.current = editor.selection;
    void uploadImageFiles(files);
  };

  const handleDragOverCapture = (e: DragEvent<HTMLDivElement>) => {
    const acceptsFiles = hasImageUpload || onDropDocumentFiles !== undefined;
    if (!acceptsFiles) return;
    if (!hasDraggedFiles(e.dataTransfer, onDropDocumentFiles !== undefined)) {
      return;
    }
    e.preventDefault();
    e.dataTransfer.dropEffect = "copy";
    if (!isDragOver) setIsDragOver(true);
  };

  const handleDragLeave = (e: DragEvent<HTMLDivElement>) => {
    if (!e.currentTarget.contains(e.relatedTarget as Node | null)) {
      setIsDragOver(false);
    }
  };

  const handleDropCapture = (e: DragEvent<HTMLDivElement>) => {
    setIsDragOver(false);
    const acceptsFiles = hasImageUpload || onDropDocumentFiles !== undefined;
    if (!acceptsFiles) return;
    const rawFiles = e.dataTransfer?.files;
    if (!rawFiles || rawFiles.length === 0) return;

    const markdownFiles = onDropDocumentFiles
      ? extractMarkdownFiles(e.dataTransfer)
      : [];
    const imageFiles = hasImageUpload ? extractImageFiles(e.dataTransfer) : [];

    if (markdownFiles.length > 0 || imageFiles.length > 0) {
      e.preventDefault();
      e.stopPropagation();
      if (markdownFiles.length > 0 && onDropDocumentFiles) {
        onDropDocumentFiles(markdownFiles);
      }
      if (imageFiles.length > 0) {
        savedSelectionRef.current = editor.selection;
        void uploadImageFiles(imageFiles);
      }
      return;
    }

    e.preventDefault();
    e.stopPropagation();
    toast.error(
      onDropDocumentFiles
        ? "Unsupported file type. Drop .md files to attach as documents, or PNG/JPEG/GIF/WebP images."
        : "Unsupported file type. Allowed image types are PNG, JPEG, GIF, and WebP.",
    );
  };

  const imageUploadContextValue = useMemo(
    () => ({ hasImageUpload, openImagePicker }),
    [hasImageUpload, openImagePicker],
  );

  const openDocumentSectionPicker = useCallback(() => {
    if (!onOpenDocumentSectionPicker) return;
    savedSelectionRef.current = editor.selection;
    onOpenDocumentSectionPicker(editor.selection);
  }, [editor, onOpenDocumentSectionPicker]);

  const docSectionPickerContextValue = useMemo(
    () => ({
      hasDocumentLinkPicker: onOpenDocumentSectionPicker !== undefined,
      openDocumentSectionPicker,
    }),
    [onOpenDocumentSectionPicker, openDocumentSectionPicker],
  );

  return (
    <EditorImageUploadContext.Provider value={imageUploadContextValue}>
      <EditorDocumentSectionPickerContext.Provider
        value={docSectionPickerContextValue}
      >
        {hasImageUpload && (
          <input
            ref={fileInputRef}
            type="file"
            accept={ACCEPTED_IMAGE_ACCEPT}
            multiple
            aria-label="Upload image"
            tabIndex={-1}
            className="sr-only"
            onChange={handleFileInputChange}
          />
        )}
        <Plate editor={editor} onChange={({ value }) => setValue(value)}>
          <EditorContainer
            className={cn(
              "h-auto transition-colors",
              isDragOver && "rounded-md bg-accent/30 ring-2 ring-ring/60",
            )}
            onPasteCapture={handlePasteCapture}
            onDragOverCapture={handleDragOverCapture}
            onDragLeave={handleDragLeave}
            onDropCapture={handleDropCapture}
          >
            <Editor
              placeholder="Type or press '/' for commands..."
              className={cn("h-auto min-h-64 pb-16", className)}
            />
          </EditorContainer>
        </Plate>
      </EditorDocumentSectionPickerContext.Provider>
    </EditorImageUploadContext.Provider>
  );
}
