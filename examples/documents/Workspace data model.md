## Record ownership

A workspace owns its contacts, reports and documents. A citation connects one report to one document. Storing a heading with each citation lets readers open the relevant section.

```mermaid
erDiagram
    WORKSPACE ||--o{ CONTACT : owns
    WORKSPACE ||--o{ REPORT : publishes
    WORKSPACE ||--o{ DOCUMENT : stores
    REPORT ||--o{ CITATION : includes
    DOCUMENT ||--o{ CITATION : supports
    CONTACT {
        int id PK
        int workspace_id FK
        string email
    }
    CITATION {
        int report_id FK
        int document_id FK
        string heading
    }
```

## Integrity checks

| Operation | Expected behavior |
| --- | --- |
| Rename a document | Keep citations attached to the same ID |
| Remove a heading | Open the document and flag the missing section |
| Copy a report | Copy citations within the same workspace |
| Archive a document | Keep the citation and display the archive date |

## Find duplicate contacts

```sql
SELECT workspace_id, lower(trim(email)) AS address, count(*) AS copies
FROM contact
GROUP BY workspace_id, lower(trim(email))
HAVING count(*) > 1
```
