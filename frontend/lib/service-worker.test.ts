import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import vm from "node:vm";
import { afterEach, describe, expect, it, vi } from "vitest";

const SW_SOURCE = readFileSync(
  fileURLToPath(new URL("../public/sw.js", import.meta.url)),
  "utf8",
);
const ORIGIN = "https://app.business-os.test";
const API = "https://api.business-os.test/api/v1";
const SHELL_CACHE = "business-os-shell-v1";
const STATIC_CACHE = "business-os-static-v1";
const META_CACHE = "business-os-meta";
const META_URL = `${ORIGIN}/__business-os__/offline-scope`;
const SCOPE_A = "business-a:user-a";
const SCOPE_B = "business-b:user-b";
const TOKEN_A = tokenFor("business-a", "user-a");
const TOKEN_B = tokenFor("business-b", "user-b");
const OFFLINE_MESSAGE =
  "Offline: changes require a connection. Reconnect and try again.";

type CacheRequest = string | { url: string };
type FetchImpl = (input: unknown, init?: RequestInit) => Promise<Response>;

function tokenFor(businessId: string, userId: string): string {
  const payload = Buffer.from(
    JSON.stringify({ business_id: businessId, user_id: userId }),
  ).toString("base64url");
  return `header.${payload}.signature`;
}

function fakeRequest(
  url: string,
  options: {
    method?: string;
    headers?: Record<string, string>;
    mode?: string;
    destination?: string;
  } = {},
) {
  const absolute = new URL(url, ORIGIN).toString();
  const headers = new Headers(options.headers);
  return {
    url: absolute,
    method: options.method || "GET",
    headers,
    mode: options.mode || "cors",
    destination: options.destination || "",
    clone() {
      return fakeRequest(absolute, {
        method: options.method,
        headers: Object.fromEntries(headers.entries()),
        mode: options.mode,
        destination: options.destination,
      });
    },
  };
}

function requestUrl(request: CacheRequest): string {
  return new URL(typeof request === "string" ? request : request.url, ORIGIN).toString();
}

class FakeCache {
  entries = new Map<string, Response>();

  constructor(
    private readonly fetchImpl: FetchImpl,
    private readonly base: string,
  ) {}

  async match(request: CacheRequest): Promise<Response | undefined> {
    const response = this.entries.get(requestUrl(request));
    return response?.clone();
  }

  async put(request: CacheRequest, response: Response): Promise<void> {
    this.entries.set(requestUrl(request), response.clone());
  }

  async delete(request: CacheRequest): Promise<boolean> {
    return this.entries.delete(requestUrl(request));
  }

  async addAll(urls: string[]): Promise<void> {
    for (const url of urls) {
      const response = await this.fetchImpl(requestUrl(url));
      if (!response.ok) {
        throw new TypeError(`Failed to fetch ${url}`);
      }
      this.entries.set(requestUrl(url), response.clone());
    }
  }
}

type Worker = ReturnType<typeof createWorker>;

function createWorker(options: {
  onLine?: boolean;
  fetchImpl?: FetchImpl;
  cacheStore?: Map<string, FakeCache>;
} = {}) {
  const networkFetch = vi.fn<FetchImpl>(
    options.fetchImpl ||
      (async () =>
        new Response("network", {
          status: 200,
          headers: { "Content-Type": "text/plain" },
        })),
  );
  const openCaches = options.cacheStore || new Map<string, FakeCache>();
  const listeners: Record<string, (event: unknown) => void> = {};
  const postedMessages: unknown[] = [];
  const state = { claimed: false, skipped: false };

  const caches = {
    async open(name: string) {
      let cache = openCaches.get(name);
      if (!cache) {
        cache = new FakeCache(networkFetch, ORIGIN);
        openCaches.set(name, cache);
      }
      return cache;
    },
    async keys() {
      return [...openCaches.keys()];
    },
    async delete(name: string) {
      return openCaches.delete(name);
    },
    async match(request: CacheRequest) {
      for (const cache of openCaches.values()) {
        const response = await cache.match(request);
        if (response) return response;
      }
      return undefined;
    },
  };

  const clients = {
    async claim() {
      state.claimed = true;
    },
    async matchAll() {
      return [{ postMessage: (message: unknown) => postedMessages.push(message) }];
    },
  };

  const location = {
    origin: ORIGIN,
    href: `${ORIGIN}/sw.js`,
    pathname: "/sw.js",
  };

  const sandbox: Record<string, unknown> = {
    AbortController,
    Response,
    URL,
    atob,
    caches,
    clearTimeout,
    clients,
    console,
    fetch: networkFetch,
    location,
    navigator: { onLine: options.onLine ?? true },
    setTimeout,
    skipWaiting: async () => {
      state.skipped = true;
    },
    addEventListener: (type: string, listener: (event: unknown) => void) => {
      listeners[type] = listener;
    },
  };
  sandbox.self = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(SW_SOURCE, sandbox);

  return {
    cacheStore: openCaches,
    caches,
    listeners,
    networkFetch,
    postedMessages,
    state,
  };
}

