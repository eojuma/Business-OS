# Cash flow projection

The finance forecast projects daily cash movement for the next 90 days and
summarizes the 30, 60 and 90 day positions.

## Inputs

- Open invoices: `total_amount - amount_paid`, scheduled on the invoice due date.
- Received purchases: `total_amount - amount_paid`, scheduled on the purchase due
  date (falling back to received/created time).
- Recurring costs: the average of expenses recorded over the previous 90 days,
  grouped by category and spread evenly across the horizon.
- Opening cash: supplied by the user; defaults to zero because the system does
  not track a bank balance.

## Timing assumptions

- Overdue invoices and payables are assumed to settle today.
- Draft or unreceived purchases are excluded.
- New sales not yet invoiced, taxes and unscheduled costs are excluded.
- Expenses are business-wide and are not split by location.

## Output

The API returns daily points (`inflow`, `outflow`, `net`, `closing_cash`), 30/60/90
summaries, the source rows, assumptions and confidence notes.

## Location filtering

Receivables and payables honor the selected location. Historical expenses are
business-wide, and the response states this in the assumptions.
