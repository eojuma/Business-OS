/**
 * Business OS service worker.
 *
 * Offline v1 is intentionally read-only: GET data for key screens is cached
 * per signed-in business/user scope, while writes are never queued. Keep this
 * file plain JavaScript because it is served directly from /public.
 */
const CACHE_VERSION = "v1";
const CACHE_PREFIX = "business-os-";
const SHELL_CACHE = `business-os-shell-${CACHE_VERSION}`;
const STATIC_CACHE = `business-os-static-${CACHE_VERSION}`;
const META_CACHE = "business-os-meta";
const DATA_CACHE_ROOT = "business-os-data-";
const DATA_CACHE_PREFIX = `${DATA_CACHE_ROOT}${CACHE_VERSION}:`;
const SCOPE_META_URL = "/__business-os__/offline-scope";
const OFFLINE_URL = "/offline.html";
const DATA_TIMEOUT_MS = 3000;
const OFFLINE_READ_ONLY_MESSAGE =
  "Offline: changes require a connection. Reconnect and try again.";
const OFFLINE_NO_DATA_MESSAGE =
  "Offline: no saved data is available for this screen. Reconnect and try again.";

const PRECACHE_URLS = [
  OFFLINE_URL,
  "/manifest.webmanifest",
  "/icons/icon.svg",
  "/icons/icon-192.png",
  "/icons/icon-512.png",
  "/icons/icon-maskable-512.png",
  "/icons/apple-touch-icon.png",
];

const API_ALLOWLIST = new Set([
  "/auth/me",
  "/business",
  "/locations",
  "/analytics/overview",
  "/analytics/top-products",
  "/analytics/slow-moving",
  "/sales-targets",
  "/products",
  "/inventory/levels",
  "/inventory/low-stock",
  "/customers",
  "/customers/aging",
  "/customers/above-balance",
  "/sales",
  "/invoices",
  "/notifications",
  "/notifications/unread-count",
]);

const SAFE_METHODS = new Set(["GET", "HEAD", "OPTIONS"]);

let scopeState;
let scopeQueue = Promise.resolve();

function absoluteUrl(pathOrUrl) {
  return new URL(pathOrUrl, self.location.origin).href;
}

function serializeScopeTask(task) {
  const result = scopeQueue.then(task, task);
  scopeQueue = result.then(
    () => undefined,
    () => undefined,
  );
  return result;
}

function dataCacheName(scope) {
  return `${DATA_CACHE_PREFIX}${encodeURIComponent(scope)}`;
}

async function deleteDataCaches() {
  const keys = await caches.keys();
  const dataKeys = keys.filter((key) => key.startsWith(DATA_CACHE_ROOT));
  await Promise.all(dataKeys.map((key) => caches.delete(key)));
}

async function readMetaScope() {
  const cache = await caches.open(META_CACHE);
  const response = await cache.match(absoluteUrl(SCOPE_META_URL));
  if (!response) return null;
  try {
    const scope = (await response.text()).trim();
    return scope || null;
  } catch {
    return null;
  }
}

async function writeMetaScope(scope) {
  const cache = await caches.open(META_CACHE);
  if (scope) {
    await cache.put(
      absoluteUrl(SCOPE_META_URL),
      new Response(scope, {
        status: 200,
        headers: { "Content-Type": "text/plain" },
      }),
    );
  } else {
    await cache.delete(absoluteUrl(SCOPE_META_URL));
  }
}

function loadScopeOnce() {
  if (scopeState !== undefined) return Promise.resolve(scopeState);
  return serializeScopeTask(async () => {
    if (scopeState === undefined) scopeState = await readMetaScope();
    return scopeState;
  });
}

function setScope(scope) {
  return serializeScopeTask(async () => {
    if (scopeState === undefined) scopeState = await readMetaScope();
    if (scopeState === scope) return scope;
    await deleteDataCaches();
    await writeMetaScope(scope);
    scopeState = scope;
    return scope;
  });
}

function clearScope() {
  return serializeScopeTask(async () => {
    await deleteDataCaches();
    await writeMetaScope(null);
    scopeState = null;
  });
}

async function currentScope() {
  return loadScopeOnce();
}

function nonEmptyString(value) {
  return typeof value === "string" && value.trim() ? value : null;
}

function scopeFromToken(token) {
  if (!token) return null;
  try {
    const part = token.split(".")[1];
    if (!part) return null;
    const normalized = part.replace(/-/g, "+").replace(/_/g, "/");
    const padded = normalized.padEnd(Math.ceil(normalized.length / 4) * 4, "=");
    const claims = JSON.parse(atob(padded));
    const businessId = nonEmptyString(claims && claims.business_id);
    const userId = nonEmptyString(claims && claims.user_id);
    if (!businessId || !userId) return null;
    return `${businessId}:${userId}`;
  } catch {
    return null;
  }
}

function scopeFromRequest(request) {
  const header =
    request.headers && typeof request.headers.get === "function"
      ? request.headers.get("Authorization")
      : null;
  if (!header || !header.startsWith("Bearer ")) return null;
  return scopeFromToken(header.slice("Bearer ".length).trim());
}

