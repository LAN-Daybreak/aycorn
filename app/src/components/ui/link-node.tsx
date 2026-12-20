import type { MouseEvent } from "react";
import type { TLinkElement } from "platejs";
import type { PlateElementProps } from "platejs/react";

import { getLinkAttributes } from "@platejs/link";
import { PlateElement } from "platejs/react";

import {
  buildDocumentLinkHref,
  parseDocumentLinkHref,
} from "@/features/editor/document-headings";
import { useDocumentLinkContext } from "@/features/editor/document-link-context";
import { cn } from "@/lib/utils";

export function LinkElement(props: PlateElementProps<TLinkElement>) {
  const { activeDocumentId, openDocumentLink } = useDocumentLinkContext();
  const linkAttrs = getLinkAttributes(props.editor, props.element);
  const rawHref = typeof linkAttrs.href === "string" ? linkAttrs.href : undefined;
  // A document can be open in a drawer on another page.
  const href =
    activeDocumentId && rawHref?.startsWith("#") && rawHref.length > 1
      ? buildDocumentLinkHref(activeDocumentId) + rawHref
      : rawHref;
  const docTarget = openDocumentLink ? parseDocumentLinkHref(href) : null;

  const handleClick = (e: MouseEvent<HTMLAnchorElement>) => {
    if (!docTarget || !openDocumentLink) return;
    if (e.altKey || e.shiftKey || e.button > 1) return;
    e.preventDefault();
    e.stopPropagation();
    // Browsers suppress native link activation inside contentEditable.
    if (e.metaKey || e.ctrlKey || e.button === 1) {
      window.open(e.currentTarget.href, "_blank", "noopener,noreferrer");
      return;
    }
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
        href,
        onClick: handleClick,
        onAuxClick: handleClick,
        onMouseOver: (e) => {
          e.stopPropagation();
        },
      }}
    >
      {props.children}
    </PlateElement>
  );
}
