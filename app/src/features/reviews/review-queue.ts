import { parseRepository, type Pull } from "./github.ts";
import type { ReviewTone, ShortLabel, reviewStatus } from "./review-status.ts";

export type TaskLink = {
  id: number;
  // Null for legacy links saved before TimeCreated was captured.
  createdAt: string | null;
};

export type Source = {
  repo: string;
  // A null value tracks an explicit PR URL without a task association.
  links: Record<number, TaskLink | null>;
};

const MAX_REPOS = 5;
const MAX_TRACKED_PRS = 20;
const MAX_PR_NUMBER = 2147483647;

const isPositiveInt = (value: unknown): value is number =>
  typeof value === "number" &&
  Number.isSafeInteger(value) &&
  value >= 1 &&
  value <= MAX_PR_NUMBER;

const normalizeTaskLink = (value: unknown): TaskLink | null | undefined => {
  if (value === null) return null;
  if (isPositiveInt(value)) return { id: value, createdAt: null };
  if (typeof value === "object" && !Array.isArray(value)) {
    const record = value as Record<string, unknown>;
    if (!isPositiveInt(record.id)) return undefined;
    const createdAt =
      typeof record.createdAt === "string" && record.createdAt.length > 0
        ? record.createdAt
        : null;
    return { id: record.id, createdAt };
  }
  return undefined;
};

// Defend against corrupted or manually edited localStorage values.
export const normalizeSources = (raw: unknown): Source[] => {
  if (!Array.isArray(raw)) return [];
  const seen = new Set<string>();
  const normalized: Source[] = [];
  for (const entry of raw) {
    if (normalized.length >= MAX_REPOS) break;
    if (typeof entry !== "object" || entry === null || Array.isArray(entry)) {
      continue;
    }
    const record = entry as Record<string, unknown>;
    if (typeof record.repo !== "string") continue;
    const parsedRepo = parseRepository(record.repo)?.toLowerCase();
    if (!parsedRepo || seen.has(parsedRepo)) continue;
    seen.add(parsedRepo);

    const links: Record<number, TaskLink | null> = {};
    if (
      typeof record.links === "object" &&
      record.links !== null &&
      !Array.isArray(record.links)
    ) {
      let count = 0;
      for (const [key, val] of Object.entries(
        record.links as Record<string, unknown>,
      )) {
        if (count >= MAX_TRACKED_PRS) break;
        if (!/^[1-9]\d*$/.test(key)) continue;
        const num = Number(key);
        if (!isPositiveInt(num)) continue;
        const link = normalizeTaskLink(val);
        if (link === undefined) continue;
        links[num] = link;
        count += 1;
      }
    }
    normalized.push({ repo: parsedRepo, links });
  }
  return normalized;
};

export const resolveLinkedTask = <T extends { TimeCreated?: string | null }>(
  link: TaskLink | null | undefined,
  tasks: Map<number, T>,
): T | undefined => {
  if (!link) return undefined;
  const task = tasks.get(link.id);
  if (!task) return undefined;
  if (link.createdAt && task.TimeCreated && task.TimeCreated !== link.createdAt) {
    return undefined;
  }
  return task;
};

const REVIEW_STORAGE_KEY_RE = /^aycorn\.reviews\.[^.]+\.(\d+)\./;

export const clearProjectReviewStorage = (projectIds: readonly number[]): void => {
  if (typeof window === "undefined" || !projectIds.length) return;
  const idSet = new Set(projectIds);
  try {
    const keysToRemove: string[] = [];
    for (let i = 0; i < window.localStorage.length; i += 1) {
      const key = window.localStorage.key(i);
      if (!key) continue;
      const match = REVIEW_STORAGE_KEY_RE.exec(key);
      if (match && idSet.has(Number(match[1]))) {
        keysToRemove.push(key);
      }
    }
    for (const key of keysToRemove) {
      window.localStorage.removeItem(key);
    }
  } catch {
    // Ignore storage access errors in restricted browsing contexts.
  }
};