async function ensureRequestScope(request) {
  const tokenScope = scopeFromRequest(request);
  if (!tokenScope) return currentScope();
  return setScope(tokenScope);
}

function normalizeScope(value) {
  return typeof value === "string" && value.trim() && value.length <= 256
    ? value
    : null;
}

function endpointPath(urlString) {
  let url;
  try {
    url = new URL(urlString, self.location.origin);
  } catch {
    return null;
  }
  const path = url.pathname.replace(/\/+$/, "");
  if (path === "/api/v1") return "/";
  if (path.startsWith("/api/v1/")) return path.slice("/api/v1".length);
  if (path === "/api") return "/";
  if (path.startsWith("/api/")) return path.slice("/api".length);
  return null;
}

function isApiRequest(urlString) {
  return endpointPath(urlString) !== null;
}

function isSameOrigin(urlString) {
  try {
    return new URL(urlString, self.location.origin).origin === self.location.origin;
  } catch {
    return false;
  }
}

function isNavigationRequest(request) {
  return request.mode === "navigate" || request.destination === "document";
}

function isRscRequest(request) {
  if (request.headers && typeof request.headers.get === "function") {
    if (request.headers.get("RSC") === "1") return true;
  }
  try {
    return new URL(request.url).searchParams.has("_rsc");
  } catch {
    return false;
  }
}

function isStaticRequest(request) {
  if (!isSameOrigin(request.url)) return false;
  let url;
  try {
    url = new URL(request.url);
  } catch {
    return false;
  }
  if (url.pathname.startsWith("/_next/static/")) return true;
  if (
    url.pathname.startsWith("/icons/") ||
    url.pathname === "/manifest.webmanifest"
  ) {
    return true;
  }
  return ["style", "script", "font", "image", "manifest"].includes(
    request.destination,
  );
}

function isCacheableResponse(response) {
  if (!response) return false;
  if (response.type === "opaque" || response.type === "opaqueredirect") {
    return false;
  }
  if (response.type === "error") return false;
  if (response.status < 200 || response.status >= 300) return false;
  const cacheControl = response.headers.get("Cache-Control") || "";
  if (/\bno-store\b/i.test(cacheControl)) return false;
  return true;
}

function jsonResponse(status, body) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      "Content-Type": "application/json",
      "Cache-Control": "no-store",
      "Access-Control-Allow-Origin": "*",
    },
  });
}

function offlineWriteResponse() {
  return jsonResponse(503, {
    success: false,
    error: OFFLINE_READ_ONLY_MESSAGE,
  });
}

async function broadcast(message) {
  if (!self.clients || typeof self.clients.matchAll !== "function") return;
  try {
    const clients = await self.clients.matchAll({
      type: "window",
      includeUncontrolled: true,
    });
    for (const client of clients) {
      try {
        client.postMessage(message);
      } catch {
        // A closing client can reject the message; other tabs still need it.
      }
    }
  } catch {
    // Messaging is a UI enhancement; cache responses must still be returned.
  }
}

async function fetchWithTimeout(request, timeoutMs) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    return await fetch(request, { signal: controller.signal });
  } finally {
    clearTimeout(timer);
  }
}

async function readDataCache(url, scope) {
  return serializeScopeTask(async () => {
    if (scopeState === undefined) scopeState = await readMetaScope();
    if (scopeState !== scope) return undefined;
    const cache = await caches.open(dataCacheName(scope));
    return cache.match(url);
  });
}

async function storeDataResponse(url, response, scope) {
  return serializeScopeTask(async () => {
    if (scopeState === undefined) scopeState = await readMetaScope();
    if (scopeState !== scope) return;
    const cache = await caches.open(dataCacheName(scope));
    await cache.put(url, response);
  });
}

async function clearScopeForUnauthorized() {
  try {
    await clearScope();
  } catch {
    // Keeping the response path moving is safer than failing a 401 response.
  }
}

async function handleApiWrite(request) {
  if (self.navigator && self.navigator.onLine === false) {
    return offlineWriteResponse();
  }
  try {
    const response = await fetch(request);
    if (response.status === 401) await clearScopeForUnauthorized();
    return response;
  } catch {
    return offlineWriteResponse();
  }
}

async function handleApiGet(event) {
  const { request } = event;
  const path = endpointPath(request.url);
  let scope = null;
  try {
    scope = await ensureRequestScope(request);
  } catch {
    scope = null;
  }

  if (!path || !API_ALLOWLIST.has(path)) {
    const response = await fetch(request);
    if (response.status === 401) await clearScopeForUnauthorized();
    await broadcast({ type: "OFFLINE_NETWORK_SUCCESS" });
    return response;
  }

  let response;
  try {
    response = await fetchWithTimeout(request, DATA_TIMEOUT_MS);
  } catch {
    if (scope) {
      try {
        const cached = await readDataCache(request.url, scope);
        if (cached) {
          await broadcast({
            type: "OFFLINE_CACHE_FALLBACK",
            url: request.url,
          });
          return cached;
        }
      } catch {
        // Fall through to the offline error response.
      }
    }
    return jsonResponse(503, {
      success: false,
      error: OFFLINE_NO_DATA_MESSAGE,
    });
  }

  if (response.status === 401) {
    await clearScopeForUnauthorized();
  } else if (scope && isCacheableResponse(response)) {
    try {
      await storeDataResponse(request.url, response.clone(), scope);
    } catch {
      // Quota or private-mode failures must not hide the live response.
    }
  }
  await broadcast({ type: "OFFLINE_NETWORK_SUCCESS" });
  return response;
}

