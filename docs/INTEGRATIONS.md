# Public API and webhooks

Business OS exposes a scoped read-only public API and outbound webhook
subscriptions so external tools can read business data and react to domain
events. Both are business-scoped: credentials created in one business cannot
read or change another business.

## API keys

API key management requires the integrations permissions:

| Permission | Owner / Admin | Other roles |
| --- | --- | --- |
| `integrations:read` | Yes | No |
| `integrations:manage` | Yes | No |

### Endpoints

| Method | Path | Permission |
| --- | --- | --- |
| `POST` | `/api/v1/api-keys` | `integrations:manage` |
| `GET` | `/api/v1/api-keys` | `integrations:read` |
| `POST` | `/api/v1/api-keys/:id/rotate` | `integrations:manage` |
| `DELETE` | `/api/v1/api-keys/:id` | `integrations:manage` |

Create request:

```json
{
  "name": "Online store sync",
  "scopes": ["products:read", "inventory:read"],
  "expires_at": "2027-01-31T00:00:00Z"
}
```

`name` is required (1-100 characters after trimming). `scopes` must contain at
least one known scope; duplicates are removed. `expires_at` is optional and
must be a future RFC 3339 timestamp.

The response returns the plaintext token exactly once:

```json
{
  "success": true,
  "data": {
    "api_key": {
      "id": "…",
      "business_id": "…",
      "name": "Online store sync",
      "prefix": "1a2b3c4d",
      "scopes": ["products:read", "inventory:read"],
      "expires_at": "2027-01-31T00:00:00Z",
      "created_at": "…"
    },
    "token": "bos_1a2b3c4d_<base64url secret>"
  }
}
```

The API only stores a SHA-256 hash of the token. Listing keys never returns the
token or hash. Rotating revokes the old key and returns a new key with the same
name and scopes plus a new token; rotating a revoked key returns `409`. A future
expiry is preserved, while rotating an expired key creates a replacement without
an expiry. Revoking is idempotent and returns `204`.

`DELETE` revokes a key without deleting its record, so revoked tokens and
metadata remain visible to `GET /api/v1/api-keys`. Revoked and expired tokens
are rejected with `401`.

### Scopes

| Scope | Grants |
| --- | --- |
| `products:read` | `GET /api/v1/public/products` |
| `inventory:read` | `GET /api/v1/public/inventory/levels` |
| `sales:read` | `GET /api/v1/public/sales` |
| `customers:read` | `GET /api/v1/public/customers` |
| `suppliers:read` | `GET /api/v1/public/suppliers` |
| `analytics:read` | `GET /api/v1/public/analytics/overview` |

## Public API

Authenticate with either header:

```http
Authorization: Bearer bos_1a2b3c4d_<secret>
```

or:

```http
X-API-Key: bos_1a2b3c4d_<secret>
```

Public responses use the standard `{ "success": true, "data": ... }` envelope.
Amounts are integer minor units (cents). All routes return only records owned by
the key's business.

| Method | Path | Scope | Filters |
| --- | --- | --- | --- |
| `GET` | `/api/v1/public/products` | `products:read` | none |
| `GET` | `/api/v1/public/inventory/levels` | `inventory:read` | `location_id` |
| `GET` | `/api/v1/public/sales` | `sales:read` | `sale_type`, `status`, `location_id` |
| `GET` | `/api/v1/public/customers` | `customers:read` | none |
| `GET` | `/api/v1/public/suppliers` | `suppliers:read` | none |
| `GET` | `/api/v1/public/analytics/overview` | `analytics:read` | `from`, `to`, `location_id` |

- `location_id`, when present, must be a UUID.
- `sale_type` is `cash`, `credit` or `quotation`.
- `status` filters quotations by `draft`, `sent`, `accepted` or `expired`.
- Analytics dates use `YYYY-MM-DD`. Defaults are the 30 days ending now; `to`
  is inclusive for the whole UTC day. `from` must not be after `to`.
