import { strict as assert } from "node:assert";
import test from "node:test";
import {
  identify,
  loadReviews,
  parseSource,
  trackedQuery,
} from "../src/features/reviews/github.ts";
import {
  buildRepoGroups,
  countByGroup,
  countByRepo,
  orderRepoStack,
} from "../src/features/reviews/review-queue.ts";
import { reviewStatus } from "../src/features/reviews/review-status.ts";

const page = (nodes = [], more = false) => ({
  nodes,
  pageInfo: {
    hasNextPage: more,
    hasPreviousPage: more,
    endCursor: more ? "next" : null,
  },
});
const checks = (state) =>
  page([{ commit: { statusCheckRollup: state ? { state } : null } }]);
function pull(options = {}) {
  return {
    number: 1,
    viewerDidAuthor: false,
    isDraft: false,
    state: "OPEN",
    mergeStateStatus: "CLEAN",
    mergeable: "MERGEABLE",
    headRefOid: "head",
    reviewDecision: "APPROVED",
    reviewRequests: page(),
    reviews: page(),
    latestOpinionatedReviews: page([
      { state: "APPROVED", commit: { oid: "head" } },
    ]),
    reviewThreads: page(),
    commits: checks("SUCCESS"),
    ...options,
  };
}
const status = (options = {}, partial = false) =>
  reviewStatus(pull(options), "me", partial);

test("only GitHub repository names and pull request URLs are accepted", () => {
  assert.deepEqual(parseSource(" Owner/My.App "), {
    repo: "owner/my.app",
    number: undefined,
  });
  assert.equal(
    parseSource("https://github.com/Owner/repo.git/").repo,
    "owner/repo",
  );
  assert.deepEqual(
    parseSource("https://github.com/Owner/repo/pull/42#discussion"),
    { repo: "owner/repo", number: 42 },
  );
  for (const input of [
    "owner/..",
    "a/b/c",
    "http://github.com/a/b",
    "https://github.com.evil/a/b",
    "https://github.com/a/b/pull/0",
    "https://github.com/a/b/pull/2147483648",
    "https://example.org/a/b/pull/4",
    "owner/name?secret",
  ])
    assert.equal(parseSource(input), null);
  for (const numbers of [[0], ["1) { title }"], [2.5], Array(21).fill(1)])
    assert.throws(() => trackedQuery(numbers), /Invalid/);
});

test("check states stay distinct and incomplete or stale information prevents a ready verdict", () => {
  assert.equal(status().label, "Ready to verify");
  assert.equal(status({ commits: checks(null) }).checkLabel, "No checks");
  assert.equal(
    status({ commits: checks("PENDING") }).checkLabel,
    "Checks pending",
  );
  assert.equal(
    status({ commits: checks(null) }, true).checkLabel,
    "Checks unknown",
  );
  assert.equal(status({}, true).label, "Check GitHub");
  for (const options of [
    { commits: checks(null) },
    { commits: checks("PENDING") },
    { mergeable: "UNKNOWN" },
    { mergeStateStatus: "BEHIND" },
    { reviewThreads: page([], true) },
    { reviews: null },
    { reviewRequests: null },
    { reviewDecision: null },
    {
      latestOpinionatedReviews: page([
        { state: "APPROVED", commit: { oid: "old" } },
      ]),
    },
    { reviewThreads: page([{ isResolved: false }]) },
  ])
    assert.notEqual(status(options).label, "Ready to verify");
});

test("reviewer sees requests, changes since review and unresolved replies", () => {
  const request = {
    reviewRequests: page([{ requestedReviewer: { login: "me" } }]),
  };
  assert.equal(status(request).label, "Review requested");
  assert.equal(status({ ...request, isDraft: true }).needsMe, false);
  const review = {
    viewerDidAuthor: true,
    state: "CHANGES_REQUESTED",
    commit: { oid: "then" },
  };
  assert.equal(status({ reviews: page([review]) }).label, "Review updates");
  assert.equal(
    status({
      latestOpinionatedReviews: page([review]),
      reviews: page([], true),
    }).newHead,
    true,
  );
  const thread = {
    start: page([{ viewerDidAuthor: true }]),
    latest: page([{ viewerDidAuthor: false }]),
    isResolved: false,
  };
  const current = status({
    reviewThreads: page([
      thread,
      { ...thread, isResolved: true },
      { ...thread, latest: thread.start },
    ]),
  });
  assert.equal(current.label, "Check replies");
  assert.equal(current.replies.length, 1);
  assert.equal(current.threads.length, 2);
});

