# Discounts, promo codes and loyalty

Business OS prices every sale, credit sale and quotation through one pricing
engine so the amount shown before saving matches the amount persisted. The
engine combines volume rules, one promo code, loyalty redemption and a manual
discount in a fixed order.

## Precedence

Discounts are applied in this order:

1. **Volume rule** — one best rule per sale line, based on that line's quantity.
2. **Promo code** — one code per sale, applied to the subtotal after volume
   rules.
3. **Loyalty redemption** — points applied after the promo code.
4. **Manual discount** — the flat `discount` value sent by the cashier.

Manual discount cannot exceed what remains after the other discounts. The
engine rejects a sale instead of silently clamping. Every stage rounds down to
whole cents and never lets the total go below zero.

```text
subtotal    = sum(line unit price × quantity)
discount    = rule + promo + loyalty + manual
total       = subtotal - discount
```

`discount` on the sale remains the total discount. The breakdown is stored in
`rule_discount`, `promo_discount`, `loyalty_discount` and `manual_discount`, and
the migration enforces:

```text
discount = rule_discount + promo_discount + loyalty_discount + manual_discount
```

Each line also stores the applied rule name, id and discount amount so receipts
and exports explain the price.

## Volume rules

Rules live at `/api/v1/discount-rules` and are configured by finance users.
Each rule has a scope:

- `product` — matches one product id.
- `category` — case-insensitive match on the product category.
- `all` — matches every product.

A rule also has `min_quantity`, `discount_type` (`percent` or `fixed`), `value`,
`priority` and `active`. Percent values are basis points, so `1000` is 10%.
Fixed values are cents.

Tiers are expressed as separate rules for the same target with increasing
`min_quantity`, for example:

| Rule | Min qty | Discount |
| --- | --- | --- |
| Cement bulk 10+ | 10 | 5% |
| Cement bulk 50+ | 50 | 8% |

Only the single best eligible rule applies to a line. The winner is chosen
deterministically:

1. higher `priority`
2. more specific scope: product, then category, then all products
3. larger computed discount
4. lower rule UUID

An inactive rule, a rule whose `min_quantity` exceeds the line quantity, or a
rule with no effect is ignored. Product rules only match the exact product id;
category rules never match a product with an empty category.

## Promo codes

Promo codes live at `/api/v1/promo-codes`. Codes are trimmed and upper-cased on
save and lookup, and must match `^[A-Z0-9][A-Z0-9_-]{2,31}$`.

Each code stores:

- `discount_type` and `value` (basis points or cents)
- `min_subtotal` in cents
- optional `starts_at` and `ends_at`
- `max_uses`, where `0` means unlimited
- `used_count`
- `active`

A code is valid when all of these hold at pricing time:

- the sale is completed (cash or credit), not a quotation
- the code exists for the business and is active
- `starts_at <= now < ends_at` when those bounds are set
- `max_uses = 0` or `used_count < max_uses`
- the subtotal after volume rules meets `min_subtotal`

A fixed discount is capped at the subtotal it applies to. A percentage above
100% is rejected when the code is saved. Invalid codes produce a message; a
completed sale is rejected rather than saved with a different total.

Usage is consumed inside the sale transaction with a conditional update. If two
cashiers try to use the last redemption at the same time, one sale succeeds and
the other fails with HTTP 409 `promo code has reached its usage limit`. Preview
calls never consume uses.

## Loyalty points

Loyalty settings live at `/api/v1/loyalty/settings` and default to disabled:

| Setting | Default | Meaning |
| --- | --- | --- |
| `enabled` | `false` | Turns accrual and redemption on |
| `earn_points_per_100` | `1` | Points earned per KSh 100 spent |
| `point_value_cents` | `100` | Value of one point in cents |
| `min_redeem_points` | `100` | Smallest redemption |
| `max_redeem_percent` | `50` | Cap as a percent of the post-rule subtotal |

### Earning

Points accrue on completed cash and credit sales when the sale has a customer
and loyalty is enabled:

```text
earned = floor(total × earn_points_per_100 / 10000)
```

`floor` means partial points are dropped. Walk-in sales do not accrue points.
Quotations do not accrue points when they are created. Converting a quotation
to a cash or credit sale accrues points once, inside the conversion
transaction.

