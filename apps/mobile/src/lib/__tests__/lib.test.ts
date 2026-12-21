/* eslint-disable import/first */
const mockTokenStore = new Map<string, string>();

jest.mock("expo-secure-store", () => ({
  getItemAsync: jest.fn(async (key: string) => mockTokenStore.get(key) ?? null),
  setItemAsync: jest.fn(async (key: string, value: string) => {
    mockTokenStore.set(key, value);
  }),
  deleteItemAsync: jest.fn(async (key: string) => {
    mockTokenStore.delete(key);
  }),
}));

import {
  clearSession,
  loadSession,
  resetSessionCacheForTests,
  saveSession,
  readThemePreference,
  writeThemePreference,
} from "../secure-storage";
import { DEFAULT_API_BASE_URL, getApiBaseUrl } from "../config";
import { errorMessage, isAbortError, isNetworkError, isUnauthorizedError } from "../errors";
import { firstPermittedMobilePath, visibleMobileTabs } from "../navigation";
import { createEndpoints } from "../endpoints";
import { darkColors, lightColors, themeColors } from "@/theme/tokens";
import { ApiError, type ApiClient } from "@business-os/shared";

const user = {
  id: "u1",
  business_id: "b1",
  name: "Amina",
  email: "amina@example.com",
  role: "owner",
  active: true,
};

beforeEach(() => {
  mockTokenStore.clear();
  resetSessionCacheForTests();
});

describe("config and errors", () => {
  it("uses the local API default and honors EXPO_PUBLIC_API_URL", () => {
    const original = process.env.EXPO_PUBLIC_API_URL;
    delete process.env.EXPO_PUBLIC_API_URL;
    expect(getApiBaseUrl()).toBe(DEFAULT_API_BASE_URL);
    expect(DEFAULT_API_BASE_URL).toBe("http://localhost:8080/api/v1");
    process.env.EXPO_PUBLIC_API_URL = "https://api.example.test/api/v1";
    expect(getApiBaseUrl()).toBe("https://api.example.test/api/v1");
    process.env.EXPO_PUBLIC_API_URL = original;
  });

  it("maps API, network, unauthorized and abort errors", () => {
    const network = new ApiError("offline", { isNetwork: true });
    const expired = new ApiError("expired", { status: 401 });
    const abort = new DOMException("Aborted", "AbortError");
    expect(errorMessage(network, "fallback")).toBe("offline");
    expect(errorMessage(new Error("boom"), "fallback")).toBe("boom");
    expect(errorMessage(null, "fallback")).toBe("fallback");
    expect(isNetworkError(network)).toBe(true);
    expect(isNetworkError(expired)).toBe(false);
    expect(isUnauthorizedError(expired)).toBe(true);
    expect(isAbortError(abort)).toBe(true);
    expect(isAbortError(new Error("no"))).toBe(false);
  });
});

describe("navigation permissions", () => {
  it("shows only permitted tabs for each role", () => {
    expect(visibleMobileTabs("owner").map((tab) => tab.name)).toEqual([
      "index",
      "inventory",
      "sales",
      "assistant",
      "account",
    ]);
    expect(visibleMobileTabs("cashier").map((tab) => tab.name)).toEqual([
      "inventory",
      "sales",
      "assistant",
      "account",
    ]);
    expect(visibleMobileTabs("warehouse").map((tab) => tab.name)).toEqual([
      "inventory",
      "assistant",
      "account",
    ]);
    expect(visibleMobileTabs("nobody").map((tab) => tab.name)).toEqual([]);
    expect(firstPermittedMobilePath("cashier")).toBe("/inventory");
    expect(firstPermittedMobilePath("owner")).toBe("/");
    expect(firstPermittedMobilePath("unknown")).toBe("/account");
  });
});

describe("secure storage session", () => {
  it("saves, loads and clears token and cached user", async () => {
    await saveSession("jwt", user);
    expect(mockTokenStore.get("business_os_token")).toBe("jwt");

    resetSessionCacheForTests();
    const loaded = await loadSession();
    expect(loaded).toEqual({ token: "jwt", user });

    await clearSession();
    expect(mockTokenStore.has("business_os_token")).toBe(false);
    expect(mockTokenStore.has("business_os_user")).toBe(false);
    expect(await loadSession()).toEqual({ token: null, user: null });
  });

  it("ignores a malformed cached user and persists theme preference", async () => {
    mockTokenStore.set("business_os_token", "jwt");
    mockTokenStore.set("business_os_user", "{not json");
    const loaded = await loadSession();
    expect(loaded).toEqual({ token: "jwt", user: null });

    await writeThemePreference("dark");
    expect(await readThemePreference()).toBe("dark");
  });
});

describe("theme tokens", () => {
  it("matches the web light and dark palettes", () => {
    expect(lightColors.background).toBe("rgb(247, 249, 246)");
    expect(lightColors.primary).toBe("rgb(22, 121, 76)");
    expect(darkColors.background).toBe("rgb(15, 21, 18)");
    expect(darkColors.primary).toBe("rgb(74, 222, 148)");
    expect(themeColors("light")).toBe(lightColors);
    expect(themeColors("dark")).toBe(darkColors);
  });
});

describe("endpoints", () => {
  it("routes calls through the shared API client and validates payloads", async () => {
    const post = jest.fn();
    const get = jest.fn();
    const client = {
      baseUrl: "http://localhost:8080/api/v1",
      request: jest.fn(),
      get,
      post,
      patch: jest.fn(),
      delete: jest.fn(),
    } as unknown as ApiClient;
    const api = createEndpoints(client);

    get.mockResolvedValueOnce([]);
    await api.products();
    expect(get).toHaveBeenCalledWith("/products", expect.objectContaining({ schema: expect.anything() }));

    post.mockResolvedValueOnce({ token: "x", user });
    await api.login({ email: "amina@example.com", password: "secret" });
    expect(post).toHaveBeenCalledWith(
      "/auth/login",
      { email: "amina@example.com", password: "secret" },
      expect.objectContaining({ auth: false, skipUnauthorizedHandler: true }),
    );

    post.mockResolvedValueOnce({});
    await api.previewSale({ sale_type: "cash", items: [{ product_id: "p1", quantity: 2 }] });
    expect(post).toHaveBeenCalledWith(
      "/sales/preview",
      { sale_type: "cash", items: [{ product_id: "p1", quantity: 2 }] },
      expect.objectContaining({ schema: expect.anything() }),
    );

    post.mockResolvedValueOnce({});
    await api.confirmAssistantSale({ product_id: "p1", quantity: 2 });
    expect(post).toHaveBeenCalledWith(
      "/assistant/confirm",
      { product_id: "p1", quantity: 2 },
      expect.anything(),
    );
  });
});
