import type { EmojiMartData } from "@emoji-mart/data";
import type { PlateElementProps } from "platejs/react";
import type { Plugin } from "unified";

import emojiMartData from "@emoji-mart/data";
import {
  BlockquotePlugin,
  BoldPlugin,
  CodePlugin,
  H1Plugin,
  H2Plugin,
  H3Plugin,
  H4Plugin,
  H5Plugin,
  H6Plugin,
  HighlightPlugin,
  HorizontalRulePlugin,
  ItalicPlugin,
  KbdPlugin,
  StrikethroughPlugin,
  SubscriptPlugin,
  SuperscriptPlugin,
  UnderlinePlugin,
} from "@platejs/basic-nodes/react";
import { CalloutPlugin } from "@platejs/callout/react";
import {
  CodeBlockPlugin,
  CodeLinePlugin,
  CodeSyntaxPlugin,
} from "@platejs/code-block/react";
import { DndPlugin } from "@platejs/dnd";
import { EmojiInputPlugin, EmojiPlugin } from "@platejs/emoji/react";
import { IndentPlugin } from "@platejs/indent/react";
import { LinkPlugin } from "@platejs/link/react";
import { ListPlugin } from "@platejs/list/react";
import { MarkdownPlugin } from "@platejs/markdown";
import { EquationPlugin, InlineEquationPlugin } from "@platejs/math/react";
import { ImagePlugin } from "@platejs/media/react";
import {
  BlockSelectionPlugin,
  CursorOverlayPlugin,
} from "@platejs/selection/react";
import { SlashInputPlugin, SlashPlugin } from "@platejs/slash-command/react";
import {
  TableCellHeaderPlugin,
  TableCellPlugin,
  TablePlugin,
  TableRowPlugin,
} from "@platejs/table/react";
import { TocPlugin } from "@platejs/toc/react";
import { TogglePlugin } from "@platejs/toggle/react";
import { createLowlight, common } from "lowlight";
import {
  type SlateEditor,
  ExitBreakPlugin,
  getPluginTypes,
  KEYS,
  TrailingBlockPlugin,
} from "platejs";
import { createPlatePlugin, ParagraphPlugin } from "platejs/react";
import { DndProvider } from "react-dnd";
import { HTML5Backend } from "react-dnd-html5-backend";
import remarkEmoji from "remark-emoji";
import remarkGfm from "remark-gfm";
import remarkMath from "remark-math";

import { BlockDraggable } from "@/components/ui/block-draggable";
import { BlockList } from "@/components/ui/block-list";
import { BlockSelection } from "@/components/ui/block-selection";
import { BlockquoteElement } from "@/components/ui/blockquote-node";
import { CalloutElement } from "@/components/ui/callout-node";
import {
  CodeBlockElement,
  CodeLineElement,
  CodeSyntaxLeaf,
} from "@/components/ui/code-block-node";
import { CodeLeaf } from "@/components/ui/code-node";
import { CursorOverlay } from "@/components/ui/cursor-overlay";
import { EmojiInputElement } from "@/components/ui/emoji-node";
import {
  EquationElement,
  InlineEquationElement,
} from "@/components/ui/equation-node";
import { FloatingToolbar } from "@/components/ui/floating-toolbar";
import { FloatingToolbarButtons } from "@/components/ui/floating-toolbar-buttons";
import {
  H1Element,
  H2Element,
  H3Element,
  H4Element,
  H5Element,
  H6Element,
} from "@/components/ui/heading-node";
import { HighlightLeaf } from "@/components/ui/highlight-node";
import { HrElement } from "@/components/ui/hr-node";
import { KbdLeaf } from "@/components/ui/kbd-node";
import { LinkElement } from "@/components/ui/link-node";
import { LinkFloatingToolbar } from "@/components/ui/link-toolbar";
import { ImageElement } from "@/components/ui/media-image-node";
import { ParagraphElement } from "@/components/ui/paragraph-node";
import { SlashInputElement } from "@/components/ui/slash-node";
import {
  TableCellElement,
  TableElement,
  TableRowElement,
} from "@/components/ui/table-node";
import { TocElement } from "@/components/ui/toc-node";
import { ToggleElement } from "@/components/ui/toggle-node";
import { AutoformatKit } from "@/features/editor/plugins/autoformat-kit";