### Redeeming

Redemption requires a customer, enabled loyalty settings, and a request of at
least `min_redeem_points`. Points above the current balance are rejected.

The amount applied is capped by both:

- `max_redeem_percent` of the subtotal after volume rules
- the remaining total after volume rules and the promo code

The engine converts the capped amount to points and only deducts points that
were actually used. Example: a customer asks for 100 points, but the cap only
allows 9; the sale stores 9 redeemed points and a 9-point ledger movement.

Loyalty applies only to completed sales. Quotations reject requested redemption
points with a clear message. The sale stores `loyalty_points_redeemed` and
`loyalty_points_earned`, and each movement writes a `loyalty_transactions` row.

### Concurrency

Promo usage and loyalty balances are updated inside the sale transaction.
Balance updates use conditional writes, so overspending points or races on the
last promo use cannot both succeed. The pricing commit hook runs inside the
sale transaction: if it fails, the sale, line items, stock movements, invoice
and credit charge roll back together.

## Quotations

Quotations receive volume rules and an optional manual discount. Promo codes
and loyalty redemption apply to completed sales only, so the quotation payload
omits them. A quotation is priced again at conversion when the sale is created.
Conversion accrues loyalty on the converted total.

## Tax

Tax stays calculated on the pre-discount line amount, matching the behaviour
that existed before this engine. Discounts therefore reduce the amount due but
do not reduce the recorded tax. This is a known limitation; changing it would
need a separate tax-recalculation migration and reporting review.

## Returns

Returns refund the stored sale total but do not reverse promo usage, earned
points or redeemed points in this version. A returned sale keeps its
`loyalty_points_redeemed` and `loyalty_points_earned` values. Reversing loyalty
and promo usage on returns is a follow-up.

## API

All routes are under `/api/v1`.

| Route | Permission | Purpose |
| --- | --- | --- |
| `GET /discount-rules` | `finance:read` | List rules |
| `POST /discount-rules` | `finance:manage` | Create a rule |
| `PATCH /discount-rules/:id` | `finance:manage` | Update a rule |
| `DELETE /discount-rules/:id` | `finance:manage` | Deactivate a rule |
| `GET /promo-codes` | `finance:read` | List promo codes |
| `POST /promo-codes` | `finance:manage` | Create a promo code |
| `PATCH /promo-codes/:id` | `finance:manage` | Update a promo code |
| `DELETE /promo-codes/:id` | `finance:manage` | Deactivate a promo code |
| `GET /loyalty/settings` | `finance:read` | Read loyalty settings |
| `PATCH /loyalty/settings` | `finance:manage` | Update loyalty settings |
| `POST /sales/preview` | `sales:create` | Price a sale without saving |
| `POST /sales` | `sales:create` | Save a sale with the same pricing fields |

`POST /sales` and `POST /sales/preview` accept the same body:

```json
{
  "sale_type": "cash",
  "customer_id": "uuid",
  "discount": 250,
  "promo_code": "SAVE10",
  "loyalty_points": 20,
  "items": [{ "product_id": "uuid", "quantity": 2 }]
}
```

`discount` is the manual discount in cents. Quotations support volume rules
and `discount`, but not `promo_code` or `loyalty_points`; the frontend omits
those fields for quotations, and saving a quotation with either field is
rejected. The response adds the breakdown fields
`subtotal`, `rule_discount`, `promo_discount`, `loyalty_discount`,
`manual_discount`, `discount`, `total`, `promo_valid`, `promo_code`,
`loyalty_available_points`, `loyalty_points_redeemed`,
`loyalty_points_earned` and `messages`.

Invalid pricing input on save returns HTTP 400 with a message. A promo or points
race returns HTTP 409. Preview returns HTTP 200 with `messages` populated; the
frontend disables saving while any message is present.

## Frontend

The workspace settings page shows the finance-gated **Discounts & loyalty**
panel for rules, promo codes and loyalty settings. The sales page sends the same
request body for the live preview and the final save, shows each discount
component, warns when pricing is blocked, and prints the breakdown and loyalty
points on the receipt.
