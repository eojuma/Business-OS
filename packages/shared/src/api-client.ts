import type { ZodTypeAny } from "zod";

export const AUTH_ROUTES = ["/auth/login", "/auth/register", "/auth/google"] as const;
export const SESSION_EXPIRED_MESSAGE = "Your session expired. Please sign in again.";
export const NETWORK_ERROR_MESSAGE =
  "Unable to reach the server. Check your connection and try again.";

export type ApiEnvelope<T> = {
  success: boolean;
  data?: T;
  error?: string;
  code?: string;
};

export class ApiError extends Error {
  status: number;
  code?: string;
  isNetwork: boolean;
  isUnauthorized: boolean;

  constructor(
    message: string,
    options: { status?: number; code?: string; isNetwork?: boolean } = {},
  ) {
    super(message);
    this.name = "ApiError";
    this.status = options.status ?? 0;
    this.code = options.code;
    this.isNetwork = options.isNetwork ?? false;
    this.isUnauthorized = this.status === 401;
  }
}

export type ApiClientOptions = {
  baseUrl: string;
  getToken?: () => Promise<string | null> | string | null;
  onUnauthorized?: () => void | Promise<void>;
  fetchImpl?: typeof fetch;
};

export type RequestOptions<T> = {
  body?: unknown;
  signal?: AbortSignal;
  schema?: ZodTypeAny;
  auth?: boolean;
  /** Suppresses the global unauthorized callback for this request. */
  skipUnauthorizedHandler?: boolean;
};

export type ApiClient = {
  baseUrl: string;
  request<T>(method: string, path: string, options?: RequestOptions<T>): Promise<T>;
  get<T>(path: string, options?: Omit<RequestOptions<T>, "body">): Promise<T>;
  post<T>(path: string, body?: unknown, options?: Omit<RequestOptions<T>, "body">): Promise<T>;
  patch<T>(path: string, body?: unknown, options?: Omit<RequestOptions<T>, "body">): Promise<T>;
  delete<T>(path: string, options?: Omit<RequestOptions<T>, "body">): Promise<T>;
};

export function normalizeBaseUrl(baseUrl: string): string {
  const trimmed = (baseUrl || "").trim();
  if (!trimmed) {
    throw new Error("API base URL is not configured.");
  }
  const withProtocol = /^https?:\/\//i.test(trimmed) ? trimmed : `http://${trimmed}`;
  return withProtocol.replace(/\/+$/, "");
}

function getPathname(url: string): string {
  try {
    return new URL(url, "http://localhost").pathname;
  } catch {
    return url.split(/[?#]/)[0];
  }
}

/**
 * True for endpoints where 401 means bad credentials or a missing token, not
 * an expired session. Matching the URL path prevents protected endpoints such
 * as `/auth/google/unlink` from being mistaken for an auth route.
 */
export function isAuthRequest(url?: string): boolean {
  if (!url) return false;
  const normalized = getPathname(url).replace(/\/+$/, "");
  return AUTH_ROUTES.some(
    (route) => normalized === route || normalized.endsWith(route),
  );
}

export function shouldRedirectOnUnauthorized(
  status: number | undefined,
  url: string | undefined,
): boolean {
  if (status !== 401) return false;
  if (isAuthRequest(url)) return false;
  return true;
}

function buildUrl(baseUrl: string, path: string, query?: Record<string, unknown>): string {
  const suffix = path.startsWith("/") ? path : `/${path}`;
  const base = `${baseUrl}${suffix}`;
  if (!query) return base;
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined || value === null || value === "") continue;
    params.set(key, String(value));
  }
  const search = params.toString();
  return search ? `${base}?${search}` : base;
}

function isAbortError(error: unknown): boolean {
  return (
    typeof error === "object" &&
    error !== null &&
    "name" in error &&
    (error as { name?: unknown }).name === "AbortError"
  );
}

export function createApiClient(options: ApiClientOptions): ApiClient {
  const baseUrl = normalizeBaseUrl(options.baseUrl);
  const fetchImpl = options.fetchImpl ?? fetch;

  async function request<T>(
    method: string,
    path: string,
    requestOptions: RequestOptions<T> & { query?: Record<string, unknown> } = {},
  ): Promise<T> {
    const url = buildUrl(baseUrl, path, requestOptions.query);
    const headers: Record<string, string> = { Accept: "application/json" };
    if (requestOptions.body !== undefined) {
      headers["Content-Type"] = "application/json";
    }
    if (requestOptions.auth !== false && options.getToken) {
      const token = await options.getToken();
      if (token) headers.Authorization = `Bearer ${token}`;
    }

    let response: Response;
    try {
      response = await fetchImpl(url, {
        method,
        headers,
        body:
          requestOptions.body !== undefined
            ? JSON.stringify(requestOptions.body)
            : undefined,
        signal: requestOptions.signal,
      });
    } catch (error) {
      if (isAbortError(error) || requestOptions.signal?.aborted) throw error;
      throw new ApiError(NETWORK_ERROR_MESSAGE, { isNetwork: true });
    }

    let payload: unknown = null;
    const text = await response.text().catch(() => "");
    if (text) {
      try {
        payload = JSON.parse(text);
      } catch {
        payload = null;
      }
    }

    const envelope =
      payload && typeof payload === "object" && !Array.isArray(payload)
        ? (payload as ApiEnvelope<unknown>)
        : null;

    if (!response.ok || envelope?.success === false) {
      const status = response.status;
      if (shouldRedirectOnUnauthorized(status, url) && !requestOptions.skipUnauthorizedHandler) {
        await options.onUnauthorized?.();
      }
      const message =
        (typeof envelope?.error === "string" && envelope.error) ||
        (status === 401 ? SESSION_EXPIRED_MESSAGE : `Request failed (${status}).`);
      throw new ApiError(message, {
        status,
        code: typeof envelope?.code === "string" ? envelope.code : undefined,
      });
    }

    if (!envelope || envelope.success !== true) {
      throw new ApiError("Server returned an unexpected response.", {
        status: response.status,
      });
    }

    const data = envelope.data;
    if (requestOptions.schema) {
      const parsed = requestOptions.schema.safeParse(data);
      if (!parsed.success) {
        throw new ApiError("Server returned an unexpected response.", {
          status: response.status,
        });
      }
      return parsed.data as T;
    }
    return data as T;
  }

  return {
    baseUrl,
    request: request as ApiClient["request"],
    get: (path, opts) => request("GET", path, opts),
    post: (path, body, opts) => request("POST", path, { ...opts, body }),
    patch: (path, body, opts) => request("PATCH", path, { ...opts, body }),
    delete: (path, opts) => request("DELETE", path, opts),
  };
}