function normalizedRscUrl(urlString) {
  try {
    const url = new URL(urlString, self.location.origin);
    url.searchParams.delete("_rsc");
    url.hash = "";
    return url.href;
  } catch {
    return urlString;
  }
}

async function readPageCache(requestUrl, isRsc) {
  const cache = await caches.open(SHELL_CACHE);
  const exact = await cache.match(requestUrl);
  if (exact) return exact;
  if (isRsc) {
    const normalized = normalizedRscUrl(requestUrl);
    if (normalized !== requestUrl) {
      const fallback = await cache.match(normalized);
      if (fallback) return fallback;
    }
  }
  return undefined;
}

async function storePageResponse(requestUrl, response, isRsc) {
  const cache = await caches.open(SHELL_CACHE);
  const normalizedResponse = isRsc ? response.clone() : null;
  await cache.put(requestUrl, response);
  if (isRsc && normalizedResponse) {
    const normalized = normalizedRscUrl(requestUrl);
    if (normalized !== requestUrl) {
      await cache.put(normalized, normalizedResponse);
    }
  }
}

async function handlePageRequest(event, isRsc) {
  const { request } = event;
  let response;
  try {
    response = await fetch(request);
  } catch {
    try {
      const cached = await readPageCache(request.url, isRsc);
      if (cached) {
        if (isRsc) {
          await broadcast({
            type: "OFFLINE_CACHE_FALLBACK",
            url: request.url,
          });
        }
        return cached;
      }
      if (!isRsc) {
        const offline = await caches.match(absoluteUrl(OFFLINE_URL));
        if (offline) return offline;
      }
    } catch {
      // Fall through to the offline response below.
    }
    return new Response("Offline", {
      status: 503,
      headers: {
        "Content-Type": "text/plain; charset=utf-8",
        "Cache-Control": "no-store",
      },
    });
  }

  if (isCacheableResponse(response)) {
    try {
      await storePageResponse(request.url, response.clone(), isRsc);
    } catch {
      // Page caching is best-effort; the live response still wins.
    }
  }
  await broadcast({ type: "OFFLINE_NETWORK_SUCCESS" });
  return response;
}

async function handleStaticRequest(request) {
  const cached = await caches.match(request.url);
  if (cached) return cached;
  const response = await fetch(request);
  if (isCacheableResponse(response)) {
    try {
      const cache = await caches.open(STATIC_CACHE);
      await cache.put(request.url, response.clone());
    } catch {
      // Static caching is best-effort.
    }
  }
  return response;
}

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(SHELL_CACHE)
      .then((cache) => cache.addAll(PRECACHE_URLS))
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    (async () => {
      const activeScope = await loadScopeOnce().catch(() => null);
      const keep = new Set([SHELL_CACHE, STATIC_CACHE, META_CACHE]);
      if (activeScope) keep.add(dataCacheName(activeScope));
      const keys = await caches.keys();
      await Promise.all(
        keys.map((key) =>
          key.startsWith(CACHE_PREFIX) && !keep.has(key)
            ? caches.delete(key)
            : Promise.resolve(false),
        ),
      );
      await self.clients.claim();
    })(),
  );
});

self.addEventListener("message", (event) => {
  const data = event.data || {};
  if (data.type === "SET_OFFLINE_SCOPE") {
    const scope = normalizeScope(data.scope);
    if (scope) {
      event.waitUntil(setScope(scope).catch(() => undefined));
    }
  } else if (data.type === "CLEAR_OFFLINE_SCOPE") {
    event.waitUntil(clearScope().catch(() => undefined));
  }
});

self.addEventListener("fetch", (event) => {
  const { request } = event;

  if (!SAFE_METHODS.has(request.method)) {
    if (isApiRequest(request.url)) {
      event.respondWith(handleApiWrite(request));
    }
    return;
  }

  if (request.method !== "GET") return;

  if (isApiRequest(request.url)) {
    event.respondWith(handleApiGet(event));
    return;
  }

  if (!isSameOrigin(request.url)) return;

  if (isNavigationRequest(request)) {
    event.respondWith(handlePageRequest(event, false));
    return;
  }

  if (isRscRequest(request)) {
    event.respondWith(handlePageRequest(event, true));
    return;
  }

  if (isStaticRequest(request)) {
    event.respondWith(handleStaticRequest(request));
  }
});
