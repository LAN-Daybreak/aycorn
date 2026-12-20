## Matching rules

An email can belong to one contact in each workspace. Trim spaces and lowercase the address before searching for a match. Keep the original display name.

```mermaid
flowchart TD
    A[Read CSV row] --> B{Valid email?}
    B -->|No| C[Flag row for review]
    B -->|Yes| D[Find email in this workspace]
    D --> E{Match found?}
    E -->|No| F[Create contact]
    E -->|Yes| G[Fill empty fields]
    F --> H[Record outcome]
    G --> H
    C --> H
```

## Preview rows

| Row | Email | Company | Result |
| ---: | --- | --- | --- |
| 1 | robin@example.test | North Pier | Create |
| 2 | ROBIN@example.test | North Pier | Skip duplicate |
| 3 | devon@example.test | Maple Studio | Add company to match |
| 4 | missing-at-sign | Kite Works | Review email |

## Retry check

Run the file twice. The second pass should create zero contacts and return the same row number for the invalid email. Keep the original file available until review is complete.

The duplicate check in [[Workspace data model]] uses the same email rules.
