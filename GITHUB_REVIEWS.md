# GitHub Reviews

Open a project and select **GitHub Reviews** beside **Documents**. Use localhost or HTTPS. The integration connects to GitHub.com directly from the current tab.

1. Create a short-lived [fine-grained token](https://github.com/settings/personal-access-tokens/new) for the repositories you want to follow. Choose read access for pull requests, contents, commit statuses and checks where available. GitHub includes metadata access. Your organization may require approval.
2. Paste the token in the connection form. Refreshing the page, signing out or disconnecting drops the session. Disconnecting does not revoke the token on GitHub.
3. Add an owner/repository name or a GitHub repository URL. Adding a PR URL also tracks that specific PR after it closes. You can follow five repositories per project, with up to 20 tracked PRs per repository.
4. Select **Link task** to associate a PR with an existing task in this project. The browser stores repository names, PR numbers and task IDs per Aycorn account, project and GitHub login. Signing out of Aycorn clears those preferences. No task text goes to GitHub.
5. Select **Refresh** to update the queue. The list shows the 100 most recently updated open PRs per repository plus tracked PRs. Open a title or discussion to respond on GitHub.

**Needs me** includes individual review requests, replies on unresolved threads you started, updates after your review and work on your own PRs. Team membership is not inferred. **Waiting** covers work with another reviewer or author. **Ready to verify** requires a clean, mergeable PR with GitHub approval, passing checks, no unresolved discussions and no known stale approvals or incomplete results. Always verify the current state on GitHub.

A PR targeting the head branch of another visible open PR in the same repository links to that parent. **Finished** keeps tracked merged and closed PRs distinct. For changes delivered through a different PR, verify the changes before updating the linked task yourself. Aycorn never submits reviews, merges PRs or automatically completes tasks.
