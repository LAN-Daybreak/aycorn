import { strict as assert } from "node:assert";
import test from "node:test";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import {
  GitHubError,
  identify,
  isGitHubAccessError,
  isGitHubAuthError,
  loadReviews,
  loadTrackedPulls,
  parseSource,
  trackedQuery,
} from "../src/features/reviews/github.ts";
import {
  ALL_GROUPS,
  buildRepoGroups,
  buildReviewTree,
  countByGroup,
  countByRepo,
  normalizeSources,
  resolveLinkedTask,
} from "../src/features/reviews/review-queue.ts";
import {
  clearSessionAccess,
  composeRepoReviewState,
  findMissingTrackedNumbers,
  getRepoAccess,
  runOpenPullsQuery,
  runTrackedPullsQuery,
} from "../src/features/reviews/review-query-state.ts";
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
  for (const suffix of ["/files", "/commits", "/checks", "/files#diff-1"]) {
    assert.deepEqual(
      parseSource(`https://github.com/Owner/repo/pull/42${suffix}`),
      { repo: "owner/repo", number: 42 },
    );
  }
  for (const input of [
    "owner/..",
    "a/b/c",
    "http://github.com/a/b",
    "https://github.com.evil/a/b",
    "https://github.com/a/b/pull/0",
    "https://github.com/a/b/pull/2147483648",
    "https://github.com/a/b/pull/42/settings",
    "https://example.org/a/b/pull/4",
    "owner/name?secret",
  ])
    assert.equal(parseSource(input), null);
  for (const numbers of [[0], ["1) { title }"], [2.5], Array(21).fill(1)])
    assert.throws(() => trackedQuery(numbers), /Invalid/);
});

test("check states stay distinct and incomplete or stale information prevents a ready verdict", () => {
  assert.equal(status().label, "Ready to verify");
  // Long-lived PRs with >30 historical reviews can still reach Ready.
  assert.equal(status({ reviews: page([], true) }).label, "Ready to verify");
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

  // Re-requesting a reviewer who requested changes moves the PR out of
  // "Address feedback" while keeping the "Changes requested" badge.
  const rerequested = status({
    viewerDidAuthor: true,
    reviewDecision: "CHANGES_REQUESTED",
    latestOpinionatedReviews: page([
      {
        state: "CHANGES_REQUESTED",
        author: { login: "Alice" },
        commit: { oid: "old" },
      },
    ]),
    reviewRequests: page([{ requestedReviewer: { login: "alice" } }]),
  });
  assert.equal(rerequested.label, "Waiting");
  assert.equal(rerequested.needsMe, false);
  assert.equal(rerequested.reviewLabel, "Changes requested");
  assert.ok(rerequested.secondaryNotes.includes("Changes requested"));

  // If a second reviewer's change request is still unaddressed, stay in needsMe.
  const stillBlocked = status({
    viewerDidAuthor: true,
    reviewDecision: "CHANGES_REQUESTED",
    latestOpinionatedReviews: page([
      {
        state: "CHANGES_REQUESTED",
        author: { login: "alice" },
        commit: { oid: "old" },
      },
      {
        state: "CHANGES_REQUESTED",
        author: { login: "bob" },
        commit: { oid: "old" },
      },
    ]),
    reviewRequests: page([{ requestedReviewer: { login: "alice" } }]),
  });
  assert.equal(stillBlocked.label, "Address feedback");
  assert.equal(stillBlocked.needsMe, true);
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
        errors: [{ type: "NOT_FOUND", path: ["repository", "pr4"] }],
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
  // Missing tracked PR NOT_FOUND only populates `unavailable`, not repo-wide `partial`.
  assert.equal(result.partial, false);
  assert.equal(result.truncated, false);
});

