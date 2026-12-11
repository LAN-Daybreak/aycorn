import type { PlateElementProps } from "platejs/react";

import { useBlockSelectable } from "@platejs/selection/react";
import { type VariantProps, cva } from "class-variance-authority";
import { Link2Icon, PlusIcon } from "lucide-react";
import { NodeApi } from "platejs";
import { PlateElement, useEditorSelector } from "platejs/react";
import { toast } from "sonner";

import {
  buildDocumentLinkHref,
  getHeadingSlugMap,
  headingDomId,
} from "@/features/editor/document-headings";
import { useDocumentLinkContext } from "@/features/editor/document-link-context";
import { cn } from "@/lib/utils";
import { copyToClipboard } from "@/utils/clipboard";

const headingVariants = cva("group/heading relative mb-1 scroll-mt-6", {
  variants: {
    variant: {
      h1: "mt-[1.6em] pb-1 font-bold font-heading text-4xl",
      h2: "mt-[1.4em] pb-px font-heading font-semibold text-2xl tracking-tight",
      h3: "mt-[1em] pb-px font-heading font-semibold text-xl tracking-tight",
      h4: "mt-[0.75em] font-heading font-semibold text-lg tracking-tight",
      h5: "mt-[0.75em] font-semibold text-lg tracking-tight",
      h6: "mt-[0.75em] font-semibold text-base tracking-tight",
    },
  },
});

export function HeadingElement({
  variant = "h1",
  ...props
}: PlateElementProps & VariantProps<typeof headingVariants>) {
  const { props: selectableProps } = useBlockSelectable();
  const { activeDocumentId, activeDocumentTitle, onInsertSectionLink } =
    useDocumentLinkContext();

  const slug = useEditorSelector(
    (editor) => {
      if (!activeDocumentId) return undefined;
      return getHeadingSlugMap(editor.children).get(props.element);
    },
    [activeDocumentId, props.element],
  );

  const handleCopySectionLink = async () => {
    if (!activeDocumentId || !slug) return;
    const href = buildDocumentLinkHref(activeDocumentId, slug);
    try {
      await copyToClipboard(href);
      toast("Copied section link");
    } catch {
      toast.error("Failed to copy section link");
    }
  };

  const handleInsertSection = () => {
    if (!activeDocumentId || !slug || !onInsertSectionLink) return;
    const text = NodeApi.string(props.element).trim();
    onInsertSectionLink(
      activeDocumentId,
      activeDocumentTitle ?? "",
      text,
      slug,
    );
  };

  return (
    <PlateElement
      as={variant!}
      {...props}
      {...selectableProps}
      attributes={{
        ...props.attributes,
        ...(slug
          ? { id: headingDomId(slug), "data-heading-slug": slug }
          : {}),
      }}
      className={cn(headingVariants({ variant }), selectableProps.className)}
    >
      {props.children}
      {activeDocumentId && slug && (
        <span
          contentEditable={false}
          className="ml-2 inline-flex select-none items-center gap-0.5 align-middle opacity-0 transition-opacity group-hover/heading:opacity-100 focus-within:opacity-100"
        >
          <button
            type="button"
            aria-label="Copy section link"
            title="Copy section link"
            onMouseDown={(e) => e.preventDefault()}
            onClick={(e) => {
              e.preventDefault();
              e.stopPropagation();
              void handleCopySectionLink();
            }}
            className="inline-flex size-6 items-center justify-center rounded-sm text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <Link2Icon className="size-3.5" />
          </button>
          {onInsertSectionLink && (
            <button
              type="button"
              aria-label="Insert section link into task"
              title="Insert section link into task"
              onMouseDown={(e) => e.preventDefault()}
              onClick={(e) => {
                e.preventDefault();
                e.stopPropagation();
                handleInsertSection();
              }}
              className="inline-flex size-6 items-center justify-center rounded-sm text-muted-foreground hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <PlusIcon className="size-3.5" />
            </button>
          )}
        </span>
      )}
    </PlateElement>
  );
}

export function H1Element(props: PlateElementProps) {
  return <HeadingElement variant="h1" {...props} />;
}

export function H2Element(props: PlateElementProps) {
  return <HeadingElement variant="h2" {...props} />;
}

export function H3Element(props: PlateElementProps) {
  return <HeadingElement variant="h3" {...props} />;
}

export function H4Element(props: PlateElementProps) {
  return <HeadingElement variant="h4" {...props} />;
}

export function H5Element(props: PlateElementProps) {
  return <HeadingElement variant="h5" {...props} />;
}

export function H6Element(props: PlateElementProps) {
  return <HeadingElement variant="h6" {...props} />;
}
