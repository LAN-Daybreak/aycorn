Five teams will use Lunark for two weeks. Each team will import a small contact list, build a dashboard and send one report. The pilot ends with a review of the [release criteria](#release-criteria).

## Schedule

```mermaid
gantt
    title January pilot
    dateFormat YYYY-MM-DD
    axisFormat %b %d
    section Setup
    Map contact fields     :done, fields, 2027-01-04, 2d
    Prepare workspaces     :active, work, after fields, 2d
    section Pilot
    Invite teams           :milestone, invites, 2027-01-11, 0d
    Observe daily use      :trial, 2027-01-11, 12d
    Conduct interviews     :talks, 2027-01-20, 3d
    section Review
    Decide on rollout      :milestone, review, 2027-01-25, 0d
```

## Release criteria

| Check | Target | Owner |
| --- | --- | --- |
| First report sent | 4 of 5 teams in 24 hours | Maya |
| Contact import | No duplicate contacts on retry | Eli |
| Document access | All 5 teams can open a linked section | Noah |
| Review | Interview at least one editor per team | Maya |

## If a team gets stuck

1. Record the last action they completed without help.
2. Ask what they expected to see next.
3. Offer one hint and record whether it worked.

> Pause new invitations if any contact appears in a different workspace.

For the baseline from the first twelve sessions, read [[Interview findings]].