async function runLifecycle(worker: Worker, type: "install" | "activate") {
  const waits: Promise<unknown>[] = [];
  worker.listeners[type]({
    waitUntil: (promise: Promise<unknown>) => waits.push(Promise.resolve(promise)),
  });
  await Promise.all(waits);
}

async function sendMessage(worker: Worker, data: unknown) {
  const waits: Promise<unknown>[] = [];
  worker.listeners.message?.({
    data,
    waitUntil: (promise: Promise<unknown>) => waits.push(Promise.resolve(promise)),
  });
  await Promise.all(waits);
}

function fetchThroughWorker(worker: Worker, request: ReturnType<typeof fakeRequest>) {
  let response: Promise<Response> | undefined;
  worker.listeners.fetch?.({
    request,
    respondWith: (promise: Promise<Response>) => {
      response = Promise.resolve(promise);
    },
  });
  return response;
}

function cacheEntries(worker: Worker, name: string): string[] {
  const cache = worker.cacheStore.get(name);
  return cache ? [...cache.entries.keys()].sort() : [];
}

function allCacheNames(worker: Worker): string[] {
  return [...worker.cacheStore.keys()].sort();
}

function jsonResponse(data: unknown, init: ResponseInit = {}): Response {
  return new Response(JSON.stringify(data), {
    status: init.status ?? 200,
    headers: {
      "Content-Type": "application/json",
      ...(init.headers || {}),
    },
  });
}

function authHeaders(token = TOKEN_A): Record<string, string> {
  return { Authorization: `Bearer ${token}` };
}

afterEach(() => {
  vi.useRealTimers();
});

describe("install and activate", () => {
  it("precaches the offline shell, manifest and icons", async () => {
    const worker = createWorker();
    await runLifecycle(worker, "install");

    expect(cacheEntries(worker, SHELL_CACHE)).toEqual(
      [
        `${ORIGIN}/offline.html`,
        `${ORIGIN}/manifest.webmanifest`,
        `${ORIGIN}/icons/icon.svg`,
        `${ORIGIN}/icons/icon-192.png`,
        `${ORIGIN}/icons/icon-512.png`,
        `${ORIGIN}/icons/icon-maskable-512.png`,
        `${ORIGIN}/icons/apple-touch-icon.png`,
      ].sort(),
    );
    expect(worker.state.skipped).toBe(true);
    expect(worker.networkFetch).toHaveBeenCalledTimes(7);
  });

  it("removes stale caches while keeping the active scope data", async () => {
    const worker = createWorker();
    await sendMessage(worker, { type: "SET_OFFLINE_SCOPE", scope: SCOPE_A });
    const dataCacheName = `business-os-data-v1:${encodeURIComponent(SCOPE_A)}`;
    await (
      await worker.caches.open(dataCacheName)
    ).put(`${API}/products`, jsonResponse({ success: true, data: [] }));
    await worker.caches.open(SHELL_CACHE);
    await worker.caches.open(STATIC_CACHE);
    await worker.caches.open("business-os-shell-v0");
    await worker.caches.open("business-os-data-v0:old");

    await runLifecycle(worker, "activate");

    expect(allCacheNames(worker)).toEqual([META_CACHE, SHELL_CACHE, STATIC_CACHE, dataCacheName].sort());
    expect(worker.state.claimed).toBe(true);
  });
});

