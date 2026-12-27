import { deserializeMd, MarkdownPlugin, serializeMd } from "@platejs/markdown";
import {
  createSlateEditor,
  KEYS,
  NodeApi,
  type Descendant,
  type TElement,
  type Value,
} from "platejs";
import type { PlateEditor } from "platejs/react";
import {
  BASE_EDITOR_PLUGINS,
  normalizeImageUrl,
} from "@/features/editor/editor-plugins";
import { stripTransientEditorNodes } from "@/features/editor/sanitize-editor-value";

const SAFE_LINK_SCHEMES = new Set(["http", "https", "mailto", "tel"]);
const URL_SCHEME_RE = /^([a-z][a-z0-9+.-]*):/i;
// URL parsers drop ASCII whitespace and control characters, so a scheme is
// checked on the compacted form ("java\tscript:" is still javascript:).
// eslint-disable-next-line no-control-regex
const URL_IGNORED_CHARS_RE = /[\u0000-\u0020\u007f]/g;

/** Relative, root-relative, and #anchor links have no scheme and are safe. */
const isSafeLinkUrl = (raw: string): boolean => {
  const compact = raw.replace(URL_IGNORED_CHARS_RE, "");
  if (!compact) return false;
  const scheme = URL_SCHEME_RE.exec(compact)?.[1];
  return scheme === undefined || SAFE_LINK_SCHEMES.has(scheme.toLowerCase());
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
      const safeUrl = normalizeImageUrl(rawUrl);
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

const FENCE_OPEN_RE = /^( {0,3})(`{3,}|~{3,})(.*)$/;
const FENCE_CLOSE_RE = /^ {0,3}(`{3,}|~{3,})[ \t]*$/;
const YAML_KEY_LINE_RE = /^[A-Za-z0-9_.-]+\s*:/;

/**
 * Converts a leading YAML frontmatter block (`---\n...\n---`) into a fenced
 * `yaml` code block before Markdown parsing so CommonMark doesn't turn the
 * metadata lines above the closing `---` into a Setext H2 heading.
 */
const normalizeLeadingYamlFrontmatter = (markdown: string): string => {
  const lines = markdown.replace(/\r\n?/g, "\n").split("\n");
  if (lines.length < 3 || lines[0].trim() !== "---") {
    return markdown;
  }
  let closeIdx = -1;
  let hasKey = false;
  for (let i = 1; i < lines.length; i++) {
    const trimmed = lines[i].trim();
    if (trimmed === "---" || trimmed === "...") {
      closeIdx = i;
      break;
    }
    if (YAML_KEY_LINE_RE.test(trimmed)) {
      hasKey = true;
    }
  }
  if (closeIdx <= 1 || !hasKey) {
    return markdown;
  }
  const yamlBody = lines.slice(1, closeIdx);
  // Pick a fence longer than any backtick run inside the YAML block.
  let maxTicks = 2;
  for (const line of yamlBody) {
    for (const match of line.matchAll(/`+/g)) {
      if (match[0].length > maxTicks) maxTicks = match[0].length;
    }
  }
  const fence = "`".repeat(maxTicks + 1);
  return [
    `${fence}yaml`,
    ...yamlBody,
    fence,
    ...lines.slice(closeIdx + 1),
  ].join("\n");
};

/**
 * Plate rewrites inline HTML across the whole markdown source before parsing
 * (e.g. `<br/>` becomes `<br />`), including inside fenced code. Swap each
 * fenced block's content for a placeholder token so it reaches Plate
 * untouched; restoreFencedCode puts the original lines back.
 */
const protectFencedCode = (markdown: string) => {
  const lines = markdown.replace(/\r\n?/g, "\n").split("\n");
  const nonce = Math.random().toString(36).slice(2);
  const blocks = new Map<string, string[]>();
  const out: string[] = [];

  for (let i = 0; i < lines.length; i++) {
    const open = FENCE_OPEN_RE.exec(lines[i]);
    const isFence = open && !(open[2][0] === "`" && open[3].includes("`"));
    out.push(lines[i]);
    if (!open || !isFence) continue;

    const [, indent, fence] = open;
    const content: string[] = [];
    let j = i + 1;
    for (; j < lines.length; j++) {
      const close = FENCE_CLOSE_RE.exec(lines[j]);
      if (close && close[1][0] === fence[0] && close[1].length >= fence.length) {
        break;
      }
      // Content lines lose up to the opening fence's indentation, as in CommonMark.
      content.push(lines[j].replace(new RegExp(`^ {0,${indent.length}}`), ""));
    }
    if (content.length > 0) {
      const token = `aycorncode${blocks.size}x${nonce}`;
      blocks.set(token, content);
      out.push(token);
    }
    if (j < lines.length) out.push(lines[j]);
    i = j;
  }
  return { source: out.join("\n"), blocks };
};

/**
 * Replaces placeholder code blocks with their original lines. Returns null
 * unless every placeholder came back as a code block, so the caller can fall
 * back to an unprotected parse.
 */
const restoreFencedCode = (
  nodes: Descendant[],
  blocks: Map<string, string[]>,
): Descendant[] | null => {
  let restored = 0;
  const visit = (list: Descendant[]): Descendant[] =>
    list.map((node) => {
      if (!isElementNode(node)) return node;
      if (node.type === KEYS.codeBlock && node.children.length === 1) {
        const lines = blocks.get(NodeApi.string(node.children[0]));
        if (lines) {
          restored += 1;
          return {
            ...node,
            children: lines.map((text) => ({
              type: KEYS.codeLine,
              children: [{ text }],
            })),
          };
        }
      }
      return { ...node, children: visit(node.children) };
    });
  const result = visit(nodes);
  return restored === blocks.size ? result : null;
};

const createMarkdownSlateEditor = () =>
  createSlateEditor({
    plugins: BASE_EDITOR_PLUGINS,
  });

export const deserializeMarkdownToPlate = (markdown: string): Value => {
  if (!markdown || !markdown.trim()) return [];
  try {
    const editor = createMarkdownSlateEditor();
    const prepared = normalizeLeadingYamlFrontmatter(markdown);
    const { source, blocks } = protectFencedCode(prepared);
    const raw =
      restoreFencedCode(deserializeMd(editor, source) as Descendant[], blocks) ??
      (deserializeMd(editor, prepared) as Descendant[]);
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
      return serializeMd(editor, { value: fallbackValue ?? editor.children });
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
