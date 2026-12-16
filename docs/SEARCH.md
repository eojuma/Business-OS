# Global search

Global search finds products, customers, suppliers, sales and purchase orders
from one command bar in the app shell.

## Endpoint

```
GET /api/v1/search?q=<term>&limit=<n>
```

`q` is required after trimming and must be 2–100 characters. `limit` defaults
to 10 and is capped at 20. Invalid input returns `400`.

```json
{
  "success": true,
  "data": {
    "query": "cement",
    "results": [
      {
        "type": "product",
        "id": "8f1c…",
        "title": "Cement 50kg",
        "subtitle": "Building · SKU CEM-50",
        "reference": "CEM-50"
      }
    ]
  }
}
```

`type` is one of `product`, `customer`, `supplier`, `sale`, `purchase`.
`invoice_id` is present on sales that already have an invoice. A query that
matches nothing returns `results: []`, never `null`.

## Permissions

The route requires `account:self`, so any signed-in member can call it. The
service then limits the searched entity types to the caller's read permissions:

| Entity | Required permission |
| --- | --- |
| product | `products:read` |
| customer | `customers:read` |
| supplier | `suppliers:read` |
| sale | `sales:read` |
| purchase | `purchases:read` |

A role with no matching read permission receives an empty list. Every query is
scoped to the caller's business ID, so results can never cross workspaces.

## Search fields

| Entity | Fields matched |
| --- | --- |
| product | name, category, SKU, barcode |
| customer | name, phone, email |
| supplier | name, phone, email (archived suppliers excluded) |
| sale | invoice number, customer name, note |
| purchase | PO number, supplier name, note |

Matching is case-insensitive substring matching. `%`, `_` and `\` are escaped,
so user input is always treated as literal text.

## Ranking

Results are scored per candidate and sorted by score, then title, entity type
and ID for deterministic ties.

| Score | Match |
| --- | --- |
| 100 | Exact field match |
| 90 | Exact alias match (just below an exact title) |
| 80 | Field starts with the query |
| 65 | A word inside the field starts with the query |
| 50 | Field contains the query |

Only the highest title or alias match counts for each record. The repository
returns up to `limit` rows per entity type, the service ranks the combined set
and then trims to `limit`.

## Command bar

- `Ctrl+K` on Windows/Linux and `Cmd+K` on macOS toggle the command bar. It
  also opens from the sidebar button and the mobile header icon.
- Input is debounced by 250 ms. Responses carry a sequence number, so a slow
  response for an older query cannot overwrite newer results.
- `ArrowUp` / `ArrowDown` move the active result, `Enter` opens it, `Escape`
  closes the dialog. Focus returns to the trigger after closing.
- The dialog is exposed as an ARIA combobox/listbox and traps focus while open.

## Deep links

| Entity | Destination |
| --- | --- |
| product | `/dashboard/products?search=<title>` |
| customer | `/dashboard/customers?search=<title>` |
| supplier | `/dashboard/suppliers/<id>` |
| sale with invoice | `/dashboard/invoices/<invoice_id>` |
| sale without invoice | `/dashboard/sales?tab=quotations&search=<customer>` |
| purchase | `/dashboard/purchases?po_number=<PO number>` |

Products and customers filter the loaded list client-side. Suppliers seed their
existing server-side search box from `?search=`. Quotations filter by customer
name. Purchases filter through the API's exact `po_number` parameter. Each
filtered page shows a notice with a clear action that removes only the deep-link
parameter.

## Tests

- `backend/internal/modules/search/service_test.go` covers ranking tiers,
  role filtering, validation and empty results.
- `backend/internal/modules/search/handler_test.go` covers the response shape
  and input validation.
- `backend/internal/modules/search/repository_test.go` covers cross-business
  isolation, PO/invoice lookup, archived suppliers and wildcard escaping. It
  runs only when `TEST_DATABASE_URL` is set.
- `frontend/lib/search.test.ts` covers labels, deep links and filter matching.
- `frontend/components/global-search.test.tsx` covers the command bar
  keyboard flow, debounce, stale responses and error recovery.
