import type { Pull } from "./github.ts";
import type { reviewStatus } from "./review-status.ts";

export type Source = {
  repo: string;
  // A null task ID follows an explicit PR URL without a task association.
  links: Record<number, number | null>;
};

export type ReviewItem = {
  repo: string;
  pr: Pull;
  status: ReturnType<typeof reviewStatus>;
  parent?: number;
};

export type OrderedReviewItem = {
  item: ReviewItem;
  depth: number;
};

export type RepoGroup = {
  repo: string;
  items: OrderedReviewItem[];
  needsMeCount: number;
  latestUpdatedAt: string;
};

export const PRIMARY_GROUPS = ["All", "Needs me"] as const;
export const MORE_GROUPS = [
  "Mine",
  "Waiting",
  "Ready to verify",
  "Drafts",
  "Finished",
] as const;

export const ALL_GROUPS = [...PRIMARY_GROUPS, ...MORE_GROUPS] as const;
export type Group = (typeof ALL_GROUPS)[number];

const groupPredicates: Record<Group, (item: ReviewItem) => boolean> = {
  All: () => true,
  "Needs me": (r) => r.status.needsMe,
  Mine: (r) => r.pr.viewerDidAuthor && r.pr.state === "OPEN",
  Waiting: (r) => ["Waiting", "With author"].includes(r.status.label),
  "Ready to verify": (r) => r.status.label === "Ready to verify",
  Drafts: (r) => r.pr.isDraft && r.pr.state === "OPEN",
  Finished: (r) => r.pr.state !== "OPEN",
};

export const matchesGroup = (item: ReviewItem, group: Group): boolean =>
  groupPredicates[group](item);

export const matchesSearch = (item: ReviewItem, rawQuery: string): boolean => {
  const query = rawQuery.trim().toLowerCase();
  if (!query) return true;
  const { pr, repo } = item;
  return [
    `${repo}#${pr.number}`,
    `#${pr.number}`,
    repo,
    pr.title,
    `@${pr.author?.login ?? "ghost"}`,
    pr.headRefName,
    pr.baseRefName,
  ].some((value) => value.toLowerCase().includes(query));
};

const compareItems = (a: ReviewItem, b: ReviewItem): number =>
  Number(b.status.needsMe) - Number(a.status.needsMe) ||
  Number(b.pr.state === "OPEN") - Number(a.pr.state === "OPEN") ||
  b.pr.updatedAt.localeCompare(a.pr.updatedAt) ||
  b.pr.number - a.pr.number;

export const orderRepoStack = (items: ReviewItem[]): OrderedReviewItem[] => {
  const sorted = [...items].sort(compareItems);
  const byNumber = new Map(sorted.map((item) => [item.pr.number, item]));
  const children = new Map<number, ReviewItem[]>();

  for (const item of sorted) {
    if (
      item.parent !== undefined &&
      item.parent !== item.pr.number &&
      byNumber.has(item.parent)
    ) {
      const list = children.get(item.parent) ?? [];
      list.push(item);
      children.set(item.parent, list);
    }
  }

  const ordered: OrderedReviewItem[] = [];
  const visited = new Set<number>();

  const visit = (item: ReviewItem, depth: number) => {
    if (visited.has(item.pr.number)) return;
    visited.add(item.pr.number);
    ordered.push({ item, depth: Math.min(depth, 2) });
    const nested = children.get(item.pr.number);
    if (!nested) return;
    for (const child of nested) {
      visit(child, depth + 1);
    }
  };

  for (const item of sorted) {
    const hasVisibleParent =
      item.parent !== undefined &&
      item.parent !== item.pr.number &&
      byNumber.has(item.parent);
    if (!hasVisibleParent) {
      visit(item, 0);
    }
  }

  // Fallback for any pathological cycle so no PR is ever hidden.
  for (const item of sorted) {
    if (!visited.has(item.pr.number)) {
      visit(item, 0);
    }
  }

  return ordered;
};

export const buildRepoGroups = (
  items: ReviewItem[],
  options: {
    selectedRepos: string[];
    search: string;
    group: Group;
  },
): RepoGroup[] => {
  const selectedSet = options.selectedRepos.length
    ? new Set(options.selectedRepos)
    : null;
  const byRepo = new Map<string, ReviewItem[]>();

  for (const item of items) {
    if (selectedSet && !selectedSet.has(item.repo)) continue;
    if (!matchesSearch(item, options.search)) continue;
    if (!matchesGroup(item, options.group)) continue;
    const list = byRepo.get(item.repo) ?? [];
    list.push(item);
    byRepo.set(item.repo, list);
  }

  const groups: RepoGroup[] = [];
  for (const [repo, repoItems] of byRepo) {
    const ordered = orderRepoStack(repoItems);
    let needsMeCount = 0;
    let latestUpdatedAt = "";
    for (const item of repoItems) {
      if (item.status.needsMe) needsMeCount += 1;
      if (item.pr.updatedAt > latestUpdatedAt) {
        latestUpdatedAt = item.pr.updatedAt;
      }
    }
    groups.push({
      repo,
      items: ordered,
      needsMeCount,
      latestUpdatedAt,
    });
  }

  return groups.sort(
    (a, b) =>
      b.items.length - a.items.length ||
      b.needsMeCount - a.needsMeCount ||
      b.latestUpdatedAt.localeCompare(a.latestUpdatedAt) ||
      a.repo.localeCompare(b.repo),
  );
};

export const countByGroup = (
  items: ReviewItem[],
  options: {
    selectedRepos: string[];
    search: string;
  },
): Record<Group, number> => {
  const selectedSet = options.selectedRepos.length
    ? new Set(options.selectedRepos)
    : null;
  const counts = Object.fromEntries(
    ALL_GROUPS.map((group) => [group, 0]),
  ) as Record<Group, number>;

  for (const item of items) {
    if (selectedSet && !selectedSet.has(item.repo)) continue;
    if (!matchesSearch(item, options.search)) continue;
    for (const group of ALL_GROUPS) {
      if (matchesGroup(item, group)) {
        counts[group] += 1;
      }
    }
  }

  return counts;
};

export const countByRepo = (
  sources: Source[],
  items: ReviewItem[],
  options: {
    search: string;
    group: Group;
  },
): Map<string, number> => {
  const counts = new Map<string, number>(sources.map((s) => [s.repo, 0]));
  for (const item of items) {
    if (!matchesSearch(item, options.search)) continue;
    if (!matchesGroup(item, options.group)) continue;
    counts.set(item.repo, (counts.get(item.repo) ?? 0) + 1);
  }
  return counts;
};
