## Access by role

Each project inherits workspace access. A viewer can read a report and open the document it cites. Only owners can invite another person.

| Action | Owner | Editor | Viewer |
| --- | :---: | :---: | :---: |
| Read a linked document | Yes | Yes | Yes |
| Edit a document | Yes | Yes | No |
| Send a report | Yes | Yes | No |
| Schedule delivery | Yes | No | No |
| Invite members | Yes | No | No |
| Remove a workspace | Yes | No | No |

## Invitation lifecycle

```mermaid
stateDiagram-v2
    [*] --> Invited
    Invited --> Active: Accept
    Invited --> Expired: Seven days pass
    Expired --> Invited: Resend
    Active --> Suspended: Pause access
    Suspended --> Active: Restore
    Active --> Removed: Leave
    Removed --> [*]
```

## Review exercise

Open the same document as an editor and as a viewer. Change the editor to a viewer while the document is open and check what happens to an unsaved paragraph.

See [[Workspace data model]] for the records covered by each role.
