# Offline / PWA mode

Business OS v1 offline mode is **read-only**. The app installs as a PWA,
keeps a cached app shell, and shows saved data for key screens while the network
is unavailable. It does not queue writes and has no sync or conflict-resolution
flow.

## Manifest and icons

- `frontend/public/manifest.webmanifest` defines the installed app: name,
  standalone display, start URL `/dashboard`, scope `/`, theme/background
  colours, icons and shortcuts.
- Shortcuts open Overview, Sales, Inventory and Customers.
- Icons live in `frontend/public/icons/`: `icon-192.png`, `icon-512.png`,
  `icon-maskable-512.png` (safe-zone maskable icon), `apple-touch-icon.png`,
  and the SVG source `icon.svg`.
- `frontend/app/layout.tsx` links the manifest, app icons, Apple web-app
  metadata and light/dark theme colours.
- `frontend/next.config.js` serves `/sw.js` with `no-cache` and
  `Service-Worker-Allowed: /`, and serves the manifest as
  `application/manifest+json`.

The service worker is registered only in production builds by
`frontend/components/service-worker-register.tsx`. It is skipped in `next dev`
to avoid interfering with hot reloading.

## Cache strategy

`frontend/public/sw.js` is a custom, dependency-free service worker.

| Request | Strategy | Cache |
| --- | --- | --- |
| Install precache | Precache | `/offline.html`, manifest, SVG/PNG icons |
| Same-origin static assets (`/_next/static/`, scripts, styles, fonts, images, icons, manifest) | Cache-first; network fills cache | `business-os-static-v1` for runtime assets; shell cache for precached assets |
| Same-origin page navigations and Next.js RSC requests | Network-first; cached response fallback; cached `/offline.html` for uncached navigations | `business-os-shell-v1` |
| Allowlisted API `GET` requests | Network-first with a 3 second timeout; cached response fallback | `business-os-data-v1:<scope>` |
| Other API `GET` requests | Network only; not cached | None |
| API writes (`POST`, `PUT`, `PATCH`, `DELETE`) | Passed through online; rejected offline with `503` JSON | None |

Allowlisted API paths are matched after the API base path (the `/api/v1` prefix
is stripped during matching, and trailing slashes are ignored):

- `/auth/me`, `/business`, `/locations`
- `/analytics/overview`, `/analytics/top-products`, `/analytics/slow-moving`
- `/sales-targets`
- `/products`, `/inventory/levels`, `/inventory/low-stock`
- `/customers`, `/customers/aging`, `/customers/above-balance`
- `/sales`, `/invoices`
- `/notifications`, `/notifications/unread-count`

Responses are cached only when they are 2xx and do not include
`Cache-Control: no-store`. Query strings are part of the cache key. RSC
responses are also cached without their `_rsc` cache-busting query parameter so
client-side navigation can reuse the saved route payload offline.

Cache storage names are versioned (`business-os-shell-v1`,
`business-os-static-v1`, `business-os-data-v1:<encoded-scope>`). Activating a
new service worker removes stale versions while keeping the active data scope.
The active scope is stored in `business-os-meta` so it survives service worker
restarts.

## Read-only policy

There is no offline write queue, background sync, optimistic write or conflict
resolution in v1. When a write cannot reach the network, the service worker
returns:

```json
{
  "success": false,
  "error": "Offline: changes require a connection. Reconnect and try again."
}
```

The response status is `503` with `Cache-Control: no-store`. Existing form
handlers already display `response.data.error`, so users see the same message
in the UI. While offline, `components/offline-banner.tsx` shows a read-only
banner. If the service worker serves saved data, the banner also states that
saved data is being shown. The cached-data notice clears after a successful live
network response from the service worker.

## Cache scoping and session cleanup

API data is scoped to the signed-in `business_id:user_id` pair.

- The scope is derived from the JWT `business_id` and `user_id` claims in the
  `Authorization` header, and kept in sync with `/auth/me` through
  `frontend/lib/offline.ts`.
- The service worker stores the scope in `business-os-meta`.
- Switching to a different business or user clears every previous data cache
  before caching new responses.
- Signing out sends `CLEAR_OFFLINE_SCOPE` and removes cached data.
- A `401` response sends the session back to sign-in and clears cached data;
  a late `401` from an older token does not clear a newer session's cache.