// Disable single-$ inline math so currency prices ($0.40 ... $0.05) in
// proposals and specs aren't mangled into KaTeX equations; $$...$$ display
// equations continue to render normally.
const remarkDisplayMath: Plugin = function (
  this: ThisParameterType<typeof remarkMath>,
) {
  return remarkMath.call(this, { singleDollarTextMath: false });
};

const lowlight = createLowlight(common);

const LOCAL_ATTACHMENT_PREFIXES = [
  "/api/attachment/",
  "/api/document/attachment/",
] as const;

const isLocalAttachmentPath = (pathname: string): boolean =>
  LOCAL_ATTACHMENT_PREFIXES.some((prefix) => pathname.startsWith(prefix)) &&
  !pathname.includes("..");

/**
 * Returns the URL an image node may load, or null. Allowed: this app's
 * attachment endpoints and cross-origin https: images, matching the server's
 * CSP `img-src 'self' data: blob: https:` (an http: image would be blocked).
 */
export const normalizeImageUrl = (src: string | null): string | null => {
  const trimmed = src?.trim();
  if (!trimmed) return null;
  if (isLocalAttachmentPath(trimmed)) return trimmed;
  try {
    const parsed = new URL(trimmed, window.location.origin);
    if (parsed.origin === window.location.origin) {
      return isLocalAttachmentPath(parsed.pathname) ? parsed.pathname : null;
    }
    return parsed.protocol === "https:" ? parsed.href : null;
  } catch {
    return null;
  }
};

const INDENT_TARGETS = [
  ...KEYS.heading,
  KEYS.p,
  KEYS.blockquote,
  KEYS.codeBlock,
  KEYS.toggle,
  KEYS.img,
];

const headingPlugins = (
  [
    [H1Plugin, H1Element, 1],
    [H2Plugin, H2Element, 2],
    [H3Plugin, H3Element, 3],
    [H4Plugin, H4Element, 4],
    [H5Plugin, H5Element, 5],
    [H6Plugin, H6Element, 6],
  ] as const
).map(([plugin, component, level]) =>
  plugin.configure({
    node: { component },
    rules: { break: { empty: "reset" } },
    shortcuts: { toggle: { keys: `mod+alt+${level}` } },
  }),
);

