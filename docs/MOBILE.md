# Mobile app (Expo / React Native)

The mobile app gives store owners and staff a focused field client for the
Business OS API: dashboard metrics, inventory search and low-stock checks,
product stock and movements, sale entry, and the sale-recording assistant.
It reuses the same API client, zod validation, permission matrix, formatting
and business helpers as the web app through `@business-os/shared`.

## Stack

| Layer | Technology |
|---|---|
| Runtime | Expo SDK 58, React Native 0.88, React 19 |
| Routing | Expo Router (typed route groups) |
| Language | TypeScript (strict) |
| Storage | `expo-secure-store` for the JWT, cached user and theme preference |
| Connectivity | `@react-native-community/netinfo` |
| Shared logic | `@business-os/shared` workspace package |
| Tests | Jest (`jest-expo`) and React Native Testing Library |

Root npm workspaces cover `apps/mobile` and `packages/shared` only. The
existing Next.js app stays in `frontend/` for this milestone; moving it to
`apps/web` is a follow-up.

## Repository layout

```text
apps/mobile/
├── app.json                         Expo config, plugins, splash and icons
├── .env.example                     EXPO_PUBLIC_API_URL template
├── src/
│   ├── app/                         Expo Router routes
│   │   ├── _layout.tsx              Providers, Stack and StatusBar
│   │   ├── (auth)/                  Login route and signed-in redirect
│   │   └── (app)/                   Authenticated tabs and product detail
│   ├── screens/                     Dashboard, inventory, product, sales, assistant, account
│   ├── components/                  UI primitives and theme toggle
│   ├── hooks/                       Auth, permissions, resource, network
│   ├── lib/                         Config, endpoints, errors, navigation, SecureStore
│   └── theme/                       Web-matched tokens and ThemeProvider
└── packages/shared/src/             API client, zod schemas, permissions, helpers
```

## Prerequisites

- Node.js 22.13+ or 24.3+ (CI and `mise` use Node 24; Expo SDK 58 requires it).
- npm 10+.
- Expo Go on a device, or an iOS simulator / Android emulator.
- A running Business OS API (`http://localhost:8080/api/v1` locally).
  Assistant features additionally need the backend `AI_API_KEY`.

## Environment variables

| Variable | Default | Purpose |
|---|---|---|
| `EXPO_PUBLIC_API_URL` | `http://localhost:8080/api/v1` | API base URL including `/api/v1`. Expo inlines `EXPO_PUBLIC_*` values at bundle time. |

Create a local override:

```bash
cp apps/mobile/.env.example apps/mobile/.env.local
```

Set `EXPO_PUBLIC_API_URL` in `apps/mobile/.env.local`. Restart the Metro
bundler after changing it; if an old value is still bundled, run
`npx expo start -c` from `apps/mobile`. Never put secrets in `EXPO_PUBLIC_*`
variables: they are embedded in the client bundle.

## Local setup and run

From the repository root:

```bash
npm ci
npm run shared:build
cp apps/mobile/.env.example apps/mobile/.env.local
npm run mobile:start
```

`npm run mobile:start` runs `expo start` in the workspace. From the Expo CLI
press `i` for the iOS simulator, `a` for the Android emulator, or scan the QR
code with Expo Go. The same commands are available directly under
`apps/mobile`:

```bash
cd apps/mobile
npx expo start
npx expo start --android
npx expo start --ios
```

Ensure the API is running first, for example `make up` or
`docker compose up -d postgres redis && make backend-run`.

## Connecting to the API

The base URL depends on where the app runs:

| Client | API base URL |
|---|---|
| iOS simulator | `http://localhost:8080/api/v1` |
| Android emulator | `http://10.0.2.2:8080/api/v1` (host loopback alias) |
| Physical device on same Wi-Fi | `http://<your-computer-lan-ip>:8080/api/v1` |
| Deployed API | `https://<api-host>/api/v1` |

All requests go through `apps/mobile/src/lib/endpoints.ts`, which wraps the
shared `createApiClient` with zod response validation and typed endpoint
methods. The client attaches the bearer token from SecureStore and invokes the
auth layer on protected `401` responses.

For physical devices, use the computer's LAN address, not `localhost`, and
make sure the host firewall allows port `8080`. Production builds should use
HTTPS.

## Authentication and session

- Login posts to `/auth/login` using the shared `loginInputSchema` validation.
  Unverified accounts (`email_not_verified`) get an inline resend action that
  calls `/auth/email/resend`.
- The JWT is stored in SecureStore under `business_os_token`; the cached user
  is validated with `userSchema` and stored under `business_os_user`.
- On launch, `AuthProvider` restores the session and refreshes the user from
  `/auth/me`. A network failure keeps the cached user so read screens can show
  offline states. A `401` clears the session and shows the expired-session
  notice on the login screen.
- Sign-out requires confirmation on the Account screen, clears SecureStore and
  returns to `/login`.
- The selected theme preference is stored under `business_os_theme`.

## Screens and permissions

Tabs are filtered with the shared RBAC matrix (`packages/shared/src/permissions.ts`);
unauthorised tabs are hidden with `href: null`, and each screen also renders a
permission notice when opened directly without access.