test("unexpected tracked query errors still mark partial data", async (t) => {
  t.mock.method(globalThis, "fetch", async () =>
    Response.json({
      data: {
        repository: { pr3: pull({ number: 3, state: "MERGED" }) },
      },
      errors: [{ type: "FORBIDDEN", path: ["repository", "pr3", "reviewThreads"] }],
    }),
  );
  const result = await loadTrackedPulls(
    "team/repo",
    "example",
    [3],
    new AbortController().signal,
  );
  assert.equal(result.partial, true);
  assert.deepEqual(result.unavailable, []);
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

test("access, rate limit, secondary rate limit, non-JSON and GraphQL null-data errors classify accurately", async (t) => {
  const controller = new AbortController();
  const responses = [
    new Response("", { status: 401 }),
    new Response("", { status: 429 }),
    new Response("", { status: 403, headers: { "retry-after": "60" } }),
    new Response('{"message":"You have exceeded a secondary rate limit."}', {
      status: 403,
    }),
    new Response('{"message":"Resource not accessible by personal access token"}', {
      status: 403,
    }),
    new Response("", {
      status: 404,
      headers: { "x-ratelimit-remaining": "0" },
    }),
    Response.json({
      data: null,
      errors: [{ type: "INTERNAL" }],
    }),
    Response.json({
      data: null,
      errors: [{ type: "FORBIDDEN" }],
    }),
    Response.json({ data: { repository: null } }),
    new Response("<html>502 Bad Gateway</html>", { status: 200 }),
  ];
  t.mock.method(globalThis, "fetch", async (_, opts) => {
    opts.signal.throwIfAborted();
    return responses.shift();
  });
  const read = () => loadReviews("team/repo", "example", controller.signal);
  await assert.rejects(read(), (err) => {
    assert.ok(isGitHubAuthError(err));
    assert.ok(isGitHubAccessError(err));
    assert.match(err.message, /rejected/);
    return true;
  });
  await assert.rejects(read(), (err) => {
    assert.ok(err instanceof GitHubError && err.kind === "rate-limit");
    assert.equal(isGitHubAccessError(err), false);
    return true;
  });
  // 403 with Retry-After is a secondary rate limit, not access loss.
  await assert.rejects(read(), (err) => {
    assert.ok(err instanceof GitHubError && err.kind === "rate-limit");
    assert.equal(isGitHubAccessError(err), false);
    return true;
  });
  // 403 with secondary rate limit body is also rate-limit, not access loss.
  await assert.rejects(read(), (err) => {
    assert.ok(err instanceof GitHubError && err.kind === "rate-limit");
    assert.equal(isGitHubAccessError(err), false);
    return true;
  });
  // Plain 403 is access loss.
  await assert.rejects(read(), (err) => {
    assert.ok(isGitHubAccessError(err));
    return true;
  });
  // 404 stays access loss even when x-ratelimit-remaining is 0.
  await assert.rejects(read(), (err) => {
    assert.ok(isGitHubAccessError(err));
    return true;
  });
  // GraphQL data: null with INTERNAL error is transient request error, not access loss.
  await assert.rejects(read(), (err) => {
    assert.ok(err instanceof GitHubError && err.kind === "request");
    assert.equal(isGitHubAccessError(err), false);
    return true;
  });
  // GraphQL data: null with FORBIDDEN error is access loss.
  await assert.rejects(read(), (err) => {
    assert.ok(isGitHubAccessError(err));
    return true;
  });
  await assert.rejects(read(), (err) => {
    assert.ok(isGitHubAccessError(err));
    assert.match(err.message, /unavailable/);
    return true;
  });
  await assert.rejects(read(), (err) => {
    assert.ok(err instanceof GitHubError && err.kind === "request");
    assert.match(err.message, /invalid response/);
    return true;
  });
  controller.abort();
  await assert.rejects(read(), { name: "AbortError" });
});

test("TanStack Query integration: revoked private PRs stay evicted across 503 retries, remounts, and overlapping open refreshes", async (t) => {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const session = { id: "sess-evict", login: "me", token: "tok" };
  const repo = "team/private";
  const openKey = ["github-reviews", session.id, "open", repo];
  const trackedKey = ["github-reviews", session.id, "tracked", repo, [99]];
  const authErrors = [];
  const onAuth = (msg) => authErrors.push(msg);

  const snapshot = (key) => {
    const state = queryClient.getQueryState(key);
    return {
      data: state?.data,
      error: state?.error ?? null,
      isError: state?.status === "error",
      isPending: !state || state.status === "pending",
      isFetching: state?.fetchStatus === "fetching",
      dataUpdatedAt: state?.dataUpdatedAt ?? 0,
    };
  };

  try {
    // --- Scenario 1: success -> 403 -> 503 -> remount ---
    let step = 0;
    t.mock.method(globalThis, "fetch", async () => {
      step += 1;
      if (step === 1) {
        return Response.json({
          data: { repository: { pullRequests: page([pull({ number: 10 })]) } },
        });
      }
      if (step === 2) {
        return new Response('{"message":"Forbidden"}', { status: 403 });
      }
      return new Response("", { status: 503 });
    });

    await queryClient.fetchQuery({
      queryKey: openKey,
      queryFn: ({ signal }) =>
        runOpenPullsQuery(queryClient, session, repo, signal, onAuth),
    });
    assert.equal(queryClient.getQueryData(openKey).pulls.length, 1);

    await assert.rejects(
      queryClient.fetchQuery({
        queryKey: openKey,
        queryFn: ({ signal }) =>
          runOpenPullsQuery(queryClient, session, repo, signal, onAuth),
      }),
    );
    // Cache data is genuinely evicted (not left behind by setQueriesData).
    assert.equal(queryClient.getQueryData(openKey), undefined);
    assert.equal(getRepoAccess(session.id, repo).revoked, true);

    await assert.rejects(
      queryClient.fetchQuery({
        queryKey: openKey,
        queryFn: ({ signal }) =>
          runOpenPullsQuery(queryClient, session, repo, signal, onAuth),
      }),
    );
    // Simulating unmount + remount: state read from QueryClient + session store
    // must still hide private PRs and report a blocking error, not stale data.
    const afterRemount = composeRepoReviewState(
      repo,
      snapshot(openKey),
      snapshot(trackedKey),
      [],
      getRepoAccess(session.id, repo).revoked,
    );
    assert.deepEqual(afterRemount.pulls, []);
    assert.ok(afterRemount.error);
    assert.equal(afterRemount.staleError, null);
    assert.equal(authErrors.length, 0);

    // --- Scenario 2: overlapping open 200 cannot undo parallel tracked 403 ---
    const session2 = { id: "sess-overlap", login: "me", token: "tok" };
    const openKey2 = ["github-reviews", session2.id, "open", repo];
    const trackedKey2 = ["github-reviews", session2.id, "tracked", repo, [99]];
    let releaseOpen;
    const openGate = new Promise((r) => {
      releaseOpen = r;
    });
    t.mock.method(globalThis, "fetch", async (_, opts) => {
      const { query } = JSON.parse(opts.body);
      if (query.includes("query Tracked")) {
        return new Response('{"message":"Forbidden"}', { status: 403 });
      }
      await openGate;
      return Response.json({
        data: { repository: { pullRequests: page([pull({ number: 10 })]) } },
      });
    });

    const openPromise = queryClient.fetchQuery({
      queryKey: openKey2,
      queryFn: ({ signal }) =>
        runOpenPullsQuery(queryClient, session2, repo, signal, onAuth),
    });
    const trackedPromise = queryClient.fetchQuery({
      queryKey: trackedKey2,
      queryFn: ({ signal }) =>
        runTrackedPullsQuery(queryClient, session2, repo, [99], signal, onAuth),
    });

    await assert.rejects(trackedPromise);
    assert.equal(getRepoAccess(session2.id, repo).revoked, true);
    releaseOpen();
    await assert.rejects(openPromise);
    assert.equal(queryClient.getQueryData(openKey2), undefined);
    assert.equal(getRepoAccess(session2.id, repo).revoked, true);
    clearSessionAccess(session2.id);

    // --- Scenario 3: open 200 followed by tracked 401 immediately invokes onAuthError ---
    const session3 = { id: "sess-401", login: "me", token: "tok" };
    const openKey3 = ["github-reviews", session3.id, "open", repo];
    const trackedKey3 = ["github-reviews", session3.id, "tracked", repo, [99]];
    const auth401 = [];
    t.mock.method(globalThis, "fetch", async (_, opts) => {
      const { query } = JSON.parse(opts.body);
      if (query.includes("query Tracked")) {
        return new Response("", { status: 401 });
      }
      return Response.json({
        data: { repository: { pullRequests: page([pull({ number: 10 })]) } },
      });
    });
    await queryClient.fetchQuery({
      queryKey: openKey3,
      queryFn: ({ signal }) =>
        runOpenPullsQuery(queryClient, session3, repo, signal, (m) =>
          auth401.push(m),
        ),
    });
    await assert.rejects(
      queryClient.fetchQuery({
        queryKey: trackedKey3,
        queryFn: ({ signal }) =>
          runTrackedPullsQuery(queryClient, session3, repo, [99], signal, (m) =>
            auth401.push(m),
          ),
      }),
    );
    assert.equal(auth401.length, 1);
    assert.match(auth401[0], /rejected/);
    assert.equal(queryClient.getQueryData(openKey3), undefined);
    clearSessionAccess(session3.id);

    // --- Scenario 4: 0 open PRs + initial tracked 503 sets trackedError (not staleError) ---
    const session4 = { id: "sess-init-503", login: "me", token: "tok" };
    const openKey4 = ["github-reviews", session4.id, "open", repo];
    const trackedKey4 = ["github-reviews", session4.id, "tracked", repo, [42]];
    t.mock.method(globalThis, "fetch", async (_, opts) => {
      const { query } = JSON.parse(opts.body);
      if (query.includes("query Tracked")) {
        return new Response("", { status: 503 });
      }
      return Response.json({
        data: { repository: { pullRequests: page([]) } },
      });
    });
    await queryClient.fetchQuery({
      queryKey: openKey4,
      queryFn: ({ signal }) =>
        runOpenPullsQuery(queryClient, session4, repo, signal, onAuth),
    });
    const missing = findMissingTrackedNumbers(
      { repo, links: { 42: null } },
      snapshot(openKey4),
      false,
    );
    assert.deepEqual(missing, [42]);
    await assert.rejects(
      queryClient.fetchQuery({
        queryKey: trackedKey4,
        queryFn: ({ signal }) =>
          runTrackedPullsQuery(queryClient, session4, repo, [42], signal, onAuth),
      }),
    );
    const initTrackedFail = composeRepoReviewState(
      repo,
      snapshot(openKey4),
      snapshot(trackedKey4),
      missing,
      getRepoAccess(session4.id, repo).revoked,
    );
    assert.equal(initTrackedFail.error, null);
    assert.equal(initTrackedFail.staleError, null);
    assert.ok(initTrackedFail.trackedError);
    assert.equal(initTrackedFail.isTrackedPending, false);
    clearSessionAccess(session4.id);

    // --- Scenario 5: observer unmount after tracked 403 while open refresh is in flight ---
    // Must cancel open with revert: false so TanStack cannot roll back to PR #123!
    const session5 = { id: "sess-cancel-rollback", login: "me", token: "tok" };
    const openKey5 = ["github-reviews", session5.id, "open", repo];
    const trackedKey5 = ["github-reviews", session5.id, "tracked", repo, [99]];
    let openCalls = 0;
    let releaseSecondOpen;
    const secondOpenGate = new Promise((r) => {
      releaseSecondOpen = r;
    });
    t.mock.method(globalThis, "fetch", async (_, opts) => {
      const { query } = JSON.parse(opts.body);
      if (query.includes("query Tracked")) {
        return new Response('{"message":"Forbidden"}', { status: 403 });
      }
      openCalls += 1;
      if (openCalls === 1) {
        return Response.json({
          data: { repository: { pullRequests: page([pull({ number: 123 })]) } },
        });
      }
      if (openCalls === 2) {
        await new Promise((resolve, reject) => {
          opts.signal.addEventListener("abort", () => reject(opts.signal.reason));
          secondOpenGate.then(resolve);
        });
        return Response.json({
          data: { repository: { pullRequests: page([pull({ number: 123 })]) } },
        });
      }
      return Response.json({
        data: { repository: { pullRequests: page([]) } },
      });
    });

    const openOptions = {
      queryKey: openKey5,
      queryFn: ({ signal }) =>
        runOpenPullsQuery(queryClient, session5, repo, signal, onAuth),
      retry: false,
      staleTime: 60_000,
    };
    const observer1 = new QueryObserver(queryClient, openOptions);
    const unsub1 = observer1.subscribe(() => {});
    await observer1.refetch();
    assert.deepEqual(
      observer1.getCurrentResult().data.pulls.map((p) => p.number),
      [123],
    );

    // Start overlapping open refetch (pending) + tracked fetch (returns 403).
    const pendingOpenRefetch = observer1.refetch().catch(() => {});
    await assert.rejects(
      queryClient.fetchQuery({
        queryKey: trackedKey5,
        queryFn: ({ signal }) =>
          runTrackedPullsQuery(queryClient, session5, repo, [99], signal, onAuth),
      }),
    );

    // Simulate unmount while open was pending.
    unsub1();
    releaseSecondOpen();
    await pendingOpenRefetch;

    // Cache must stay evicted — PR #123 must NOT be rolled back!
    assert.equal(queryClient.getQueryData(openKey5), undefined);

    // Remount and retry returning []: PR #123 must never appear in any snapshot.
    const seenPullNumbers = [];
    const observer2 = new QueryObserver(queryClient, openOptions);
    const unsub2 = observer2.subscribe((res) => {
      for (const p of res.data?.pulls ?? []) seenPullNumbers.push(p.number);
    });
    for (const p of observer2.getCurrentResult().data?.pulls ?? []) {
      seenPullNumbers.push(p.number);
    }
    await observer2.refetch();
    unsub2();
    assert.deepEqual(seenPullNumbers, []);
    assert.equal(getRepoAccess(session5.id, repo).revoked, false);
    clearSessionAccess(session5.id);
  } finally {
    clearSessionAccess(session.id);
    queryClient.clear();
  }
});

test("normalizeSources rejects malformed localStorage shapes and resolves TaskLink creation timestamps", () => {
  assert.deepEqual(normalizeSources(null), []);
  assert.deepEqual(normalizeSources({}), []);
  assert.deepEqual(normalizeSources("not-an-array"), []);

  const manyLinks = Object.fromEntries(
    Array.from({ length: 25 }, (_, i) => [String(i + 1), null]),
  );
  const sources = normalizeSources([
    null,
    { repo: "invalid/repo/extra", links: {} },
    {
      repo: "Owner/App",
      links: {
        "10": 42,
        "11": { id: 7, createdAt: "2026-12-28T00:00:00Z" },
        "12": null,
        "0": 5,
        "-1": 5,
        "99": "bad",
        "100": { id: 0, createdAt: null },
      },
    },
    { repo: "owner/app", links: { "1": null } }, // duplicate repo dropped
    { repo: "org/capped", links: manyLinks },
    { repo: "org/r3", links: "corrupt" },
    { repo: "org/r4", links: {} },
    { repo: "org/r5", links: {} },
    { repo: "org/r6-over-limit", links: {} },
  ]);

  assert.equal(sources.length, 5);
  assert.deepEqual(sources[0], {
    repo: "owner/app",
    links: {
      10: { id: 42, createdAt: null },
      11: { id: 7, createdAt: "2026-12-28T00:00:00Z" },
      12: null,
    },
  });
  assert.equal(Object.keys(sources[1].links).length, 20);
  assert.deepEqual(sources[2], { repo: "org/r3", links: {} });

  const tasks = new Map([
    [7, { ID: 7, TimeCreated: "2026-12-28T00:00:00Z" }],
    [8, { ID: 8, TimeCreated: "2026-12-30T00:00:00Z" }],
  ]);
  assert.equal(
    resolveLinkedTask({ id: 7, createdAt: "2026-12-28T00:00:00Z" }, tasks)?.ID,
    7,
  );
  // Legacy links (createdAt: null) still resolve.
  assert.equal(resolveLinkedTask({ id: 7, createdAt: null }, tasks)?.ID, 7);
  // Reused SQLite ID with a different TimeCreated is rejected.
  assert.equal(
    resolveLinkedTask({ id: 8, createdAt: "2026-12-20T00:00:00Z" }, tasks),
    undefined,
  );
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

const outline = (nodes) =>
  nodes.map(({ item, depth, children }) =>
    children.length
      ? [item.pr.number, depth, outline(children)]
      : [item.pr.number, depth],
  );
const requested = {
  reviewRequests: page([{ requestedReviewer: { login: "me" } }]),
};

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
    allGroups.map((g) => [g.repo, g.count]),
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
  assert.deepEqual(outline(branchMatch[0].nodes), [[28, 0, [[29, 1]]]]);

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

test("stacked PRs nest beneath visible parents and surface at the top when the parent is filtered out", () => {
  const parent = reviewItem("team/app", 28);
  const child = reviewItem("team/app", 29, requested, 28);
  const grandchild = reviewItem("team/app", 30, requested, 29);
  const great = reviewItem("team/app", 31, {}, 30);
  const items = [child, great, grandchild, parent];

  assert.deepEqual(outline(buildReviewTree(items)), [
    [28, 0, [[29, 1, [[30, 2, [[31, 3]]]]]]],
  ]);

  const [needsMe] = buildRepoGroups(items, {
    selectedRepos: [],
    search: "",
    group: "Needs me",
  });
  assert.deepEqual(outline(needsMe.nodes), [[29, 0, [[30, 1]]]]);
  assert.equal(needsMe.nodes[0].item.parent, 28);
  assert.equal(needsMe.nodes[0].stack.total, 2);

  const [ready] = buildRepoGroups(items, {
    selectedRepos: [],
    search: "",
    group: "Ready to verify",
  });
  assert.deepEqual(outline(ready.nodes), [
    [31, 0],
    [28, 0],
  ]);
  assert.equal(ready.nodes[0].stack, null);
});

test("branch cycles stay top-level and keep the PRs stacked on them", () => {
  const tree = buildReviewTree([
    reviewItem("team/app", 1, {}, 2),
    reviewItem("team/app", 2, {}, 1),
    reviewItem("team/app", 3, {}, 3),
    reviewItem("team/app", 4, {}, 1),
  ]);
  assert.deepEqual(outline(tree), [
    [3, 0],
    [2, 0],
    [1, 0, [[4, 1]]],
  ]);
});

test("stack counters cover the parent and every descendant", () => {
  const stack = (...members) =>
    buildReviewTree(
      members.map((options, i) =>
        reviewItem("team/app", i + 1, options, i || undefined),
      ),
    )[0].stack;

  assert.deepEqual(stack(requested, requested, {}), {
    ready: 1,
    total: 3,
    tone: "attention",
    breakdown: [
      { label: "Review", tone: "attention", count: 2 },
      { label: "Ready", tone: "ready", count: 1 },
    ],
  });
  assert.deepEqual(stack({}, { state: "MERGED" }, {}), {
    ready: 3,
    total: 3,
    tone: "ready",
    breakdown: [
      { label: "Ready", tone: "ready", count: 2 },
      { label: "Merged", tone: "muted", count: 1 },
    ],
  });

  // A requested review keeps its own label, but its failing checks still turn
  // the counter red and appear in the breakdown.
  const failing = stack(
    { ...requested, commits: checks("FAILURE") },
    { viewerDidAuthor: true, mergeable: "CONFLICTING" },
    {},
  );
  assert.equal(failing.tone, "blocked");
  assert.deepEqual(
    failing.breakdown.map(({ label, count }) => [label, count]),
    [
      ["Conflicts", 1],
      ["Failing", 1],
      ["Ready", 1],
    ],
  );

  // Old failures on a finished PR no longer block the stack.
  const finished = stack({}, { state: "CLOSED", commits: checks("FAILURE") });
  assert.equal(finished.tone, "attention");
  assert.equal(finished.ready, 1);
});

test("short labels keep every filter group and the full status intact", () => {
  const own = { viewerDidAuthor: true };
  const cases = [
    [requested, "Review requested", "Review", ["Needs me"]],
    [
      { ...own, reviewDecision: "CHANGES_REQUESTED" },
      "Address feedback",
      "Review",
      ["Needs me", "Mine"],
    ],
    [
      { ...own, commits: checks("FAILURE") },
      "Fix checks",
      "Failing",
      ["Needs me", "Mine"],
    ],
    [
      { ...own, mergeable: "CONFLICTING" },
      "Resolve conflicts",
      "Conflicts",
      ["Needs me", "Mine"],
    ],
    [{ commits: checks("FAILURE") }, "With author", "Waiting", ["Waiting"]],
    [{ reviewDecision: "REVIEW_REQUIRED" }, "Waiting", "Waiting", ["Waiting"]],
    [{}, "Ready to verify", "Ready", ["Ready to verify"]],
    [{ reviews: null }, "Check GitHub", "Open", []],
    [{ reviewDecision: null }, "Open", "Open", []],
    [{ isDraft: true }, "Draft", "Draft", ["Drafts"]],
    [{ state: "MERGED" }, "Merged", "Merged", ["Finished"]],
    [{ ...own, state: "CLOSED" }, "Closed", "Closed", ["Finished"]],
  ];
  for (const [options, label, shortLabel, groups] of cases) {
    const item = reviewItem("team/app", 1, options);
    assert.equal(item.status.label, label);
    assert.equal(item.status.shortLabel, shortLabel);
    const counts = countByGroup([item], { selectedRepos: [], search: "" });
    assert.deepEqual(
      ALL_GROUPS.filter((group) => counts[group]),
      ["All", ...groups],
    );
  }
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

  // The short label only says "Review", so the reason has to stay on the card.
  assert.deepEqual(
    status({ viewerDidAuthor: true, reviewDecision: "CHANGES_REQUESTED" })
      .secondaryNotes,
    ["Changes requested"],
  );
  assert.deepEqual(status({ reviews: null }).secondaryNotes, ["Partial data"]);
});
