## From a click to an inbox

A team lead can safely retry a report from the activity log. Requests for the same workspace, report and delivery window share one delivery record.

```mermaid
sequenceDiagram
    autonumber
    actor Lead
    participant App
    participant Queue
    participant Mail
    Lead->>App: Send weekly report
    App->>Queue: Reserve delivery window
    alt First request
        Queue->>Mail: Send report
        Mail-->>Queue: Receipt
        Queue-->>App: Delivered
    else Existing delivery
        Queue-->>App: Return saved receipt
    end
    App-->>Lead: Show activity log
```

## Receipt example

```json
{
  "report": "weekly-summary",
  "workspace": "north-pier",
  "week": "2027-W02",
  "recipients": 4,
  "status": "delivered"
}
```

## Failure handling

- **Timeout** — Keep the pending receipt visible while the worker checks delivery.
- **Unknown recipient** — Show the rejected address to the editor.
- **Cancelled schedule** — Keep earlier receipts in the activity log.