describe("API GET caching", () => {
  it("caches allowlisted data per scope and falls back offline", async () => {
    const worker = createWorker();
    const url = `${API}/products`;
    const request = fakeRequest(url, { headers: authHeaders() });
    worker.networkFetch.mockResolvedValueOnce(jsonResponse({ success: true, data: [1] }));

    const live = await fetchThroughWorker(worker, request);
    expect(live?.status).toBe(200);
    const dataCache = `business-os-data-v1:${encodeURIComponent(SCOPE_A)}`;
    expect(cacheEntries(worker, dataCache)).toEqual([url]);

    worker.networkFetch.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const cached = await fetchThroughWorker(worker, fakeRequest(url, { headers: authHeaders() }));

    expect(cached?.status).toBe(200);
    expect(await cached!.json()).toEqual({ success: true, data: [1] });
    expect(worker.postedMessages).toContainEqual({
      type: "OFFLINE_CACHE_FALLBACK",
      url,
    });
  });

  it("matches allowlisted paths with trailing slashes and query strings", async () => {
    const worker = createWorker();
    const url = `${API}/sales/?status=paid`;
    worker.networkFetch.mockResolvedValueOnce(jsonResponse({ success: true, data: [] }));

    await fetchThroughWorker(worker, fakeRequest(url, { headers: authHeaders() }));

    expect(
      cacheEntries(worker, `business-os-data-v1:${encodeURIComponent(SCOPE_A)}`),
    ).toEqual([url]);
  });

  it("does not cache no-store or non-2xx responses", async () => {
    const worker = createWorker();
    const request = () => fakeRequest(`${API}/products`, { headers: authHeaders() });

    worker.networkFetch.mockResolvedValueOnce(
      jsonResponse({ success: true, data: [] }, { headers: { "Cache-Control": "No-Store" } }),
    );
    await fetchThroughWorker(worker, request());

    worker.networkFetch.mockResolvedValueOnce(jsonResponse({ error: "boom" }, { status: 500 }));
    await fetchThroughWorker(worker, request());

    const dataCache = `business-os-data-v1:${encodeURIComponent(SCOPE_A)}`;
    expect(cacheEntries(worker, dataCache)).toEqual([]);
  });

  it("leaves non-allowlisted GETs uncached and without offline fallback", async () => {
    const worker = createWorker();
    const url = `${API}/audit`;
    worker.networkFetch.mockResolvedValueOnce(jsonResponse({ success: true, data: [] }));
    const live = await fetchThroughWorker(
      worker,
      fakeRequest(url, { headers: authHeaders() }),
    );
    expect(live?.status).toBe(200);
    expect(allCacheNames(worker).filter((name) => name.startsWith("business-os-data-"))).toEqual([]);

    worker.networkFetch.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    await expect(
      fetchThroughWorker(worker, fakeRequest(url, { headers: authHeaders() })),
    ).rejects.toThrow("Failed to fetch");
  });

  it("returns a 503 message when no cached data is available", async () => {
    const worker = createWorker();
    worker.networkFetch.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const response = await fetchThroughWorker(
      worker,
      fakeRequest(`${API}/products`, { headers: authHeaders() }),
    );

    expect(response?.status).toBe(503);
    expect(await response!.json()).toEqual({
      success: false,
      error:
        "Offline: no saved data is available for this screen. Reconnect and try again.",
    });
  });

  it("falls back after the data timeout", async () => {
    vi.useFakeTimers();
    const worker = createWorker();
    const url = `${API}/products`;
    worker.networkFetch.mockResolvedValueOnce(jsonResponse({ success: true, data: ["saved"] }));
    await fetchThroughWorker(worker, fakeRequest(url, { headers: authHeaders() }));

    worker.networkFetch.mockImplementationOnce(
      (_input, init) =>
        new Promise<Response>((_resolve, reject) => {
          init?.signal?.addEventListener("abort", () => {
            reject(new DOMException("Aborted", "AbortError"));
          });
        }),
    );
    const pending = fetchThroughWorker(
      worker,
      fakeRequest(url, { headers: authHeaders() }),
    );
    for (let i = 0; i < 20; i += 1) await Promise.resolve();
    expect(worker.networkFetch).toHaveBeenCalledTimes(2);

    await vi.advanceTimersByTimeAsync(3000);
    const response = await pending;
    expect(response?.status).toBe(200);
    expect(await response!.json()).toEqual({ success: true, data: ["saved"] });
  });
});

