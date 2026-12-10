import { KEYS, type Descendant, type TElement, type TText, type Value } from "platejs";

const TRANSIENT_NODE_TYPES: ReadonlySet<string> = new Set([
  KEYS.slashInput,
  KEYS.emojiInput,
  KEYS.mentionInput,
]);

const isTextNode = (node: Descendant): node is TText =>
  "text" in node && typeof node.text === "string";

const isTransientElement = (node: Descendant): boolean =>
  !isTextNode(node) &&
  typeof node.type === "string" &&
  TRANSIENT_NODE_TYPES.has(node.type);

const hasSameTextMarks = (a: TText, b: TText): boolean => {
  const keysA = Object.keys(a).filter((k) => k !== "text");
  const keysB = Object.keys(b).filter((k) => k !== "text");
  if (keysA.length !== keysB.length) return false;
  return keysA.every((k) => a[k] === b[k]);
};

const sanitizeChildren = (children: Descendant[]): Descendant[] => {
  const filtered: Descendant[] = [];
  let removedAny = false;

  for (const child of children) {
    if (isTransientElement(child)) {
      removedAny = true;
      continue;
    }

    if (isTextNode(child)) {
      filtered.push(child);
    } else {
      const el = child as TElement;
      const nextChildren = Array.isArray(el.children)
        ? sanitizeChildren(el.children)
        : [{ text: "" }];
      filtered.push({ ...el, children: nextChildren });
    }
  }

  if (filtered.length === 0) {
    return [{ text: "" }];
  }

  if (!removedAny) {
    return filtered;
  }

  // Removing an inline combobox node leaves adjacent text nodes (e.g.
  // [{ text: "" }, { text: "" }]). Merge adjacent text nodes with matching
  // marks so the sanitized tree matches Slate's normalized shape.
  const merged: Descendant[] = [];
  for (const node of filtered) {
    const prev = merged[merged.length - 1];
    if (
      prev &&
      isTextNode(prev) &&
      isTextNode(node) &&
      hasSameTextMarks(prev, node)
    ) {
      merged[merged.length - 1] = { ...prev, text: prev.text + node.text };
    } else {
      merged.push(node);
    }
  }

  return merged;
};

/**
 * Strip transient inline combobox nodes (e.g. `slash_input`, `emoji_input`)
 * before persisting an editor document so closing a drawer mid-command never
 * saves a stray `/` trigger into the task body.
 */
export const stripTransientEditorNodes = (value: Value): Value => {
  if (!Array.isArray(value) || value.length === 0) return [];
  return sanitizeChildren(value as Descendant[]).filter(
    (node): node is TElement => !isTextNode(node),
  ) as Value;
};
