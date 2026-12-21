# Currency converter

The currency converter is a self-contained frontend module at
`/dashboard/currency-converter`. It converts an entered amount between 30
supported currencies using free ECB reference rates from
[Frankfurter](https://frankfurter.dev/).

## Placement and wiring

- `frontend/lib/currency.ts` — currency metadata, amount validation, conversion
  and formatting helpers, the 15-minute rate cache, Frankfurter fetching, and
  last-used pair persistence.
- `frontend/components/currency-converter.tsx` — client component exported as
  `CurrencyConverter`; renders the amount input, side-by-side currency
  selectors, swap control, result, applied rate and loading/error states.
- `frontend/app/dashboard/currency-converter/page.tsx` — App Router page using
  the shared `PageHeader` and the existing `finance:read` permission guard.
- `frontend/lib/navigation.ts` — adds the route to the Finance navigation group
  with the same `finance:read` permission.

The component is independent and can be embedded in another page by importing
`CurrencyConverter`. It does not require backend routes or database changes.

## Rates and caching

- Requests go directly to `https://api.frankfurter.dev/v1/latest` using the
  browser `fetch` API. It deliberately does not use the shared `api` Axios
  instance, which adds the Business OS JWT; the session token must not be sent
  to an external rate provider.
- Rates are cached per directed pair for 15 minutes in memory and
  `localStorage` (`currency-converter:rate-cache:v1`). Expired entries are
  ignored and removed before refetching.
- Selecting the same currency for source and target uses a 1:1 rate without a
  network request.
- The last selected pair is persisted in
  `currency-converter:last-pair:v1`; invalid or missing values fall back to
  `USD` → `EUR`.
- JPY and KRW results are rounded and displayed to 4 decimal places; all other
  currencies use 2 decimal places. The applied rate is shown with 2–4 decimal
  places.

## Behavior and accessibility

- Conversion updates immediately on amount changes; there is no submit button.
- Empty input shows a prompt, negative values show a clear error, and
  non-numeric input is rejected inline with `aria-invalid` and
  `aria-describedby`.
- Loading uses a spinner with `role="status"`; API failures render an alert
  with a **Try again** action.
- Controls use explicit labels/ARIA names, the status region is `aria-live`,
  and all colors come from the existing light/dark semantic theme tokens.
