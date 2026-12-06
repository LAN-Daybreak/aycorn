import { BaseLinkPlugin } from "@platejs/link";

import { LinkElementStatic } from "@/components/ui/link-node-static";

export const BaseLinkKit = [
  BaseLinkPlugin.configure({
    options: {
      defaultLinkAttributes: {
        rel: "noopener noreferrer",
        target: "_blank",
      },
    },
  }).withComponent(LinkElementStatic),
];
