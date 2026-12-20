## A short review

Start with a report that cites a specific heading. A reviewer should be able to follow the citation, read the evidence and return to the report without losing their place.

```mermaid
flowchart LR
    R[Weekly report] --> D[Source document]
    D --> H[Linked heading]
    H --> N[Review note]
    N -->|Change requested| D
    N -->|Approved| P[Publish]
```

## Review checklist

- [x] Open the source from a linked task.
- [x] Check that the diagram has a readable label.
- [ ] Compare the table with the chart.
- [ ] Test the [narrow screen layout](#narrow-screen-layout).
- [ ] Reopen the document from the graph.

## Narrow screen layout

Keep the title and the first line of evidence visible without horizontal scrolling. A wide data table can scroll inside its own block.

| Element | What to check |
| --- | --- |
| Heading link | The target remains visible below the toolbar |
| Mermaid | Switching between code and diagram preserves line breaks |
| Table | The last cell is reachable on a phone |
| Code block | Copying preserves indentation |

Check the citation rules in [[Workspace data model]] before archiving the source.
