import { createFileRoute } from "@tanstack/react-router";
import { OAuthConsentPage } from "@/features/mcp/oauth-consent-page";

export const Route = createFileRoute("/oauth/authorize")({
  component: RouteComponent,
});

function RouteComponent() {
  return <OAuthConsentPage />;
}
