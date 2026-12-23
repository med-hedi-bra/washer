# Washer: statistics and dashboard

The "Stats" page of the UI (sidebar) shows basic figures over **all the laundromats of the logged-in user**. Other users' data is never counted.

## Metrics
| Metric | Definition | Depends on the period |
|---|---|---|
| Cycles | Machine starts by QR scan (rows of `usages`) | yes |
| Estimated revenue | Sum of the price of those cycles, in EUR | yes |
| Cycles per day | Cycles divided by the number of days of the period | yes |
| Machines in use | Machines whose status is `in_use`, out of all machines | no (now) |
| Out of service | Machines whose status is `out_of_service` | no (now) |
| Per day | Cycles and revenue of each day (bar chart, with a table view) | yes |
| Per laundromat | Cycles, revenue, machines in use and out of service; busiest first | cycles and revenue only |

## Reading the figures
- **Revenue is an estimate**: price per cycle x cycles. There are no payments yet. The price is the one in force when the cycle started, so changing it does not rewrite history.
- **Period**: 7, 30 or 90 calendar days, **today included**. Today is not over, so it usually looks lower, and it lowers the daily average.
- **Days** are cut at midnight in the browser's time zone.
- A machine set to `in_use` by hand counts as in use but is **not** a cycle: only scans are.
- Deleting a laundromat deletes its usage history, so past totals go down.
- The Overview page of a laundromat shows a rolling **last 24 h**, the dashboard shows calendar days: the two numbers can differ.
- A new laundromat, or a period before the history starts, counts as zero.

## API
`GET /stats?days=7&tz=Europe/Paris` (login required).

- `days`: 1 to 90, default 7. `tz`: IANA time zone name, default UTC. Invalid values give 422.

```json
{
  "days": 7,
  "cycles": 42,
  "revenue_cents": 18900,
  "machines": { "available": 20, "in_use": 5, "out_of_service": 2 },
  "daily": [{ "date": "2026-12-17", "cycles": 6, "revenue_cents": 2700 }],
  "laundromats": [
    { "id": 1, "name": "Laverie Bastille", "machines": 7, "in_use": 2, "out_of_service": 1, "cycles": 12, "revenue_cents": 5400 }
  ]
}
```
`daily` has exactly `days` entries, oldest first, zeros included.

## Implementation
- `api/internal/handler/stats.go`: parameters, totals, filling the empty days.
- `api/internal/repository/stats.go`: two SQL queries (per laundromat, per day), computed on each request.
- `Stats` in `ui/src/App.jsx`: figures, bar chart (plain HTML/CSS, no library), tables; refreshed every 10 s.

## Not done yet
Comparison with the previous period, figures per machine, busiest hours, date range picker, CSV export. If the history grows large, add an index or a daily summary table.
