## Weekly active teams

In this sample, active teams grew from **12 to 31** over six weeks. A team counts once each week if someone sends a report. Opening the dashboard alone does not count.

```mermaid
xychart-beta
    title "Teams sending a report"
    x-axis [W1, W2, W3, W4, W5, W6]
    y-axis "Active teams" 0 --> 40
    bar [12, 16, 15, 22, 26, 31]
    line [12, 16, 20, 24, 28, 32]
```

The bars show weekly totals. The line tracks the goal of adding four active teams a week.

## Source data

| Week | Active teams | Goal | Reports sent | Reports per team |
| --- | ---: | ---: | ---: | ---: |
| W1 | 12 | 12 | 36 | 3.0 |
| W2 | 16 | 16 | 56 | 3.5 |
| W3 | 15 | 20 | 48 | 3.2 |
| W4 | 22 | 24 | 88 | 4.0 |
| W5 | 26 | 28 | 117 | 4.5 |
| W6 | 31 | 32 | 155 | 5.0 |

## Chart defaults

Show the six most recent complete weeks. When the user selects a bar, open the corresponding row in the [source data](#source-data). A missing week should appear as a gap.

Count a send only when the receipt in [[Report delivery]] shows delivery.
