import { createFileRoute } from "@tanstack/react-router";
import { MyWorkPage } from "@/features/my-work/my-work-page";
import { parseWorkSearch } from "@/features/my-work/work-queue";

export const Route = createFileRoute("/usage")({
  validateSearch: parseWorkSearch,
  component: RouteComponent,
});

function RouteComponent() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  return (
    <MyWorkPage
      search={search}
      onChange={(next) => navigate({ search: next, replace: true })}
    />
  );
}
