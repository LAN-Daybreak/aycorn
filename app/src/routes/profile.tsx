import { createFileRoute } from "@tanstack/react-router";
import {
  Page,
  PageContent,
  PageHeader,
  PageTitle,
} from "@/components/page/Page";
import { ChangePasswordForm } from "@/features/auth/change-password-form";
import { ProfileAccountCard } from "@/features/auth/profile-account-card";

export const Route = createFileRoute("/profile")({
  component: RouteComponent,
});

function RouteComponent() {
  return (
    <Page>
      <PageHeader breadcrumb={["Profile"]} />
      <PageContent>
        <PageTitle
          title="Profile"
          description="View your account details and update your password."
        />
        <div className="flex flex-col gap-6 max-w-xl">
          <ProfileAccountCard />
          <ChangePasswordForm />
        </div>
      </PageContent>
    </Page>
  );
}
