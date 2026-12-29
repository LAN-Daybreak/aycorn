import type { Pull } from "./github";

export function reviewStatus(pr: Pull, login: string, partial = false) {
  const mine = pr.viewerDidAuthor;
  const requests = pr.reviewRequests;
  const opinions = pr.latestOpinionatedReviews;
  const requested = requests?.nodes.some(
    (r) => r?.requestedReviewer?.login === login,
  );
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
  const incomplete =
    partial ||
    !pr.reviewThreads ||
    !requests ||
    !opinions ||
    !pr.reviews ||
    requests.pageInfo.hasNextPage ||
    opinions.pageInfo.hasNextPage ||
    pr.reviews.pageInfo.hasPreviousPage ||
    pr.reviewThreads.pageInfo.hasNextPage;
  const checks = pr.commits?.nodes[0]?.commit?.statusCheckRollup?.state;
  const failing = checks === "FAILURE" || checks === "ERROR";
  const conflict = pr.mergeable === "CONFLICTING";
  const changed =
    pr.reviewDecision === "CHANGES_REQUESTED" ||
    opinions?.nodes.some((r) => r?.state === "CHANGES_REQUESTED");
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
  function action() {
    if (pr.state === "MERGED") return "Merged";
    if (pr.state === "CLOSED") return "Closed";
    if (pr.isDraft) return "Draft";
    if (mine) {
      if (conflict) return "Resolve conflicts";
      if (failing) return "Fix checks";
      if (changed || threads.some((t) => !t.latest?.nodes[0]?.viewerDidAuthor))
        return "Address feedback";
    } else {
      if (requested) return "Review requested";
      if (replies.length) return "Check replies";
      if (newHead) return "Review updates";
    }
    if (ready) return "Ready to verify";
    if (incomplete) return "Check GitHub";
    if (conflict || failing || changed) return "With author";
    if (
      mine ||
      reviewed ||
      requested ||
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
  if (changed && label !== "Address feedback")
    secondaryNotes.push("Changes requested");
  if (oldApproval) secondaryNotes.push("Stale approval");
  if (threads.length && label !== "Check replies") {
    secondaryNotes.push(
      `${threads.length} unresolved${replies.length ? ` (${replies.length} ${replies.length === 1 ? "reply" : "replies"})` : ""}`,
    );
  }
  if (incomplete && label !== "Check GitHub")
    secondaryNotes.push("Partial data");
  return {
    oldApproval,
    mine,
    label,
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
