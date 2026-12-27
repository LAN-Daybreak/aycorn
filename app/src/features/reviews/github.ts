// The token goes directly from this tab to GitHub. Do not include it in
// query keys, URLs, persisted preferences or Aycorn API requests.
const endpoint = "https://api.github.com/graphql";

export function parseRepository(input: string): string | null {
  const repo = input
    .trim()
    .replace(/^https:\/\/github\.com\//i, "")
    .replace(/\/$/, "")
    .replace(/\.git$/i, "");
  if (!/^[a-z\d](?:[a-z\d-]{0,37}[a-z\d])?\/[\w.-]{1,100}$/i.test(repo))
    return null;
  return /^\.{1,2}$/.test(repo.split("/")[1]) ? null : repo;
}

export function parseSource(value: string) {
  const match =
    /^https:\/\/github\.com\/([^/]+\/[^/]+)\/pull\/([1-9]\d*)\/?(?:[#?].*)?$/i.exec(
      value.trim(),
    );
  const repo = parseRepository(match?.[1] ?? value);
  const number = match ? Number(match[2]) : undefined;
  if (!repo || (number && number > 2147483647)) return null;
  return { repo: repo.toLowerCase(), number };
}

type Actor = { login: string };
type Page<T> = { nodes: T[]; pageInfo: { hasNextPage: boolean } };
type Comment = { author: Actor | null; url: string; viewerDidAuthor: boolean };
type Review = Comment & { state: string; commit: { oid: string } | null };
type Thread = {
  path: string;
  isResolved: boolean;
  isOutdated: boolean;
  start: { nodes: Comment[] };
  latest: { nodes: Comment[] };
};

export type Pull = {
  number: number;
  state: "OPEN" | "MERGED" | "CLOSED";
  isCrossRepository: boolean;
  title: string;
  author: Actor | null;
  viewerDidAuthor: boolean;
  isDraft: boolean;
  updatedAt: string;
  headRefName: string;
  headRefOid: string;
  baseRefName: string;
  mergeable: "MERGEABLE" | "CONFLICTING" | "UNKNOWN";
  mergeStateStatus: string;
  reviewDecision: "APPROVED" | "CHANGES_REQUESTED" | "REVIEW_REQUIRED" | null;
  reviewRequests: Page<{ requestedReviewer: Actor | null }> | null;
  latestOpinionatedReviews: Page<Review> | null;
  reviews: { nodes: Review[]; pageInfo: { hasPreviousPage: boolean } } | null;
  reviewThreads: Page<Thread>;
  commits: {
    nodes: { commit: { statusCheckRollup: { state: string } | null } }[];
  };
};

type RepoData = {
  repository: {
    pullRequests: {
      nodes: Pull[];
      pageInfo: { hasNextPage: boolean; endCursor: string | null };
    };
  } | null;
};

const fragments = `
  fragment ReviewInfo on PullRequestReview {
    state author { login } viewerDidAuthor url commit { oid }
  }
  fragment PullInfo on PullRequest {
    state isCrossRepository
    number title updatedAt isDraft author { login } viewerDidAuthor
    headRefName headRefOid baseRefName mergeable mergeStateStatus reviewDecision
    commits(last: 1) { nodes { commit { statusCheckRollup { state } } } }
    reviewRequests(first: 30) {
      pageInfo { hasNextPage }
      nodes { requestedReviewer { ... on User { login } } }
    }
    latestOpinionatedReviews(first: 30) {
      pageInfo { hasNextPage }
      nodes { ...ReviewInfo }
    }
    reviews(last: 30, states: [APPROVED, CHANGES_REQUESTED, COMMENTED]) {
      pageInfo { hasPreviousPage }
      nodes { ...ReviewInfo }
    }
    reviewThreads(first: 50) {
      pageInfo { hasNextPage }
      nodes {
        path isResolved isOutdated
        start: comments(first: 1) { nodes { author { login } viewerDidAuthor url } }
        latest: comments(last: 1) { nodes { author { login } viewerDidAuthor url } }
      }
    }
  }`;

export const pullQuery = `${fragments}
  query ReviewQueue($owner: String!, $name: String!, $after: String) {
    repository(owner: $owner, name: $name) {
      pullRequests(first: 20, after: $after, states: [OPEN], orderBy: {field: UPDATED_AT, direction: DESC}) {
        pageInfo { hasNextPage endCursor }
        nodes {
          ...PullInfo
        }
      }
    }
  }`;

async function request<T>(
  token: string,
  query: string,
  variables: Record<string, unknown>,
  signal: AbortSignal,
) {
  const response = await fetch(endpoint, {
    method: "POST",
    headers: {
      Authorization: "Bearer " + token,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ query, variables }),
    signal: AbortSignal.any([signal, AbortSignal.timeout(25000)]),
    credentials: "omit",
    referrerPolicy: "no-referrer",
    cache: "no-store",
    redirect: "error",
  });
  if (response.status === 401)
    throw new Error("GitHub rejected the token. Reconnect with a valid token.");
  if (
    response.status === 429 ||
    (response.headers.get("x-ratelimit-remaining") === "0" && !response.ok)
  ) {
    throw new Error("GitHub rate limit reached. Try again later.");
  }
  if (!response.ok)
    throw new Error(
      "GitHub request failed (" +
        response.status +
        "). Check repository access and try again.",
    );
  const result: { data?: T; errors?: { type?: string }[] } =
    await response.json();
  if (result.errors?.some((e) => e.type === "RATE_LIMITED"))
    throw new Error("GitHub rate limit reached. Try again later.");
  if (!result.data)
    throw new Error(
      "GitHub could not return review data. Check the token permissions.",
    );
  return { data: result.data, partial: !!result.errors?.length };
}

export async function identify(token: string, signal: AbortSignal) {
  const { data } = await request<{ viewer: Actor }>(
    token,
    "query { viewer { login } }",
    {},
    signal,
  );
  if (!data.viewer?.login)
    throw new Error("GitHub could not verify this account.");
  return data.viewer.login;
}

export function trackedQuery(numbers: number[]) {
  if (
    numbers.length > 20 ||
    numbers.some((n) => !Number.isInteger(n) || n < 1 || n > 2147483647)
  ) {
    throw new Error("Invalid tracked pull requests.");
  }
  // Only validated integers become GraphQL aliases. Fetch closed or older
  // linked work in one request, even when it drops out of the open queue.
  const fields = numbers.map(
    (n) => `pr${n}: pullRequest(number: ${n}) { ...PullInfo }`,
  );
  return `${fragments}
    query Tracked($owner: String!, $name: String!) {
      repository(owner: $owner, name: $name) { ${fields.join("\n")} }
    }`;
}

export async function loadReviews(
  repo: string,
  token: string,
  signal: AbortSignal,
  tracked: number[] = [],
) {
  if (parseRepository(repo) !== repo)
    throw new Error("Invalid repository name.");
  const [owner, name] = repo.split("/");
  const pulls = new Map<number, Pull>();
  let after: string | null = null;
  let partial = false;
  let truncated = true;
  // Bound work for large projects. Always surface incomplete results.
  for (let page = 0; page < 5; page++) {
    const result: { data: RepoData; partial: boolean } =
      await request<RepoData>(token, pullQuery, { owner, name, after }, signal);
    const connection: RepoData["repository"] = result.data.repository;
    if (!connection?.pullRequests)
      throw new Error(
        "Repository unavailable. Check the name and token permissions.",
      );
    partial ||= result.partial;
    const { nodes, pageInfo } = connection.pullRequests;
    for (const pull of nodes) {
      if (pull) pulls.set(pull.number, pull);
      else partial = true;
    }
    if (!pageInfo.hasNextPage) {
      truncated = false;
      break;
    }
    after = pageInfo.endCursor;
    if (!after) break;
  }
  const missing = tracked.filter((n) => !pulls.has(n));
  if (missing.length) {
    const extra = await request<{
      repository: Record<string, Pull | null> | null;
    }>(token, trackedQuery(missing), { owner, name }, signal);
    partial ||= extra.partial;
    for (const pull of Object.values(extra.data.repository ?? {})) {
      if (pull) pulls.set(pull.number, pull);
    }
  }
  return {
    pulls: [...pulls.values()],
    partial,
    truncated,
    unavailable: missing.filter((n) => !pulls.has(n)),
  };
}