test("author actions prioritize conflicts and failing checks over feedback", () => {
  const own = { viewerDidAuthor: true, reviewDecision: "CHANGES_REQUESTED" };
  assert.equal(status(own).label, "Address feedback");
  assert.equal(
    status({ ...own, commits: checks("ERROR") }).label,
    "Fix checks",
  );
  assert.equal(
    status({ ...own, mergeable: "CONFLICTING", commits: checks("FAILURE") })
      .label,
    "Resolve conflicts",
  );
  assert.equal(status({ ...own, state: "CLOSED" }).label, "Closed");
  assert.equal(status({ ...own, state: "MERGED" }).label, "Merged");
  assert.equal(status({ ...own, state: "CLOSED" }).needsMe, false);
});

test("only sends tokens to GitHub as headers and uses read queries", async (t) => {
  const token = "example-only-secret";
  const signal = new AbortController().signal;
  const mock = t.mock.method(globalThis, "fetch", async (endpoint, options) => {
    assert.equal(endpoint, "https://api.github.com/graphql");
    assert.equal(options.headers.Authorization, "Bearer " + token);
    assert.equal(options.body.includes(token), false);
    assert.equal(options.redirect, "error");
    assert.equal(options.credentials, "omit");
    assert.equal(options.referrerPolicy, "no-referrer");
    assert.doesNotMatch(options.body, /mutation\s/i);
    return Response.json({ data: { viewer: { login: "me" } } });
  });
  assert.equal(await identify(token, signal), "me");
  await assert.rejects(
    loadReviews("https://example.com/a/b", token, signal),
    /Invalid/,
  );
  assert.equal(mock.mock.callCount(), 1);
});

test("pages deduplicate changing PRs and fetch closed and missing links in one batch", async (t) => {
  const requests = [];
  t.mock.method(globalThis, "fetch", async (_, options) => {
    const { query, variables } = JSON.parse(options.body);
    requests.push(variables);
    if (query.includes("query Tracked")) {
      assert.match(query, /pr3:/);
      assert.doesNotMatch(query, /pr1:/);
      return Response.json({
        data: {
          repository: { pr3: pull({ number: 3, state: "MERGED" }), pr4: null },
        },
        errors: [{ type: "NOT_FOUND" }],
      });
    }
    const pullRequests = variables.after
      ? page([pull(), pull({ number: 2 })])
      : page([pull()], true);
    return Response.json({ data: { repository: { pullRequests } } });
  });
  const result = await loadReviews(
    "team/repo",
    "example",
    new AbortController().signal,
    [1, 3, 4],
  );
  assert.deepEqual(
    requests.map((r) => r.after),
    [null, "next", undefined],
  );
  assert.deepEqual(
    result.pulls.map((p) => p.number),
    [1, 2, 3],
  );
  assert.equal(result.pulls[2].state, "MERGED");
  assert.deepEqual(result.unavailable, [4]);
  assert.equal(result.partial, true);
  assert.equal(result.truncated, false);
});

test("busy repositories stop after five pages and mark truncation", async (t) => {
  const mock = t.mock.method(globalThis, "fetch", async () =>
    Response.json({
      data: { repository: { pullRequests: page([pull()], true) } },
    }),
  );
  const result = await loadReviews(
    "team/repo",
    "example",
    new AbortController().signal,
  );
  assert.equal(result.truncated, true);
  assert.equal(mock.mock.callCount(), 5);
});

test("access, rate limit and network cancellation do not yield empty success", async (t) => {
  const controller = new AbortController();
  const responses = [
    new Response("", { status: 401 }),
    new Response("", { status: 429 }),
    Response.json({ data: { repository: null } }),
  ];
  t.mock.method(globalThis, "fetch", async (_, opts) => {
    opts.signal.throwIfAborted();
    return responses.shift();
  });
  const read = () => loadReviews("team/repo", "example", controller.signal);
  await assert.rejects(read(), /rejected/);
  await assert.rejects(read(), /rate limit/);
  await assert.rejects(read(), /unavailable/);
  controller.abort();
  await assert.rejects(read(), { name: "AbortError" });
});

function reviewItem(repo, number, options = {}, parent = undefined) {
  const pr = pull({
    number,
    title: `PR #${number}`,
    author: { login: "maya" },
    headRefName: `feat/pr-${number}`,
    baseRefName: "main",
    updatedAt: `2026-12-28T0${Math.min(number, 9)}:00:00Z`,
    ...options,
  });
  return {
    repo,
    pr,
    status: reviewStatus(pr, "me"),
    parent,
  };
}

