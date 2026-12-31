import type { Pull } from "./github";

export type ReviewTone = "ready" | "attention" | "blocked" | "muted";

// The card shows the short label; the full label stays in the PR details.
const LABELS = {
  "Resolve conflicts": { shortLabel: "Conflicts", tone: "blocked" },
  "Fix checks": { shortLabel: "Failing", tone: "blocked" },
  "Address feedback": { shortLabel: "Review", tone: "attention" },
  "Review requested": { shortLabel: "Review", tone: "attention" },
  "Check replies": { shortLabel: "Review", tone: "attention" },
  "Review updates": { shortLabel: "Review", tone: "attention" },
  "Ready to verify": { shortLabel: "Ready", tone: "ready" },
  "Check GitHub": { shortLabel: "Open", tone: "muted" },
  "With author": { shortLabel: "Waiting", tone: "muted" },
  Waiting: { shortLabel: "Waiting", tone: "muted" },
  Open: { shortLabel: "Open", tone: "muted" },
  Draft: { shortLabel: "Draft", tone: "muted" },
  Merged: { shortLabel: "Merged", tone: "muted" },
  Closed: { shortLabel: "Closed", tone: "muted" },
} as const satisfies Record<string, { shortLabel: string; tone: ReviewTone }>;

type ReviewLabel = keyof typeof LABELS;
export type ShortLabel = (typeof LABELS)[ReviewLabel]["shortLabel"];

export function reviewStatus(pr: Pull, login: string, partial = false) {
  const mine = pr.viewerDidAuthor;
  const requests = pr.reviewRequests;
  const opinions = pr.latestOpinionatedReviews;
  const loginLower = login.toLowerCase();
  const requestedLogins = new Set(
    (requests?.nodes ?? [])
      .map((r) => r?.requestedReviewer?.login?.toLowerCase())
      .filter((name): name is string => Boolean(name)),
  );
  const requested = requestedLogins.has(loginLower);
  const lastReview = pr.reviews?.nodes.filter((r) => r?.viewerDidAuthor).at(-1);
  const myDecision = opinions?.nodes.find((r) => r?.viewerDidAuthor);
  const reviewed = lastReview ?? myDecision;
  const newHead = !!reviewed?.commit && reviewed.commit.oid !== pr.headRefOid;
  const threads = (pr.reviewThreads?.nodes ?? []).filter(
    (t) => t && !t.isResolved,
  );
  const replies = threads.filter(
    (t) =>
      t.start?.nodes[0]?.viewerDidAuthor &&
      t.latest?.nodes[0] &&
      !t.latest?.nodes[0].viewerDidAuthor,
  );
  // Omit `pr.reviews.pageInfo.hasPreviousPage`: long-lived PRs with >30
  // historical reviews still carry every reviewer's latest opinionated review
  // in `latestOpinionatedReviews` and should be able to reach "Ready".
  const incomplete =
    partial ||
    !pr.reviewThreads ||
    !requests ||
    !opinions ||
    !pr.reviews ||
    requests.pageInfo.hasNextPage ||
    opinions.pageInfo.hasNextPage ||
    pr.reviewThreads.pageInfo.hasNextPage;
  const checks = pr.commits?.nodes[0]?.commit?.statusCheckRollup?.state;
  const failing = checks === "FAILURE" || checks === "ERROR";
  const conflict = pr.mergeable === "CONFLICTING";
  const changeRequests = (opinions?.nodes ?? []).filter(
    (r) => r?.state === "CHANGES_REQUESTED",
  );
  const changed =
    pr.reviewDecision === "CHANGES_REQUESTED" || changeRequests.length > 0;
  // Once the author re-requests a reviewer who previously requested changes,
  // the ball is back in that reviewer's court (unless another reviewer's
  // change request is still unaddressed or opinions are truncated).
  const unaddressedChanges =
    opinions?.pageInfo.hasNextPage && pr.reviewDecision === "CHANGES_REQUESTED"
      ? true
      : changeRequests.length > 0
        ? changeRequests.some((r) => {
            const author = r?.author?.login?.toLowerCase();
            return !author || !requestedLogins.has(author);
          })
        : pr.reviewDecision === "CHANGES_REQUESTED";
  const approved = pr.reviewDecision === "APPROVED";
  const oldApproval = opinions?.nodes.some(
    (r) => r?.state === "APPROVED" && r.commit?.oid !== pr.headRefOid,
  );
  const ready =
    !incomplete &&
    !oldApproval &&
    approved &&
    !changed &&
    !threads.length &&
    checks === "SUCCESS" &&
    pr.mergeable === "MERGEABLE" &&
    pr.mergeStateStatus === "CLEAN";
  function action(): ReviewLabel {
    if (pr.state === "MERGED") return "Merged";
    if (pr.state === "CLOSED") return "Closed";
    if (pr.isDraft) return "Draft";
    if (mine) {
      if (conflict) return "Resolve conflicts";
      if (failing) return "Fix checks";
      if (
        unaddressedChanges ||
        threads.some((t) => !t.latest?.nodes[0]?.viewerDidAuthor)
      )
        return "Address feedback";
    } else {
      if (requested) return "Review requested";
      if (replies.length) return "Check replies";
      if (newHead) return "Review updates";
    }
    if (ready) return "Ready to verify";
    if (incomplete) return "Check GitHub";
    if (conflict || failing || unaddressedChanges) return "With author";
    if (
      mine ||
      reviewed ||
      requested ||
      changed ||
      pr.reviewDecision === "REVIEW_REQUIRED"
    )
      return "Waiting";
    return "Open";
  }
  const label = action();
  const needsMe = [
    "Resolve conflicts",
    "Fix checks",
    "Address feedback",
    "Review requested",
    "Check replies",
    "Review updates",
  ].includes(label);
  const reviewLabel = changed
    ? "Changes requested"
    : approved
      ? "Approved"
      : pr.reviewDecision === "REVIEW_REQUIRED"
        ? "Review required"
        : opinions?.nodes.some((r) => r?.state === "APPROVED")
          ? "Approval recorded"
          : pr.reviews?.nodes.length
            ? "Comments"
            : incomplete
              ? "Review unknown"
              : "No reviews";
  const checkLabel = failing
    ? "Checks failed"
    : checks === "SUCCESS"
      ? "Checks passed"
      : checks
        ? "Checks pending"
        : partial
          ? "Checks unknown"
          : "No checks";
  const secondaryNotes: string[] = [];
  if (conflict && label !== "Resolve conflicts")
    secondaryNotes.push("Conflicts");
  if (failing && label !== "Fix checks") secondaryNotes.push("Checks failed");
  if (changed) secondaryNotes.push("Changes requested");
  if (oldApproval) secondaryNotes.push("Stale approval");
  if (threads.length) {
    secondaryNotes.push(
      `${threads.length} unresolved${replies.length ? ` (${replies.length} ${replies.length === 1 ? "reply" : "replies"})` : ""}`,
    );
  }
  if (incomplete) secondaryNotes.push("Partial data");
  return {
    oldApproval,
    mine,
    label,
    ...LABELS[label],
    needsMe,
    incomplete,
    checkLabel,
    reviewLabel,
    failing,
    conflict,
    newHead,
    reviewed,
    threads,
    replies,
    secondaryNotes,
  };
}
