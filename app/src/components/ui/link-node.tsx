import type { MouseEvent } from "react";
import type { TLinkElement } from "platejs";
import type { PlateElementProps } from "platejs/react";

import { getLinkAttributes } from "@platejs/link";
import { PlateElement } from "platejs/react";

import { parseDocumentLinkHref } from "@/features/documents/document-headings";
import { useDocumentLinkContext } from "@/features/documents/document-link-context";
import { cn } from "@/lib/utils";

export function LinkElement(props: PlateElementProps<TLinkElement>) {
  const { openDocumentLink } = useDocumentLinkContext();
  const linkAttrs = getLinkAttributes(props.editor, props.element);
  const href = typeof linkAttrs.href === "string" ? linkAttrs.href : undefined;
  const docTarget = openDocumentLink ? parseDocumentLinkHref(href) : null;

  const handleClick = (e: MouseEvent<HTMLAnchorElement>) => {
    if (!docTarget || !openDocumentLink) return;
    // Allow Ctrl/Cmd/Shift/Alt+click and middle-click to open normally in a new tab.
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) {
      return;
    }
    e.preventDefault();
    e.stopPropagation();
    openDocumentLink(docTarget.documentId, docTarget.headingSlug);
  };

  return (
    <PlateElement
      {...props}
      as="a"
      className={cn(
        "font-medium text-primary underline decoration-primary underline-offset-4",
        docTarget && "cursor-pointer",
      )}
      attributes={{
        ...props.attributes,
        ...linkAttrs,
        onClick: handleClick,
        onMouseOver: (e) => {
          e.stopPropagation();
        },
      }}
    >
      {props.children}
    </PlateElement>
  );
}