The shell and static caches are shared, but they contain no business data;
business records live only in the scoped data cache.

## Limitations

- Offline v1 is read-only. Writes require a live connection and the server
  remains the source of truth; there is no queued-write replay or conflict
  policy.
- Only the allowlisted read endpoints are cached. Other screens and endpoints
  need a connection.
- Pages, RSC payloads and API data are cached on demand. A screen must be
  visited online at least once (and its API calls must complete) before it can
  be viewed offline. Precache covers the standalone `/offline.html` shell and
  app icons/manifest, not authenticated dashboard data.
- Saved data is a snapshot from the last successful response and can be stale.
  A response older than the network timeout or cached before a server-side
  change is still shown until a live request succeeds.
- Cache size is bounded only by the browser's storage quota; old runtime static
  assets are removed when the service worker cache version changes.
- The service worker requires HTTPS or `localhost`, as required by the browser
  service-worker and installability rules.
- Offline mode is intentionally not supported in `next dev`; verify with a
  production build and `next start`.

## Manual offline verification

1. Start the backend and frontend as usual (`mise exec -- npm run dev` is fine
   for the backend; build the frontend with
   `NEXT_PUBLIC_API_URL=http://localhost:8080/api/v1 mise exec -- npm run build`
   and start it with `mise exec -- npm run start`).
2. Open the app at `http://localhost:3000`, sign in, and let each key screen
   finish loading while online: Overview, Sales, Inventory, Products,
   Customers, Invoices, and Notifications.
3. Open Chrome DevTools → **Application** → **Service Workers** and confirm
   `/sw.js` is activated and controlling the page. Check **Cache Storage** for
   `business-os-shell-v1`, `business-os-static-v1`,
   `business-os-meta`, and the scoped `business-os-data-v1:...` cache.
4. Open **Application** → **Manifest** and confirm the name, start URL, icons
   and standalone display. The install prompt/icon should be available in the
   browser address bar.
5. Set DevTools **Network** throttling to **Offline** (or disconnect the
   network), reload the dashboard, and navigate between the previously visited
   screens. Confirm the read-only banner appears and saved data renders.
6. Visit a screen that was never loaded online and confirm the offline shell
   (`/offline.html`) appears instead of a blank browser error page.
7. While offline, try a write action such as creating a product or sale.
   Confirm the UI displays `Offline: changes require a connection. Reconnect
   and try again.` and no data is queued.
8. Reconnect to the network and trigger a live request. Confirm the cached-data
   notice clears after the successful network response.
9. Sign out and confirm Cache Storage no longer contains a data cache. Sign in
   as a different user or workspace and confirm no data from the previous
   scope appears in the new data cache.

## Lighthouse verification

1. Serve the production build over `http://localhost:3000` (or HTTPS in
   deployment).
2. In Chrome DevTools, open **Lighthouse**, select the **Progressive Web App**
   category when it is available in your Chrome/Lighthouse version, and run
   the audit. Lighthouse category availability varies by version; newer
   Lighthouse releases may not show a separate PWA category. In that case use
   the **Application** panel checks above, plus the browser's installability
   indicator.
3. If the PWA category is unavailable, run Lighthouse with Performance and
   Best Practices, then verify installability manually through the Application
   panel: manifest loads with no errors, icons resolve, service worker is
   active, and the app installs.
4. After the first online visit, enable offline mode in Lighthouse or in
   DevTools and reload. Confirm the page still renders the app shell and
   cached data rather than the browser's offline error page.
5. Record the browser version, Lighthouse version and results with the change
   if PWA-specific scoring is required; PWA audit names and weights change
   between releases.

## Tests

- `frontend/lib/offline.test.ts` covers scope extraction, token parsing and
  service-worker scope/clear messaging.
- `frontend/lib/service-worker.test.ts` loads `public/sw.js` in a mocked
  service-worker environment and covers precache, allowlisted API caching,
  timeouts, `no-store`/non-2xx filtering, offline write rejection, 401 cleanup,
  scope changes, restart persistence, static assets and navigation/RSC
  fallbacks.
- `frontend/lib/pwa-assets.test.ts` validates the manifest fields and icon
  files, and checks the offline shell is self-contained.
- `frontend/components/offline-banner.test.tsx` covers offline, cached-data and
  recovery banner states.
