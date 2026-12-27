import { useMemo } from "react";
import { Link } from "@tanstack/react-router";
import {
  ArrowDownWideNarrow,
  CheckCheck,
  CircleAlert,
  CirclePlay,
  OctagonMinus,
  ScanEye,
} from "lucide-react";
import {
  Page,
  PageContent,
  PageHeader,
  PageTitle,
} from "@/components/page/Page";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Empty, EmptyDescription } from "@/components/ui/empty";
import { ItemGroup } from "@/components/ui/item";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Skeleton } from "@/components/ui/skeleton";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useAuthMeQuery } from "@/features/auth/queries/useAuthQuery";
import { AssigneePicker } from "@/features/my-work/my-work-page/assignee-picker";
import { WorkRow } from "@/features/my-work/my-work-page/work-row";
import { useMyWorkQuery } from "@/features/my-work/queries/useMyWorkQuery";
import { groupWork, type WorkSearch } from "@/features/my-work/work-queue";
import { ProjectIcon } from "@/features/projects/project-icon";
import { cn } from "@/lib/utils";
import { EMPTY_ARRAY } from "@/utils/empty-array";

const tabs = [
  {
    key: "actionable",
    label: "Actionable",
    icon: CirclePlay,
    color: "text-brand",
    empty: "No tasks are ready to work on.",
  },
  {
    key: "blocked",
    label: "Blocked",
    icon: OctagonMinus,
    color: "text-destructive",
    empty: "No tasks are blocked.",
  },
  {
    key: "review",
    label: "In review",
    icon: ScanEye,
    color: "text-muted-foreground",
    empty: "No tasks are in a review stage.",
  },
] as const;

type Props = {
  search: WorkSearch;
  onChange: (search: WorkSearch) => void;
};

export function MyWorkPage({ search, onChange }: Props) {
  const { data: user } = useAuthMeQuery();
  const { data, isPending, isError, refetch } = useMyWorkQuery(search.assignee);
  const tasks = data ?? EMPTY_ARRAY;
  const { queues, projects } = useMemo(
    () => groupWork(tasks, search.sort),
    [tasks, search.sort],
  );
  const current =
    search.queue ??
    tabs.find(({ key }) => queues[key].length)?.key ??
    "actionable";
  const description = tasks.length
    ? `${tasks.length} open task${tasks.length === 1 ? "" : "s"} in ${projects.length} active project${projects.length === 1 ? "" : "s"}`
    : "Open tasks across active projects, including unscheduled work.";

  if (!user) return null;

  return (
    <Page>
      <PageHeader breadcrumb={["My Work"]} />
      <PageContent>
        <div
          className="flex flex-wrap items-center justify-between gap-3"
          data-no-drag-select
        >
          <PageTitle title="My Work" description={description} />
          <div className="flex max-w-full flex-wrap items-center gap-2">
            <AssigneePicker
              userName={user.name}
              selected={search.assignee}
              onChange={(assignee) => onChange({ assignee, sort: search.sort })}
            />
            <Select
              value={search.sort ?? "priority"}
              onValueChange={(value) =>
                onChange({
                  ...search,
                  sort: value === "age" ? "age" : undefined,
                })
              }
            >
              <SelectTrigger aria-label="Sort tasks">
                <ArrowDownWideNarrow />
                <SelectValue />
              </SelectTrigger>
              <SelectContent align="end">
                <SelectItem value="priority">Priority first</SelectItem>
                <SelectItem value="age">Oldest first</SelectItem>
              </SelectContent>
            </Select>
          </div>
        </div>

        {isError && (
          <div
            role="alert"
            className="flex items-center gap-2 rounded-lg border p-3 text-sm"
          >
            <CircleAlert className="size-4 shrink-0 text-destructive" />
            {data
              ? "Couldn’t refresh tasks. Showing the last update."
              : "Couldn’t load tasks."}
            <Button
              className="ml-auto"
              size="sm"
              variant="outline"
              onClick={() => void refetch()}
            >
              Retry
            </Button>
          </div>
        )}
        {isPending && (
          <div
            className="space-y-3"
            role="status"
            aria-label="Loading assigned tasks"
          >
            <Skeleton className="h-12 w-full" />
            <Skeleton className="h-20 w-full" />
            <Skeleton className="h-20 w-full" />
          </div>
        )}
        {data && tasks.length === 0 && (
          <Empty className="border">
            <div className="flex flex-col items-center gap-2">
              <CheckCheck className="size-8 text-brand" />
              <h2 className="font-medium">No open tasks</h2>
              <EmptyDescription className="max-w-md wrap-anywhere">
                No open tasks are assigned to {search.assignee ?? user.name} in
                active projects. If you use a different name on tasks, choose it
                in the assignee menu.
              </EmptyDescription>
            </div>
            <Button variant="outline" asChild>
              <Link to="/">Browse projects</Link>
            </Button>
          </Empty>
        )}
        {tasks.length > 0 && (
          <div
            data-no-drag-select
            className="grid items-start gap-6 @4xl/main:grid-cols-[minmax(0,1fr)_16rem]"
          >
            <Tabs
              value={current}
              onValueChange={(value) => {
                const tab = tabs.find(({ key }) => key === value);
                if (tab) onChange({ ...search, queue: tab.key });
              }}
              className="min-w-0 gap-3"
            >
              <TabsList
                aria-label="Work queues"
                className="grid h-auto w-full grid-cols-3"
              >
                {tabs.map(({ key, label, icon: Icon, color }) => (
                  <TabsTrigger
                    key={key}
                    value={key}
                    className="h-auto flex-col gap-1 px-1 py-2 text-xs @lg/main:flex-row @lg/main:gap-2 @lg/main:text-sm"
                  >
                    <Icon className={cn("hidden @lg/main:block", color)} />
                    {label}
                    <Badge variant="secondary" className="tabular-nums">
                      {queues[key].length}
                    </Badge>
                  </TabsTrigger>
                ))}
              </TabsList>
              {tabs.map(({ key, empty }) => (
                <TabsContent key={key} value={key}>
                  {queues[key].length ? (
                    <ItemGroup className="rounded-lg border bg-card">
                      {queues[key].map((item) => (
                        <WorkRow key={item.ID} item={item} />
                      ))}
                    </ItemGroup>
                  ) : (
                    <Empty className="border">
                      <EmptyDescription>{empty}</EmptyDescription>
                    </Empty>
                  )}
                </TabsContent>
              ))}
            </Tabs>

            <aside
              className="min-w-0 rounded-lg border bg-card p-4"
              aria-label="Active projects"
            >
              <h2 className="mb-2 text-sm font-semibold">Active projects</h2>
              <ul>
                {projects.map(({ project, count }) => (
                  <li key={project.ID}>
                    <Link
                      to="/project/$projectId"
                      params={{ projectId: String(project.ID) }}
                      className="-mx-2 flex items-center gap-2 rounded-md p-2 text-sm hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <ProjectIcon project={project} />
                      <span className="min-w-0 wrap-anywhere">
                        {project.Name || "Untitled project"}
                      </span>
                      <span className="ml-auto text-xs text-muted-foreground tabular-nums">
                        {count}
                        <span className="sr-only"> open tasks</span>
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            </aside>
          </div>
        )}
      </PageContent>
    </Page>
  );
}