export const BASE_EDITOR_PLUGINS = [
  ParagraphPlugin.withComponent(ParagraphElement),
  ...headingPlugins,
  BlockquotePlugin.configure({
    node: { component: BlockquoteElement },
    shortcuts: { toggle: { keys: "mod+shift+period" } },
  }),
  HorizontalRulePlugin.withComponent(HrElement),
  BoldPlugin,
  ItalicPlugin,
  UnderlinePlugin,
  CodePlugin.configure({
    node: { component: CodeLeaf },
    shortcuts: { toggle: { keys: "mod+e" } },
  }),
  StrikethroughPlugin.configure({ shortcuts: { toggle: { keys: "mod+shift+x" } } }),
  SubscriptPlugin.configure({ shortcuts: { toggle: { keys: "mod+comma" } } }),
  SuperscriptPlugin.configure({ shortcuts: { toggle: { keys: "mod+period" } } }),
  HighlightPlugin.configure({
    node: { component: HighlightLeaf },
    shortcuts: { toggle: { keys: "mod+shift+h" } },
  }),
  KbdPlugin.withComponent(KbdLeaf),
  CalloutPlugin.withComponent(CalloutElement),
  ...AutoformatKit,
  // Register LinkPlugin before CodeBlockPlugin so VS Code code paste keeps
  // precedence over bare-URL link detection.
  LinkPlugin.configure({
    options: {
      defaultLinkAttributes: {
        rel: "noopener noreferrer",
        target: "_blank",
      },
    },
    render: {
      node: LinkElement,
      afterEditable: () => <LinkFloatingToolbar />,
    },
  }),
  CodeBlockPlugin.configure({
    options: { defaultLanguage: "plaintext", lowlight },
  }).withComponent(CodeBlockElement),
  CodeLinePlugin.withComponent(CodeLineElement),
  CodeSyntaxPlugin.withComponent(CodeSyntaxLeaf),
  EmojiPlugin.configure({ options: { data: emojiMartData as EmojiMartData } }),
  EmojiInputPlugin.withComponent(EmojiInputElement),
  IndentPlugin.configure({
    inject: { targetPlugins: INDENT_TARGETS },
    options: { offset: 24 },
  }),
  ListPlugin.configure({
    inject: { targetPlugins: INDENT_TARGETS },
    render: { belowNodes: BlockList },
  }).overrideEditor(({ editor, tf: { normalizeNode } }) => ({
    // Strip orphaned `checked` props when a todo item is converted out of a
    // list; otherwise Plate leaves a dangling checkbox attribute on paragraphs.
    transforms: {
      normalizeNode([node, path]) {
        if (
          Object.hasOwn(node, KEYS.listChecked) &&
          !node[KEYS.listType as keyof typeof node]
        ) {
          editor.tf.unsetNodes(KEYS.listChecked, { at: path });
          return;
        }
        normalizeNode([node, path]);
      },
    },
  })),
  MarkdownPlugin.configure({
    options: {
      remarkPlugins: [remarkGfm, remarkEmoji as Plugin, remarkDisplayMath],
    },
  }),
  EquationPlugin.withComponent(EquationElement),
  InlineEquationPlugin.withComponent(InlineEquationElement),
  ImagePlugin.configure({
    options: {
      disableEmbedInsert: true,
      disableUploadInsert: true,
    },
    parsers: {
      html: {
        deserializer: {
          rules: [{ validNodeName: "IMG" }],
          parse: ({ element, type }) => {
            const url = normalizeImageUrl(
              element.getAttribute("src"),
            );
            if (!url) return;
            return { type, url };
          },
        },
      },
    },
  }).withComponent(ImageElement),
  SlashPlugin.configure({
    options: {
      triggerQuery: (editor: SlateEditor) =>
        !editor.api.some({ match: { type: editor.getType(KEYS.codeBlock) } }),
    },
  }),
  SlashInputPlugin.withComponent(SlashInputElement),
  TablePlugin.configure({
    options: { initialTableWidth: 600, minColumnWidth: 48 },
  }).withComponent(TableElement),
  TableRowPlugin.withComponent(TableRowElement),
  TableCellPlugin.withComponent(TableCellElement),
  TableCellHeaderPlugin.withComponent((props) => <TableCellElement {...props} isHeader />),
  TocPlugin.configure({ options: { topOffset: 80 } }).withComponent(TocElement),
  TogglePlugin.withComponent(ToggleElement),
  TrailingBlockPlugin.configure({ options: { type: "p" } }),
];

export const DESKTOP_EDITOR_PLUGINS = [
  BlockSelectionPlugin.configure(({ editor }) => ({
    options: {
      areaOptions: {
        boundaries: `#${editor.meta.uid}`,
        container: `#${editor.meta.uid}`,
        features: { singleTap: { allow: false } },
        behaviour: { scrolling: { speedDivider: 0.8 }, startThreshold: 4 },
      },
      enableContextMenu: true,
      isSelectable: (element) =>
        !getPluginTypes(editor, [KEYS.column, KEYS.codeLine, KEYS.td]).includes(element.type),
    },
    render: {
      belowRootNodes: (props) => <BlockSelection {...(props as unknown as PlateElementProps)} />,
    },
  })),
  CursorOverlayPlugin.configure({
    render: { afterEditable: () => <CursorOverlay /> },
  }),
  DndPlugin.configure({
    options: { enableScroller: true },
    render: {
      aboveNodes: BlockDraggable,
      aboveSlate: ({ children }) => <DndProvider backend={HTML5Backend}>{children}</DndProvider>,
    },
  }),
  ExitBreakPlugin.configure({
    shortcuts: {
      insert: { keys: "mod+enter" },
      insertBefore: { keys: "mod+shift+enter" },
    },
  }),
  createPlatePlugin({
    key: "floating-toolbar",
    render: {
      afterEditable: () => (
        <FloatingToolbar>
          <FloatingToolbarButtons />
        </FloatingToolbar>
      ),
    },
  }),
];
