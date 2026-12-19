# Sales targets and KPI tracking

Business OS tracks monthly sales targets for the whole business, a single
product or a product category. Progress compares each target with net revenue
using the same basis as analytics: completed cash and credit sales after
discounts, minus completed returns created in the month. Quotations are
excluded.

## Endpoints

| Method | Path | Permission |
| --- | --- | --- |
| `GET` | `/api/v1/sales-targets?month=YYYY-MM` | `analytics:read` |
| `POST` | `/api/v1/sales-targets` | `finance:manage` |
| `PUT` | `/api/v1/sales-targets/:id` | `finance:manage` |
| `DELETE` | `/api/v1/sales-targets/:id` | `finance:manage` |

`month` defaults to the current UTC calendar month. Each target response
includes the persisted rule plus calculated progress:

```json
{
  "id": "…",
  "month": "2026-12",
  "scope": "business",
  "product_id": null,
  "product_name": "",
  "category": "",
  "target_amount": 1000000,
  "alert_threshold_percent": 80,
  "actual_amount": 720000,
  "remaining_amount": 280000,
  "progress_percent": 72,
  "threshold_reached": false,
  "achieved": false,
  "status": "in_progress",
  "created_at": "…",
  "updated_at": "…"
}
```

Amounts are integer cents. `scope` is `business`, `product` or `category`:

- `business` targets have no product or category.
- `product` targets require a product owned by the business.
- `category` targets require a category that matches at least one product
  owned by the business. Matching is trimmed and case-insensitive.

A month and scope combination is unique per business. Category uniqueness is
also case-insensitive and ignores surrounding whitespace. Duplicate creation
returns `409`.

`POST` accepts `month`, `scope`, `target_amount` (greater than zero),
`alert_threshold_percent` (whole number from 1 to 100, default 80), and the
scope fields. `PUT` changes only `target_amount` and/or
`alert_threshold_percent`; it never moves an existing target or changes its
scope. Updating a target clears its alert milestone markers.

## Progress calculation

Progress is calculated per request from the shared net-revenue metrics:

```text
actual = net revenue in [month start, next month start) for the target scope

if actual >= target_amount:
    achieved = true
    status = "achieved"
else if actual * 100 >= target_amount * threshold_percent:
    threshold_reached = true
    status = "threshold_reached"
else:
    status = "in_progress"

progress_percent = round(actual / target_amount * 100, 2)
remaining_amount = max(target_amount - actual, 0)
```

Threshold comparison uses integer cents so an exact boundary such as 80% does
not flip because of floating-point rounding. `progress_percent` may exceed
100 when the target is exceeded. Business targets are always business-wide and
ignore the page location selector.

## Net revenue basis

Sale-level discounts are allocated proportionally across each sale's lines
using cumulative floor rounding: the final allocated cent stays with the last
line so allocations sum exactly to the sale total. Completed returns created in
the month subtract their refund from business revenue and their net line
amount from product and category revenue. Product revenue is used for product
targets; normalized category revenue is used for category targets.

Revenue includes tax because it uses the sale totals that analytics reports.
Product cost and profit are tracked by the same shared metrics package.

## Threshold alerts

The notification scheduler evaluates current-month targets on each run. It
creates a warning notification when a target reaches its alert threshold and a
critical notification when it reaches 100%. Reaching 100% records both
milestones if the threshold alert has not been emitted yet; setting the
threshold to 100 only emits the critical achievement alert.

A `sales_target_alerts` row records each `(target_id, milestone)` once, with
milestones `threshold` and `achieved`. The marker survives marking the
notification read, so the scheduler never repeats the same alert. Deleting a
target cascades its markers; updating amount or threshold clears them so the
next scheduler run can alert on the new rule.

## User interface

- Finance managers configure targets in Dashboard → Settings → Sales targets,
  including the month, scope, amount, threshold, edits and deletion.
- Dashboard and Analytics pages show monthly progress cards with actual versus
  target, percent reached, remaining amount, threshold and status.
- Progress widgets are visible to roles with analytics read permission and
  always show business-wide net revenue, regardless of the selected location.
