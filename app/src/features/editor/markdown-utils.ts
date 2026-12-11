import { deserializeMd, MarkdownPlugin, serializeMd } from "@platejs/markdown";
import {
  createSlateEditor,
  KEYS,
  type Descendant,
  type TElement,
  type Value,
} from "platejs";
import type { PlateEditor } from "platejs/react";
import {
  BASE_EDITOR_PLUGINS,
  normalizeLocalAttachmentUrl,
} from "@/features/editor/editor-plugins";
import { stripTransientEditorNodes } from "@/features/editor/sanitize-editor-value";

const SAFE_LINK_PROTOCOLS = new Set(["http:", "https:", "mailto:", "tel:"]);

const isSafeLinkUrl = (raw: string): boolean => {
  try {
    const parsed = new URL(raw.trim());
    return SAFE_LINK_PROTOCOLS.has(parsed.protocol);
  } catch {
    return false;
  }
};

const isElementNode = (node: Descendant): node is TElement =>
  !("text" in node) && typeof (node as TElement).type === "string";

const sanitizeDeserializedNodes = (nodes: Descendant[]): Descendant[] => {
  const out: Descendant[] = [];
  for (const node of nodes) {
    if (!isElementNode(node)) {
      out.push(node);
      continue;
    }

    if (node.type === KEYS.img) {
      const rawUrl = typeof node.url === "string" ? node.url : null;
      const safeUrl = normalizeLocalAttachmentUrl(rawUrl);
      if (!safeUrl) {
        continue;
      }
      out.push({
        ...node,
        url: safeUrl,
        children: [{ text: "" }],
      });
      continue;
    }

    if (node.type === KEYS.link) {
      const rawUrl = typeof node.url === "string" ? node.url : "";
      const nextChildren = Array.isArray(node.children)
        ? sanitizeDeserializedNodes(node.children)
        : [{ text: "" }];
      if (!isSafeLinkUrl(rawUrl)) {
        out.push(...nextChildren);
        continue;
      }
      out.push({ ...node, children: nextChildren });
      continue;
    }

    const nextChildren = Array.isArray(node.children)
      ? sanitizeDeserializedNodes(node.children)
      : [{ text: "" }];
    out.push({
      ...node,
      children: nextChildren.length > 0 ? nextChildren : [{ text: "" }],
    });
  }
  return out;
};

const createMarkdownSlateEditor = () =>
  createSlateEditor({
    plugins: BASE_EDITOR_PLUGINS,
  });

export const deserializeMarkdownToPlate = (markdown: string): Value => {
  if (!markdown || !markdown.trim()) return [];
  try {
    const editor = createMarkdownSlateEditor();
    const raw = deserializeMd(editor, markdown) as Descendant[];
    const sanitized = sanitizeDeserializedNodes(raw).filter(isElementNode);
    return stripTransientEditorNodes(sanitized as Value);
  } catch {
    return [
      {
        type: KEYS.p,
        children: [{ text: markdown }],
      },
    ];
  }
};

export const serializePlateEditorToMarkdown = (
  editor: PlateEditor | null,
  fallbackValue?: Value,
): string => {
  try {
    if (editor) {
      return serializeMd(editor);
    }
    if (fallbackValue && fallbackValue.length > 0) {
      const headless = createMarkdownSlateEditor();
      return headless
        .getApi(MarkdownPlugin)
        .markdown.serialize({ value: fallbackValue });
    }
    return "";
  } catch {
    return "";
  }
};