describe("offline writes", () => {
  it("rejects non-GET API requests immediately while offline", async () => {
    const worker = createWorker({ onLine: false });
    const response = await fetchThroughWorker(
      worker,
      fakeRequest(`${API}/products`, {
        method: "POST",
        headers: authHeaders(),
      }),
    );

    expect(response?.status).toBe(503);
    expect(response?.headers.get("Content-Type")).toBe("application/json");
    expect(response?.headers.get("Cache-Control")).toBe("no-store");
    expect(await response!.json()).toEqual({
      success: false,
      error: OFFLINE_MESSAGE,
    });
    expect(worker.networkFetch).not.toHaveBeenCalled();
  });

  it("rejects a write when the network request fails", async () => {
    const worker = createWorker();
    worker.networkFetch.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const response = await fetchThroughWorker(
      worker,
      fakeRequest(`${API}/sales`, {
        method: "POST",
        headers: authHeaders(),
      }),
    );

    expect(response?.status).toBe(503);
    expect((await response!.json()).error).toBe(OFFLINE_MESSAGE);
  });

  it("passes writes through while online", async () => {
    const worker = createWorker();
    worker.networkFetch.mockResolvedValueOnce(jsonResponse({ success: true }, { status: 201 }));
    const response = await fetchThroughWorker(
      worker,
      fakeRequest(`${API}/sales`, {
        method: "POST",
        headers: authHeaders(),
      }),
    );

    expect(response?.status).toBe(201);
    expect(worker.networkFetch).toHaveBeenCalledTimes(1);
  });
});

describe("cache scoping", () => {
  it("clears old data when the signed-in scope changes", async () => {
    const worker = createWorker();
    await sendMessage(worker, { type: "SET_OFFLINE_SCOPE", scope: SCOPE_A });
    const cacheA = `business-os-data-v1:${encodeURIComponent(SCOPE_A)}`;
    await (
      await worker.caches.open(cacheA)
    ).put(`${API}/products`, jsonResponse({ success: true, data: ["a"] }));

    await sendMessage(worker, { type: "SET_OFFLINE_SCOPE", scope: SCOPE_B });

    expect(cacheEntries(worker, cacheA)).toEqual([]);
    const meta = await (
      await worker.caches.open(META_CACHE)
    ).match(META_URL);
    expect(await meta?.text()).toBe(SCOPE_B);
  });

  it("clears cached data and the stored scope on logout", async () => {
    const worker = createWorker();
    await sendMessage(worker, { type: "SET_OFFLINE_SCOPE", scope: SCOPE_A });
    const cacheA = `business-os-data-v1:${encodeURIComponent(SCOPE_A)}`;
    await (
      await worker.caches.open(cacheA)
    ).put(`${API}/products`, jsonResponse({ success: true, data: ["a"] }));

    await sendMessage(worker, { type: "CLEAR_OFFLINE_SCOPE" });

    expect(allCacheNames(worker).filter((name) => name.startsWith("business-os-data-"))).toEqual([]);
    const meta = await (
      await worker.caches.open(META_CACHE)
    ).match(META_URL);
    expect(meta).toBeUndefined();
  });

  it("uses the token claims to switch scopes and persist scope across restarts", async () => {
    const cacheStore = new Map<string, FakeCache>();
    const firstWorker = createWorker({ cacheStore });
    const url = `${API}/customers`;
    firstWorker.networkFetch.mockResolvedValueOnce(jsonResponse({ success: true, data: ["a"] }));
    await fetchThroughWorker(
      firstWorker,
      fakeRequest(url, { headers: authHeaders(TOKEN_A) }),
    );

    const restartedWorker = createWorker({ cacheStore });
    restartedWorker.networkFetch.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const cached = await fetchThroughWorker(
      restartedWorker,
      fakeRequest(url, { headers: authHeaders(TOKEN_A) }),
    );
    expect(await cached!.json()).toEqual({ success: true, data: ["a"] });

    restartedWorker.networkFetch.mockResolvedValueOnce(jsonResponse({ success: true, data: ["b"] }));
    await fetchThroughWorker(
      restartedWorker,
      fakeRequest(url, { headers: authHeaders(TOKEN_B) }),
    );
    expect(
      cacheEntries(
        restartedWorker,
        `business-os-data-v1:${encodeURIComponent(SCOPE_A)}`,
      ),
    ).toEqual([]);
    expect(
      cacheEntries(
        restartedWorker,
        `business-os-data-v1:${encodeURIComponent(SCOPE_B)}`,
      ),
    ).toEqual([url]);
  });

  it("clears scoped data after a 401 response", async () => {
    const worker = createWorker();
    const url = `${API}/products`;
    worker.networkFetch.mockResolvedValueOnce(jsonResponse({ success: true, data: [] }));
    await fetchThroughWorker(worker, fakeRequest(url, { headers: authHeaders() }));
    expect(
      cacheEntries(worker, `business-os-data-v1:${encodeURIComponent(SCOPE_A)}`),
    ).toEqual([url]);

    worker.networkFetch.mockResolvedValueOnce(new Response("unauthorized", { status: 401 }));
    await fetchThroughWorker(worker, fakeRequest(url, { headers: authHeaders() }));

    expect(allCacheNames(worker).filter((name) => name.startsWith("business-os-data-"))).toEqual([]);
    const meta = await (
      await worker.caches.open(META_CACHE)
    ).match(META_URL);
    expect(meta).toBeUndefined();
  });
});