- Analytics overview `data` contains `revenue`, `profit`, `sale_count`,
  `average_sale`, `units_sold`, `customer_credit`, `supplier_debt` and
  `low_stock_count`.

### Rate limits

Each API key gets a fixed one-minute window, aligned to UTC minutes, capped by
`API_RATE_LIMIT_PER_MINUTE` (default `120`). Every public response includes:

| Header | Meaning |
| --- | --- |
| `X-RateLimit-Limit` | Requests allowed per minute for this key |
| `X-RateLimit-Remaining` | Requests left in the current minute |
| `X-RateLimit-Reset` | Unix timestamp when the window resets |

When the limit is exceeded the API returns `429` with `Retry-After` in seconds
and `X-RateLimit-Remaining: 0`. Counters are held in memory per API instance;
deployments with multiple API replicas enforce the limit per replica.

Status codes: `401` for missing, invalid, revoked or expired keys, `403` when
the key lacks the route's scope, `400` for invalid query parameters, `429` for
rate limiting and `500` for storage failures.

## Webhooks

Webhook management uses the same integrations permissions. `GET` routes require
`integrations:read`; create, update, delete, secret rotation and delivery retry
require `integrations:manage`.

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/api/v1/webhooks` | Create a subscription |
| `GET` | `/api/v1/webhooks` | List subscriptions |
| `PATCH` | `/api/v1/webhooks/:id` | Change URL, event filter or active flag |
| `DELETE` | `/api/v1/webhooks/:id` | Delete subscription and delivery logs |
| `POST` | `/api/v1/webhooks/:id/rotate-secret` | Replace the signing secret |
| `GET` | `/api/v1/webhooks/:id/deliveries` | List delivery logs (`page`, `limit`) |
| `POST` | `/api/v1/webhook-deliveries/:id/retry` | Requeue a failed delivery |

Create request:

```json
{
  "url": "https://hooks.example.com/businessos",
  "events": ["sale.created", "payment.recorded"],
  "active": true
}
```

`events` must contain at least one supported event type. `active` defaults to
`true`. The response returns the subscription plus its signing secret once:

```json
{
  "success": true,
  "data": {
    "subscription": {
      "id": "…",
      "business_id": "…",
      "url": "https://hooks.example.com/businessos",
      "events": ["sale.created", "payment.recorded"],
      "active": true,
      "created_at": "…",
      "updated_at": "…"
    },
    "secret": "whsec_<base64url secret>"
  }
}
```

Secrets are omitted from list and update responses. Rotating a secret returns
the replacement once. URLs must be absolute `http` or `https` URLs without
embedded credentials. In production (`APP_ENV=production`) only `https` is
allowed, and localhost, `.local`, `.internal`, private, loopback, link-local,
unspecified and multicast host literals are rejected.

### Events

`GET /api/v1/webhooks/:id/deliveries` returns newest first:

```json
{
  "success": true,
  "data": {
    "deliveries": [
      {
        "id": "…",
        "subscription_id": "…",
        "event_type": "sale.created",
        "payload": { "...": "event envelope" },
        "status": "delivered",
        "attempt": 1,
        "next_attempt_at": "…",
        "response_status": 200,
        "response_body": "ok",
        "error": "",
        "duration_ms": 142,
        "delivered_at": "…",
        "created_at": "…",
        "updated_at": "…"
      }
    ],
    "pagination": { "page": 1, "limit": 20, "total": 1 }
  }
}
```

`page` defaults to 1 and `limit` to 20 (maximum 100). Statuses are `pending`,
`retrying`, `delivered` and `failed`.

| Event | Fires when | Payload `data` fields |
| --- | --- | --- |
| `sale.created` | A cash or credit sale is created or a quotation is converted | `sale_id`, `sale_type`, `customer_id`, `location_id`, `total_amount`, `tax_amount`, `discount`, `created_at` |
| `purchase.received` | A purchase receipt is recorded | `purchase_id`, `po_number`, `supplier_id`, `location_id`, `status`, `total_amount`, `amount_paid`, `received_at` |
| `payment.recorded` | An invoice, customer or supplier payment is recorded | Invoice: `invoice_id`, `invoice_number`, `customer_id`, `amount`, `note`, `status`; customer: `customer_id`, `amount`, `note`, `balance`; supplier: `supplier_id`, `amount`, `note`, `outstanding_balance` |
| `stock.low` | A new low-stock alert is created after stock falls to or below its threshold | `product_id`, `product_name`, `location_id`, `location_name`, `quantity`, `threshold`, `severity` (`warning` or `critical`) |

Event publication is best-effort after the business operation commits. A
publishing failure is logged and never fails the sale, receipt or payment.
Quotations themselves do not emit `sale.created`; converting one does.

### Delivery envelope and signature

Each delivery is an HTTP `POST` with `Content-Type: application/json` and a
body shaped like:

```json
{
  "id": "delivery-uuid",
  "type": "sale.created",
  "created_at": "2026-12-19T10:00:00Z",
  "data": { "...": "event-specific fields" }
}
```

Headers:

| Header | Value |
| --- | --- |
| `X-BusinessOS-Signature` | `t=<unix>,v1=<hex HMAC-SHA256>` |
| `X-BusinessOS-Event` | Event type, for example `sale.created` |
| `X-BusinessOS-Delivery` | Delivery UUID, also the body `id` |
| `X-BusinessOS-Timestamp` | Unix timestamp used in the signature |
| `User-Agent` | `BusinessOS-Webhooks/1.0` |

The signature is `v1 = HMAC-SHA256(secret, "<timestamp>.<raw body>")` rendered
as lowercase hex, where `<timestamp>` is the decimal Unix timestamp in `t`.
Verify it against the raw request body before parsing JSON, use a
constant-time comparison, and reject signatures whose timestamp is more than
five minutes from your clock. The header may contain multiple `v1` values;
accept the request if any one matches. Redirects are not followed.

Go verification example:

```go
func verify(secret string, timestamp int64, signatureHex string, body []byte) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(strings.ToLower(signatureHex)), []byte(expected))
}
```

### Retries and delivery logs

A dispatcher runs at startup and every 10 seconds. It atomically claims due
pending/retrying deliveries with `FOR UPDATE SKIP LOCKED`, sends each with a
10-second HTTP timeout, and records the response status, truncated body, error,
duration and timestamps. Deliveries to inactive subscriptions are not claimed.

A `2xx` response marks the delivery `delivered`. Non-`2xx` responses and
network errors schedule a retry with backoff:

| After failed attempt | Wait before next attempt |
| --- | --- |
| 1 | 30 seconds |
| 2 | 2 minutes |
| 3 | 10 minutes |
| 4 | 30 minutes |
| 5 | 2 hours |
| 6+ | 6 hours |

`WEBHOOK_MAX_ATTEMPTS` (default `6`) caps total attempts including the first.
When an attempt reaches the cap the delivery becomes `failed`; with the default
cap the retry delays in use are 30 seconds through 2 hours, and the 6-hour
backoff applies if the cap is raised. Each claim increments `attempt` before
sending, so a crash mid-attempt can consume an attempt; receivers should
deduplicate using the delivery UUID in `X-BusinessOS-Delivery`.

`POST /api/v1/webhook-deliveries/:id/retry` resets a `failed` delivery to
`pending` with `attempt: 0`, clears its response fields and makes it due
immediately. Any other status returns `409`.

## Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `API_RATE_LIMIT_PER_MINUTE` | `120` | Per-key public API requests allowed per minute |
| `WEBHOOK_MAX_ATTEMPTS` | `6` | Maximum delivery attempts before marking `failed` |