export type ReviewItem = {
  repo: string;
  pr: Pull;
  status: ReturnType<typeof reviewStatus>;
  parent?: number;
};

export type StackSummary = {
  ready: number;
  total: number;
  tone: ReviewTone;
  breakdown: { label: ShortLabel; tone: ReviewTone; count: number }[];
};

export type ReviewTreeNode = {
  item: ReviewItem;
  depth: number;
  children: ReviewTreeNode[];
  // Covers this PR and every visible descendant; null without children.
  stack: StackSummary | null;
};

export type RepoGroup = {
  repo: string;
  nodes: ReviewTreeNode[];
  count: number;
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

const BREAKDOWN_ORDER: ShortLabel[] = [
  "Conflicts",
  "Failing",
  "Review",
  "Waiting",
  "Open",
  "Draft",
  "Ready",
  "Merged",
  "Closed",
];

// A blocked PR counts as blocked in its stack even when its own label asks for
// something else, so the breakdown always explains a red counter.
const stackEntry = ({
  pr,
  status,
}: ReviewItem): { label: ShortLabel; tone: ReviewTone } => {
  if (pr.state === "OPEN" && status.conflict)
    return { label: "Conflicts", tone: "blocked" };
  if (pr.state === "OPEN" && status.failing)
    return { label: "Failing", tone: "blocked" };
  return { label: status.shortLabel, tone: status.tone };
};

const summarizeStack = (items: ReviewItem[]): StackSummary => {
  const entries = items.map(stackEntry);
  const breakdown = BREAKDOWN_ORDER.flatMap((label) => {
    const matching = entries.filter((entry) => entry.label === label);
    return matching.length
      ? [{ label, tone: matching[0].tone, count: matching.length }]
      : [];
  });
  const ready = entries.filter(
    ({ label }) => label === "Ready" || label === "Merged",
  ).length;
  const tone =
    ready === items.length
      ? "ready"
      : entries.some((entry) => entry.tone === "blocked")
        ? "blocked"
        : "attention";
  return { ready, total: items.length, tone, breakdown };
};

export const buildReviewTree = (items: ReviewItem[]): ReviewTreeNode[] => {
  const sorted = [...items].sort(compareItems);
  const byNumber = new Map(sorted.map((item) => [item.pr.number, item]));
  const parentOf = (item: ReviewItem) =>
    item.parent === undefined ? undefined : byNumber.get(item.parent);
  const inCycle = (item: ReviewItem) => {
    const seen = new Set<ReviewItem>();
    let ancestor = parentOf(item);
    while (ancestor && !seen.has(ancestor)) {
      if (ancestor === item) return true;
      seen.add(ancestor);
      ancestor = parentOf(ancestor);
    }
    return false;
  };

  const roots: ReviewItem[] = [];
  const children = new Map<ReviewItem, ReviewItem[]>();
  for (const item of sorted) {
    const parent = parentOf(item);
    // PRs in a branch cycle have no real parent, so each stays top-level.
    if (!parent || inCycle(item)) {
      roots.push(item);
      continue;
    }
    children.set(parent, [...(children.get(parent) ?? []), item]);
  }

  const build = (
    item: ReviewItem,
    depth: number,
  ): { node: ReviewTreeNode; members: ReviewItem[] } => {
    const nested = (children.get(item) ?? []).map((child) =>
      build(child, depth + 1),
    );
    const members = [item, ...nested.flatMap((child) => child.members)];
    return {
      node: {
        item,
        depth,
        children: nested.map((child) => child.node),
        stack: nested.length ? summarizeStack(members) : null,
      },
      members,
    };
  };

  return roots.map((item) => build(item, 0).node);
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
      nodes: buildReviewTree(repoItems),
      count: repoItems.length,
      needsMeCount,
      latestUpdatedAt,
    });
  }

  return groups.sort(
    (a, b) =>
      b.count - a.count ||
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