describe("static assets and navigations", () => {
  it("serves static assets cache-first", async () => {
    const worker = createWorker();
    const url = `${ORIGIN}/_next/static/chunks/app.js`;
    const request = fakeRequest(url, { destination: "script" });
    worker.networkFetch.mockResolvedValueOnce(
      new Response("console.log(1)", {
        headers: { "Content-Type": "application/javascript" },
      }),
    );

    const first = await fetchThroughWorker(worker, request);
    expect(await first!.text()).toBe("console.log(1)");
    expect(cacheEntries(worker, STATIC_CACHE)).toEqual([url]);

    worker.networkFetch.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const second = await fetchThroughWorker(worker, request);
    expect(await second!.text()).toBe("console.log(1)");
  });

  it("caches navigations and falls back to the cached page offline", async () => {
    const worker = createWorker();
    const url = `${ORIGIN}/dashboard`;
    const request = fakeRequest(url, { mode: "navigate", destination: "document" });
    worker.networkFetch.mockResolvedValueOnce(
      new Response("<html>Dashboard</html>", {
        headers: { "Content-Type": "text/html" },
      }),
    );
    await fetchThroughWorker(worker, request);

    worker.networkFetch.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const cached = await fetchThroughWorker(
      worker,
      fakeRequest(url, { mode: "navigate", destination: "document" }),
    );
    expect(await cached!.text()).toBe("<html>Dashboard</html>");
  });

  it("falls back to offline.html for an uncached navigation", async () => {
    const offlineHtml = readFileSync(
      fileURLToPath(new URL("../public/offline.html", import.meta.url)),
      "utf8",
    );
    const worker = createWorker({
      fetchImpl: async (input) => {
        const url = requestUrl(input as CacheRequest);
        return new Response(url.endsWith("/offline.html") ? offlineHtml : "asset", {
          status: 200,
          headers: { "Content-Type": "text/html" },
        });
      },
    });
    await runLifecycle(worker, "install");
    worker.networkFetch.mockRejectedValueOnce(new TypeError("Failed to fetch"));

    const response = await fetchThroughWorker(
      worker,
      fakeRequest(`${ORIGIN}/dashboard/never-visited`, {
        mode: "navigate",
        destination: "document",
      }),
    );

    expect(response?.status).toBe(200);
    expect(await response!.text()).toContain("You are offline");
  });

  it("caches RSC responses and falls back without the cache-busting _rsc param", async () => {
    const worker = createWorker();
    const onlineUrl = `${ORIGIN}/dashboard?_rsc=first`;
    worker.networkFetch.mockResolvedValueOnce(
      new Response("rsc-payload", {
        headers: { "Content-Type": "text/x-component" },
      }),
    );
    await fetchThroughWorker(
      worker,
      fakeRequest(onlineUrl, {
        headers: { RSC: "1" },
      }),
    );

    worker.networkFetch.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const cached = await fetchThroughWorker(
      worker,
      fakeRequest(`${ORIGIN}/dashboard?_rsc=second`, {
        headers: { RSC: "1" },
      }),
    );

    expect(await cached!.text()).toBe("rsc-payload");
    expect(worker.postedMessages).toContainEqual({
      type: "OFFLINE_CACHE_FALLBACK",
      url: `${ORIGIN}/dashboard?_rsc=second`,
    });
  });
});
