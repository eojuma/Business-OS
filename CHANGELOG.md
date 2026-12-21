# Changelog

All notable changes to Business OS are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org).

## [Unreleased]

### Added

- Expo / React Native mobile app in `apps/mobile` with TypeScript, Expo
  Router, SecureStore JWT sessions and expiry handling, RBAC-aware tabs,
  dashboard metrics, inventory search and low stock, product detail with stock
  movements, cash and credit sale entry with server-side preview, an assistant
  flow with explicit sale confirmation, loading/empty/offline/error states,
  pull-to-refresh, web-matched light and dark themes, accessibility, tests and
  mobile CI lint/typecheck/test/export jobs. Shared API client, zod schemas,
  permissions and helpers live in `packages/shared` (`@business-os/shared`).
  Setup and API connection details are in `docs/MOBILE.md`.

- Currency converter under Finance: live ECB reference rates via Frankfurter,
  30 supported currencies, instant conversion with JPY/KRW 4-decimal rounding,
  swap control, 15-minute cached rates, inline validation, loading/error
  states, accessible controls, and persisted last-used currency pair.

- Public API and outbound webhooks: business-scoped API keys with scopes,
  expiry and rotation; rate-limited `/api/v1/public/*` read endpoints; webhook
  subscriptions for `sale.created`, `purchase.received`, `payment.recorded`
  and `stock.low` with HMAC signatures, backoff retries, delivery logs and
  manual retry.

- CSV exports for products, sales, purchases, customers, suppliers and
  expenses. Each page has an export action that reuses the current filters.
  Files are UTF-8 with a BOM for Excel, stream row by row, and guard against
  spreadsheet formula injection.

- Supplier performance scorecard: on-time delivery, quantity-weighted price
  stability, manual and receipt-accuracy quality scoring, a weighted overall
  grade, monthly trends, and a supplier-detail view. Receiving now captures
  rejected or damaged units, which close the line without entering stock or
  charging the supplier.

- Cash flow forecast for the next 30/60/90 days using open receivables, due
  payables and historical recurring expenses, with assumptions, confidence
  notes, chart and summary table.

- Branded PDF generation for invoices, delivery notes and stock reports, with a
  shared PDF layout and business logo configuration.

- Multi-location inventory: locations CRUD, stock levels and movements per
  location, atomic stock transfers, location-scoped sales/purchases/returns,
  location filters for reports, finance and analytics, and low-stock alerts per
  location.

- Barcode and QR scanning for products, sales, purchases, receiving and
  inventory movements, plus per-business barcode uniqueness and printable
  product labels.

- Tax handling for VAT and withholding: configurable business tax rates,
  per-product VAT selection and inclusive/exclusive pricing, tax snapshots on
  sales, returns, invoices and purchases, informational withholding on
  received purchases, and a periodic tax summary report.

- Resend transactional email delivery (`RESEND_API_KEY` / `RESEND_FROM`),
  preferred over SMTP when configured, with a `cmd/mailtest` smoke-test command.

### Fixed

- Sale responses and audit snapshots now include each line item's product name
  and quantity, so the audit log shows what was sold rather than only a product
  id.

## [0.1.0] - 2026-10-31

Initial release: a multi-tenant operations platform for hardware retailers,
covering the full purchase-to-sale loop with reporting and an assistant.

### Added

- Authentication: email/password registration and login, Google Identity
  Services sign-in (ID-token flow), JWT sessions, and clean re-login when a
  session expires.
- Businesses with per-tenant data scoping derived from the token.
- Products with integer-minor-unit pricing and full CRUD.
- Inventory: stock levels plus an append-only movement ledger, written
  transactionally with sales and purchases.
- Sales: multi-line sales, stock decrement, customer credit charging, and
  credit-limit enforcement in one transaction.
- Customers: profiles, balances, credit limits, and payment recording.
- Suppliers: profiles, payment terms and due dates, outstanding balances,
  payments, archive/restore, pagination, and search.
- Purchases: draft purchase orders, sequential PO numbers, expected delivery
  dates, line-item notes, partial receiving, and supplier debt updates.
- Finance: expenses, profit, and cash flow with date-filtered summaries.
- Reports: daily sales aggregates computed in SQL.
- Analytics: overview, top-profit products, and slow-moving stock.
- Notifications: low-stock alerts with severity and product context.
- Assistant: natural-language sale preview with explicit confirmation,
  multi-conversation history with a side drawer, auto-titled and renameable
  chats, and quick actions.
- Receipt OCR: photo capture to extracted line items, reviewed before saving
  as a purchase or sale.
- Payables aging report: current, 1–30, 31–60, 61–90, and 90+ day buckets with
  per-bucket totals, supplier detail links, a selectable as-of date, and
  print/export.
- Light, dark, and system themes with a no-flash bootstrap script and semantic
  colour tokens shared across the frontend.

### Fixed

- Google sign-in initialises once and survives route changes and remounts.
- Expired sessions clear the stored token and redirect to sign-in with an
  explanation instead of surfacing raw API errors.
- Stale supplier balances after payments are prevented by refetching the list
  and refreshing the open dialog.
- Paginated counts are snapshot-consistent, offsets are overflow-safe, and
  supplier search escapes SQL LIKE wildcards.

### Infrastructure

- GitHub Actions CI: build, vet, formatting, lint, race-enabled backend tests
  against PostgreSQL, frontend lint/type-check/build, and a Docker build.
- Integration tests across auth, suppliers, products, purchases, and
  notifications, with per-test schema isolation.
- `mise` tasks mirroring CI for local runs.
- Scheduled database backups to S3-compatible storage with restore
  instructions.

### Documentation

- Production README covering architecture, module pattern, local and hybrid
  workflows, configuration, testing, API conventions, migrations, theming,
  and operations.
- Google sign-in, theming, supplier aging, and receipt OCR documentation.
