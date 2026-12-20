import { KEYS, NodeApi, type Descendant, type TElement, type Value } from "platejs";

export type DocumentHeading = {
  level: number;
  text: string;
  slug: string;
};

const HEADING_LEVEL_BY_TYPE: Record<string, number> = {
  [KEYS.h1]: 1,
  [KEYS.h2]: 2,
  [KEYS.h3]: 3,
  [KEYS.h4]: 4,
  [KEYS.h5]: 5,
  [KEYS.h6]: 6,
};

const isElementNode = (node: Descendant): node is TElement =>
  !("text" in node) && typeof (node as TElement).type === "string";

/**
 * GitHub-style deterministic heading slug: lowercase, diacritics stripped,
 * punctuation removed, whitespace/hyphens collapsed into single dashes.
 */
const slugifyHeading = (text: string): string => {
  const normalized = text
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .trim()
    .replace(/[^\p{L}\p{N}\s-]/gu, "")
    .replace(/[\s-]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return normalized || "section";
};

const deduplicateHeadingSlugs = (
  headings: { level: number; text: string }[],
): DocumentHeading[] => {
  const used = new Set<string>();
  const baseCounts = new Map<string, number>();
  const out: DocumentHeading[] = [];

  for (const h of headings) {
    const base = slugifyHeading(h.text);
    let candidate = base;
    let count = baseCounts.get(base) ?? 0;
    if (count > 0 || used.has(candidate)) {
      count = Math.max(count + 1, 2);
      candidate = `${base}-${count}`;
      while (used.has(candidate)) {
        count += 1;
        candidate = `${base}-${count}`;
      }
      baseCounts.set(base, count);
    } else {
      baseCounts.set(base, 1);
    }
    used.add(candidate);
    out.push({ level: h.level, text: h.text, slug: candidate });
  }
  return out;
};

const collectPlateHeadingNodes = (
  nodes: Descendant[],
  out: { node: TElement; level: number; text: string }[],
) => {
  for (const node of nodes) {
    if (!isElementNode(node)) continue;
    const level = HEADING_LEVEL_BY_TYPE[node.type];
    if (level !== undefined) {
      const text = NodeApi.string(node).trim();
      if (text) {
        out.push({ node, level, text });
      }
      continue;
    }
    if (Array.isArray(node.children)) {
      collectPlateHeadingNodes(node.children, out);
    }
  }
};

// Plate replaces `editor.children` on every change, so one cache entry per
// document value lets every heading in the tree share a single slug pass.
const headingSlugCache = new WeakMap<Value, Map<TElement, string>>();

/**
 * Maps each live heading element reference in a Plate document to its
 * deterministic, deduplicated slug. Computed once per document value.
 */
export const getHeadingSlugMap = (children: Value): Map<TElement, string> => {
  const cached = headingSlugCache.get(children);
  if (cached) return cached;
  const found: { node: TElement; level: number; text: string }[] = [];
  collectPlateHeadingNodes(children, found);
  const deduped = deduplicateHeadingSlugs(found);
  const map = new Map<TElement, string>();
  for (let i = 0; i < found.length; i++) {
    map.set(found[i].node, deduped[i].slug);
  }
  headingSlugCache.set(children, map);
  return map;
};

/**
 * DOM id for a heading. Prefixed so a heading named e.g. "Root" can never
 * collide with app ids; `data-heading-slug` stays the canonical lookup.
 */
export const headingDomId = (slug: string): string => `doc-heading-${slug}`;

const stripMarkdownInline = (raw: string): string =>
  raw
    .replace(/\s+#+\s*$/, "")
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/`([^`]+)`/g, "$1")
    .replace(/(\*\*|__|\*|_|~~)/g, "")
    .trim();

// CommonMark fences, mirrored by parseHeadingEntries in
// server/internal/plate/headings.go: a backtick fence's info string cannot
// contain a backtick, and a closing fence carries no info string.
const FENCE_OPEN_RE = /^ {0,3}(`{3,}(?=[^`]*$)|~{3,})/;
const FENCE_CLOSE_RE = /^ {0,3}(`{3,}|~{3,})[ \t]*$/;
const ATX_HEADING_RE = /^ {0,3}(#{1,6})[ \t]+(.+?)\s*$/;
const YAML_KEY_LINE_RE = /^[A-Za-z0-9_.-]+\s*:/;

const skipLeadingYamlFrontmatter = (lines: string[]): number => {
  if (lines.length < 3 || lines[0].trim() !== "---") return 0;
  let hasKey = false;
  for (let i = 1; i < lines.length; i++) {
    const trimmed = lines[i].trim();
    if (trimmed === "---" || trimmed === "...") {
      return i > 1 && hasKey ? i + 1 : 0;
    }
    if (YAML_KEY_LINE_RE.test(trimmed)) hasKey = true;
  }
  return 0;
};

const extractMarkdownHeadings = (markdown: string): DocumentHeading[] => {
  const lines = markdown.replace(/\r\n?/g, "\n").split("\n");
  const raw: { level: number; text: string }[] = [];
  let inFenceChar: string | null = null;
  let inFenceLen = 0;

  for (let i = skipLeadingYamlFrontmatter(lines); i < lines.length; i++) {
    const line = lines[i];
    if (inFenceChar) {
      const marker = FENCE_CLOSE_RE.exec(line)?.[1];
      if (marker && marker[0] === inFenceChar && marker.length >= inFenceLen) {
        inFenceChar = null;
        inFenceLen = 0;
      }
      continue;
    }
    const opener = FENCE_OPEN_RE.exec(line)?.[1];
    if (opener) {
      inFenceChar = opener[0];
      inFenceLen = opener.length;
      continue;
    }

    const match = ATX_HEADING_RE.exec(line);
    if (!match) continue;
    const text = stripMarkdownInline(match[2]);
    if (text) {
      raw.push({ level: match[1].length, text });
    }
  }
  return deduplicateHeadingSlugs(raw);
};

export const extractDocumentHeadings = (
  body: Value | undefined,
  markdown?: string,
): DocumentHeading[] => {
  if (body && body.length > 0) {
    const found: { node: TElement; level: number; text: string }[] = [];
    collectPlateHeadingNodes(body, found);
    if (found.length > 0) {
      return deduplicateHeadingSlugs(found);
    }
  }
  if (markdown && markdown.trim()) {
    return extractMarkdownHeadings(markdown);
  }
  return [];
};

const DOC_PATH_RE = /^\/document\/(\d+)$/;

export const parseDocumentLinkHref = (
  href: string | null | undefined,
): { documentId: number; headingSlug: string | null } | null => {
  const trimmed = href?.trim();
  if (!trimmed) return null;

  let pathname = "";
  let hash = "";

  if (trimmed.startsWith("/document/")) {
    const hashIdx = trimmed.indexOf("#");
    const queryIdx = trimmed.indexOf("?");
    const pathEnd = Math.min(
      hashIdx === -1 ? trimmed.length : hashIdx,
      queryIdx === -1 ? trimmed.length : queryIdx,
    );
    pathname = trimmed.slice(0, pathEnd);
    hash = hashIdx === -1 ? "" : trimmed.slice(hashIdx + 1);
  } else {
    try {
      const parsed = new URL(trimmed);
      if (
        typeof window === "undefined" ||
        parsed.origin !== window.location.origin
      ) {
        return null;
      }
      pathname = parsed.pathname;
      hash = parsed.hash.replace(/^#/, "");
    } catch {
      return null;
    }
  }

  const match = DOC_PATH_RE.exec(pathname);
  if (!match) return null;
  const documentId = Number(match[1]);
  if (!Number.isSafeInteger(documentId) || documentId <= 0) return null;

  let headingSlug: string | null = null;
  if (hash) {
    try {
      headingSlug = decodeURIComponent(hash);
    } catch {
      headingSlug = hash;
    }
  }
  return { documentId, headingSlug: headingSlug || null };
};

export const buildDocumentLinkHref = (
  documentId: number,
  headingSlug?: string | null,
): string => {
  if (headingSlug) {
    return `/document/${documentId}#${encodeURIComponent(headingSlug)}`;
  }
  return `/document/${documentId}`;
};

export const buildDocumentSectionLabel = (
  docTitle: string,
  headingText?: string | null,
): string => {
  const title = docTitle.trim() || "Untitled Document";
  const heading = headingText?.trim();
  return heading ? `${title} › ${heading}` : title;
};

/**
 * Finds a heading element matching `slug` inside `container` using exact
 * attribute comparison (no dynamic selector interpolation), smoothly scrolls
 * it into view, and applies a brief highlight flash.
 */
export const scrollToDocumentHeading = (
  container: HTMLElement | Document,
  slug: string,
): boolean => {
  if (!slug) return false;
  const candidates = container.querySelectorAll<HTMLElement>("[data-heading-slug]");
  let target: HTMLElement | null = null;
  for (const el of candidates) {
    if (el.dataset.headingSlug === slug) {
      target = el;
      break;
    }
  }
  if (!target) return false;

  target.scrollIntoView({ behavior: "smooth", block: "start" });
  target.removeAttribute("data-heading-highlight");
  // Force reflow so re-clicking the same section replays the highlight animation.
  void target.offsetWidth;
  target.setAttribute("data-heading-highlight", "true");
  window.setTimeout(() => {
    target?.removeAttribute("data-heading-highlight");
  }, 1800);
  return true;
};

/**
 * Scrolls to `slug` once the editor has rendered it, retrying briefly while
 * headings mount. Returns a cancel function for effect cleanup.
 */
export const scrollToDocumentHeadingWhenReady = (
  container: HTMLElement | Document,
  slug: string,
): (() => void) => {
  let cancelled = false;
  let timer: number | undefined;
  const tryScroll = (attempt: number) => {
    if (cancelled || scrollToDocumentHeading(container, slug)) return;
    if (attempt < 6) {
      timer = window.setTimeout(() => tryScroll(attempt + 1), 60);
    }
  };
  const raf = window.requestAnimationFrame(() => tryScroll(0));
  return () => {
    cancelled = true;
    window.cancelAnimationFrame(raf);
    window.clearTimeout(timer);
  };
};
