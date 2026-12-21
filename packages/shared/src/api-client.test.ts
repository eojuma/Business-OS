import { describe, expect, it, vi } from "vitest";
import { z } from "zod";
import {
  ApiError,
  NETWORK_ERROR_MESSAGE,
  createApiClient,
  isAuthRequest,
  normalizeBaseUrl,
  shouldRedirectOnUnauthorized,
} from "./api-client";

function jsonResponse(payload: unknown, status = 200): Response {
  return new Response(JSON.stringify(payload), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const ok = (data: unknown) => ({ success: true, data });
const fail = (error: string, code?: string) => ({
  success: false,
  error,
  ...(code ? { code } : {}),
});

describe("api client URL and auth route helpers", () => {
  it("normalizes trailing slashes and missing protocol", () => {
    expect(normalizeBaseUrl("http://localhost:8080/api/v1/")).toBe(
      "http://localhost:8080/api/v1",
    );
    expect(normalizeBaseUrl("localhost:8080/api/v1")).toBe("http://localhost:8080/api/v1");
    expect(() => normalizeBaseUrl("  ")).toThrow("API base URL is not configured.");
  });

  it("matches auth routes by pathname only", () => {
    expect(isAuthRequest("http://localhost:8080/api/v1/auth/login")).toBe(true);
    expect(isAuthRequest("/auth/login/")).toBe(true);
    expect(isAuthRequest("/auth/google")).toBe(true);
    expect(isAuthRequest("/auth/me")).toBe(false);
    expect(isAuthRequest("/auth/google/unlink")).toBe(false);
    expect(isAuthRequest("/products?next=/auth/login")).toBe(false);
    expect(isAuthRequest(undefined)).toBe(false);
  });

  it("only redirects protected requests on 401", () => {
    expect(shouldRedirectOnUnauthorized(401, "/auth/me")).toBe(true);
    expect(shouldRedirectOnUnauthorized(401, "/auth/login")).toBe(false);
    expect(shouldRedirectOnUnauthorized(403, "/auth/me")).toBe(false);
    expect(shouldRedirectOnUnauthorized(undefined, "/auth/me")).toBe(false);
  });
});

describe("createApiClient", () => {
  it("sends bearer token, JSON body and parses schema from the envelope", async () => {
    const fetchImpl = vi.fn().mockResolvedValue(
      jsonResponse(ok({ id: "p-1", name: "Cement" })),
    );
    const client = createApiClient({
      baseUrl: "http://localhost:8080/api/v1/",
      getToken: async () => "jwt-token",
      fetchImpl,
    });

    const schema = z.object({ id: z.string(), name: z.string() });
    const result = await client.post("/products", { name: "Cement" }, { schema });

    expect(result).toEqual({ id: "p-1", name: "Cement" });
    expect(fetchImpl).toHaveBeenCalledTimes(1);
    const [url, init] = fetchImpl.mock.calls[0];
    expect(url).toBe("http://localhost:8080/api/v1/products");
    expect(init.method).toBe("POST");
    expect(init.headers.Authorization).toBe("Bearer jwt-token");
    expect(init.headers["Content-Type"]).toBe("application/json");
    expect(JSON.parse(init.body)).toEqual({ name: "Cement" });
  });

  it("omits auth header when requested or no token exists", async () => {
    const fetchImpl = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse(ok({ token: "x" })))
      .mockResolvedValueOnce(jsonResponse(ok([])));
    const client = createApiClient({
      baseUrl: "http://localhost:8080/api/v1",
      getToken: () => null,
      fetchImpl,
    });

    await client.post("/auth/login", {}, { auth: false });
    await client.get("/products");

    expect(fetchImpl.mock.calls[0][1].headers.Authorization).toBeUndefined();
    expect(fetchImpl.mock.calls[1][1].headers.Authorization).toBeUndefined();
  });

  it("surfaces server error messages and codes", async () => {
    const fetchImpl = vi
      .fn()
      .mockResolvedValue(jsonResponse(fail("Email not verified", "email_not_verified"), 403));
    const onUnauthorized = vi.fn();
    const client = createApiClient({
      baseUrl: "http://localhost:8080/api/v1",
      onUnauthorized,
      fetchImpl,
    });

    const error = await client.post("/auth/login", {}).catch((err: unknown) => err);
    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).message).toBe("Email not verified");
    expect((error as ApiError).status).toBe(403);
    expect((error as ApiError).code).toBe("email_not_verified");
    expect(onUnauthorized).not.toHaveBeenCalled();
  });

  it("triggers unauthorized callback for protected 401 but not login 401", async () => {
    const fetchImpl = vi
      .fn()
      .mockResolvedValueOnce(jsonResponse(fail("Invalid credentials"), 401))
      .mockResolvedValueOnce(jsonResponse(fail("session expired"), 401))
      .mockResolvedValueOnce(jsonResponse(fail("expired"), 401));
    const onUnauthorized = vi.fn();
    const client = createApiClient({
      baseUrl: "http://localhost:8080/api/v1",
      onUnauthorized,
      fetchImpl,
    });

    await expect(client.post("/auth/login", {})).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).not.toHaveBeenCalled();

    await expect(client.get("/auth/me")).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).toHaveBeenCalledTimes(1);

    await expect(
      client.get("/products", { skipUnauthorizedHandler: true }),
    ).rejects.toBeInstanceOf(ApiError);
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
  });

  it("maps fetch failures to a network ApiError and propagates aborts", async () => {
    const fetchImpl = vi.fn().mockRejectedValue(new Error("offline"));
    const client = createApiClient({
      baseUrl: "http://localhost:8080/api/v1",
      fetchImpl,
    });

    const error = await client.get("/products").catch((err: unknown) => err);
    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).isNetwork).toBe(true);
    expect((error as Error).message).toBe(NETWORK_ERROR_MESSAGE);

    const abortError = new DOMException("Aborted", "AbortError");
    const abortingClient = createApiClient({
      baseUrl: "http://localhost:8080/api/v1",
      fetchImpl: vi.fn().mockRejectedValue(abortError),
    });
    await expect(abortingClient.get("/products")).rejects.toBe(abortError);
  });

  it("rejects malformed envelopes, schemas and server failures", async () => {
    const fetchImpl = vi
      .fn()
      .mockResolvedValueOnce(new Response("not json", { status: 200 }))
      .mockResolvedValueOnce(jsonResponse({ success: true, data: { wrong: true } }))
      .mockResolvedValueOnce(new Response("nope", { status: 503 }));
    const client = createApiClient({
      baseUrl: "http://localhost:8080/api/v1",
      fetchImpl,
    });

    await expect(client.get("/products")).rejects.toMatchObject({
      message: "Server returned an unexpected response.",
    });
    await expect(
      client.get("/products", { schema: z.object({ id: z.string() }) }),
    ).rejects.toMatchObject({ message: "Server returned an unexpected response." });
    const serverError = await client.get("/products").catch((err: unknown) => err);
    expect(serverError).toBeInstanceOf(ApiError);
    expect((serverError as ApiError).status).toBe(503);
    expect((serverError as Error).message).toBe("Request failed (503).");
  });
});