| Screen | Route | Required permissions | API calls |
|---|---|---|---|
| Dashboard | `/` | `analytics:read` | `GET /analytics/overview` |
| Inventory | `/inventory` | `products:read` + `inventory:read` | `GET /products`, `GET /inventory/levels` |
| Product detail | `/product/[id]` | `products:read` + `inventory:read` | `GET /products/:id`, `GET /inventory/levels`, `GET /inventory/movements/:product_id` |
| New sale | `/sales` | `sales:create` + `products:read` (credit also uses `customers:read`) | `GET /products`, `GET /inventory/levels`, `GET /customers`, `POST /sales/preview`, `POST /sales` |
| Assistant | `/assistant` | `assistant:use` | `POST /assistant/interpret`, `POST /assistant/confirm` |
| Account | `/account` | `account:self` | Local only (profile, theme, API URL, sign-out) |

Key behaviours:

- **Dashboard** shows revenue, profit, sales count, average sale, units sold,
  customer credit, supplier debt and low-stock count, with quick actions and
  pull-to-refresh.
- **Inventory** searches by name, SKU, barcode or category, merges product and
  stock-level data, highlights low stock and opens product detail.
- **Product detail** shows price, stock summaries, low-stock status and recent
  stock movements with formatted dates.
- **New sale** builds a multi-line cart with quantity controls, chooses cash or
  credit, selects a customer for credit sales (warns on credit hold), debounces
  `/sales/preview` for authoritative totals/discounts/tax, submits `/sales`,
  and shows a receipt with the reference and reset action.
- **Assistant** sends the last eight messages as context to
  `/assistant/interpret`, renders sale previews with explicit Confirm and Cancel
  actions, records sales only through `/assistant/confirm`, keeps confirmation
  state per preview, supports retry and starting a new chat, and offers quick
  prompts.
- **Account** shows name, email, role, business ID, theme selector, active API
  URL and confirmed sign-out.

## Offline, loading and error states

`useResource` handles initial loading, pull-to-refresh, abort-on-unmount,
retry and network error detection. Screens show:

- loading indicators during initial loads and sale previews;
- empty states for missing products, customers, movements or search matches;
- offline banners from NetInfo and network-aware error states with retry;
- inline validation and API error messages for forms and mutations.

Writes (sales and assistant confirmation) require a connection; there is no
offline write queue yet.

## Theme and accessibility

`apps/mobile/src/theme/tokens.ts` mirrors the semantic RGB tokens in
`frontend/app/globals.css`, so light and dark palettes match the web app.
`ThemeProvider` supports `light`, `dark` and `system` (follows the device
scheme) and persists the choice in SecureStore. `StatusBar` and the theme
toggle follow the resolved theme.

Interactive controls use at least 44-point touch targets, accessibility roles
(button, radio, header, alert, radiogroup), labels, selected/disabled states
and live regions where appropriate. Lists and forms support pull-to-refresh
and keyboard avoidance.

## Shared package

`@business-os/shared` (`packages/shared`) is platform-neutral and has no React
Native dependencies:

- `api-client.ts`: fetch wrapper with envelope unwrapping, zod validation,
  `ApiError` with network/unauthorized flags and protected-401 handling.
- `schemas.ts`: zod schemas and inferred types for auth, products, inventory,
  sales, customers, assistant and analytics.
- `permissions.ts`: role labels and the RBAC permission matrix.
- `format.ts`: minor-unit currency formatting (`KSh`), counts and dates.
- `inventory.ts`: stock merging, search, low-stock filtering and summaries.
- `assistant.ts`: request history trimming, preview confirmation checks and
  sale payload helpers.

It compiles to CommonJS in `packages/shared/dist` with `npm run shared:build`
(also run by `npm ci` through the package `prepare` script). Mobile typecheck,
lint, tests and exports need that build first.

## Testing and checks

From the repository root:

```bash
npm run shared:build
npm run check:shared     # shared typecheck + 19 Vitest tests
npm run mobile:lint      # Expo ESLint config
npm run mobile:typecheck # tsc --noEmit
npm run mobile:test      # 23 Jest tests
npm run mobile:export    # export Android and iOS bundles to apps/mobile/dist
```

`npm run check:mobile` runs the full mobile chain after building shared.
CI runs these as separate `Shared Test`, `Mobile Lint`, `Mobile Type Check`,
`Mobile Test` and `Mobile Export (Android & iOS)` jobs.

The mobile tests cover session persistence and expiry handling, endpoint
wiring, navigation permissions, theme tokens, login validation and resend,
dashboard restrictions, inventory search, product detail, sale preview and
credit validation, and assistant confirm/cancel flows.

## Bundles and native builds

`npm run mobile:export` runs `expo export` for Android and iOS and writes
Hermes bundles and assets to `apps/mobile/dist/android` and
`apps/mobile/dist/ios`, proving both platforms bundle cleanly in CI. Native
`ios/` and `android/` folders are generated on demand with
`npx expo prebuild` and are ignored by git. Running on devices uses Expo Go or
a development build; store signing and EAS builds are not part of this
milestone.

## Known limitations

- `frontend/` remains the web app path; moving it under `apps/web` is a
  follow-up.
- No offline mutation queue; sales and assistant actions need connectivity.
- Push notifications, receipt OCR, barcode scanning, supplier/purchase flows
  and reports remain web-only.
- The assistant needs the backend AI provider configured (`AI_API_KEY`).
- Native release signing/EAS configuration is not included yet.