test("repo groups sort by most matching PRs first and support repo and branch filtering", () => {
  const items = [
    reviewItem("lan-daybreak/lunark-agent", 5, {
      headRefName: "fix/agent-safeguards",
      baseRefName: "develop",
    }),
    reviewItem("lan-daybreak/aycorn", 28, {
      headRefName: "fix/aycorn-reliability",
      baseRefName: "main",
    }),
    reviewItem(
      "lan-daybreak/aycorn",
      29,
      {
        headRefName: "feat/aycorn-github-reviews",
        baseRefName: "fix/aycorn-reliability",
      },
      28,
    ),
    reviewItem("lan-daybreak/aycorn", 30, {
      headRefName: "chore/cleanup",
      baseRefName: "main",
      reviewRequests: page([{ requestedReviewer: { login: "me" } }]),
    }),
    reviewItem("lan-daybreak/lunark-frontend", 9, {
      headRefName: "fix/shell-presets",
      baseRefName: "develop",
      reviewRequests: page([{ requestedReviewer: { login: "me" } }]),
    }),
    reviewItem("lan-daybreak/lunark-frontend", 4, {
      headRefName: "chore/ui-cleanup",
      baseRefName: "develop",
    }),
  ];

  const allGroups = buildRepoGroups(items, {
    selectedRepos: [],
    search: "",
    group: "All",
  });
  assert.deepEqual(
    allGroups.map((g) => [g.repo, g.items.length]),
    [
      ["lan-daybreak/aycorn", 3],
      ["lan-daybreak/lunark-frontend", 2],
      ["lan-daybreak/lunark-agent", 1],
    ],
  );

  // Selected repo filter narrows groups and updates filter counts.
  const filteredGroups = buildRepoGroups(items, {
    selectedRepos: ["lan-daybreak/lunark-frontend"],
    search: "",
    group: "All",
  });
  assert.deepEqual(
    filteredGroups.map((g) => g.repo),
    ["lan-daybreak/lunark-frontend"],
  );
  assert.equal(
    countByGroup(items, {
      selectedRepos: ["lan-daybreak/lunark-frontend"],
      search: "",
    })["Needs me"],
    1,
  );

  // Branch search finds matching PRs by source or target branch.
  const branchMatch = buildRepoGroups(items, {
    selectedRepos: [],
    search: "fix/aycorn-reliability",
    group: "All",
  });
  assert.deepEqual(
    branchMatch[0].items.map((x) => x.item.pr.number),
    [28, 29],
  );

  // Repo counts reflect active group filter.
  const sources = [
    { repo: "lan-daybreak/aycorn", links: {} },
    { repo: "lan-daybreak/lunark-frontend", links: {} },
    { repo: "lan-daybreak/lunark-agent", links: {} },
  ];
  const needsMeRepoCounts = countByRepo(sources, items, {
    search: "",
    group: "Needs me",
  });
  assert.equal(needsMeRepoCounts.get("lan-daybreak/aycorn"), 1);
  assert.equal(needsMeRepoCounts.get("lan-daybreak/lunark-frontend"), 1);
  assert.equal(needsMeRepoCounts.get("lan-daybreak/lunark-agent"), 0);
});

test("stacked PRs nest beneath visible parents and flatten cleanly when parent is filtered out", () => {
  const parent = reviewItem("lan-daybreak/aycorn", 28, {
    updatedAt: "2026-12-28T05:00:00Z",
  });
  const child = reviewItem(
    "lan-daybreak/aycorn",
    29,
    {
      updatedAt: "2026-12-28T06:00:00Z",
      reviewRequests: page([{ requestedReviewer: { login: "me" } }]),
    },
    28,
  );
  const grandchild = reviewItem(
    "lan-daybreak/aycorn",
    30,
    {
      updatedAt: "2026-12-28T04:00:00Z",
    },
    29,
  );

  const ordered = orderRepoStack([child, grandchild, parent]);
  assert.deepEqual(
    ordered.map(({ item, depth }) => [item.pr.number, depth]),
    [
      [28, 0],
      [29, 1],
      [30, 2],
    ],
  );

  // When parent is filtered out by "Needs me", child stays visible at root depth.
  const filtered = buildRepoGroups([parent, child, grandchild], {
    selectedRepos: [],
    search: "",
    group: "Needs me",
  });
  assert.deepEqual(
    filtered[0].items.map(({ item, depth }) => [item.pr.number, depth]),
    [[29, 0]],
  );
});

test("secondary notes preserve consequential warnings when primary action is more urgent", () => {
  const ownFailingWithFeedback = status({
    viewerDidAuthor: true,
    commits: checks("FAILURE"),
    reviewDecision: "CHANGES_REQUESTED",
  });
  assert.equal(ownFailingWithFeedback.label, "Fix checks");
  assert.ok(
    ownFailingWithFeedback.secondaryNotes.includes("Changes requested"),
  );
  assert.ok(!ownFailingWithFeedback.secondaryNotes.includes("Checks failed"));
});
