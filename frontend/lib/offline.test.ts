// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  clearOfflineScope,
  offlineScopeForUser,
  offlineScopeFromToken,
  setOfflineScope,
  setOfflineScopeFromToken,
  setOfflineScopeFromUser,
} from "./offline";

function tokenWith(claims: Record<string, unknown>): string {
  const payload = Buffer.from(JSON.stringify(claims)).toString("base64url");
  return `header.${payload}.signature`;
}

function setServiceWorker(value: unknown) {
  Object.defineProperty(window.navigator, "serviceWorker", {
    configurable: true,
    value,
  });
}

afterEach(() => {
  Reflect.deleteProperty(window.navigator, "serviceWorker");
});

describe("offline scope helpers", () => {
  it("builds a scope from business and user ids", () => {
    expect(
      offlineScopeForUser({ id: "user-1", business_id: "business-1" }),
    ).toBe("business-1:user-1");
    expect(offlineScopeForUser({ id: "user-1" })).toBeNull();
    expect(offlineScopeForUser({ id: "", business_id: "business-1" })).toBeNull();
    expect(offlineScopeForUser(null)).toBeNull();
  });

  it("reads the scope from JWT claims", () => {
    expect(
      offlineScopeFromToken(
        tokenWith({ user_id: "user-1", business_id: "business-1" }),
      ),
    ).toBe("business-1:user-1");
    expect(offlineScopeFromToken(tokenWith({ user_id: "user-1" }))).toBeNull();
    expect(offlineScopeFromToken("not-a-token")).toBeNull();
    expect(offlineScopeFromToken(null)).toBeNull();
  });
});

describe("service worker scope messages", () => {
  it("posts the scope to the active controller", () => {
    const postMessage = vi.fn();
    setServiceWorker({
      controller: { postMessage },
      ready: Promise.resolve({ active: null, waiting: null, installing: null }),
    });

    setOfflineScope("business-1:user-1");
    setOfflineScopeFromToken(
      tokenWith({ user_id: "user-1", business_id: "business-1" }),
    );
    setOfflineScopeFromUser({ id: "user-1", business_id: "business-1" });

    expect(postMessage).toHaveBeenCalledTimes(3);
    expect(postMessage).toHaveBeenNthCalledWith(1, {
      type: "SET_OFFLINE_SCOPE",
      scope: "business-1:user-1",
    });
    expect(postMessage).toHaveBeenNthCalledWith(2, {
      type: "SET_OFFLINE_SCOPE",
      scope: "business-1:user-1",
    });
    expect(postMessage).toHaveBeenNthCalledWith(3, {
      type: "SET_OFFLINE_SCOPE",
      scope: "business-1:user-1",
    });
  });

  it("ignores empty scopes", () => {
    const postMessage = vi.fn();
    setServiceWorker({
      controller: { postMessage },
      ready: Promise.resolve({ active: null, waiting: null, installing: null }),
    });

    setOfflineScope(null);
    setOfflineScopeFromToken(tokenWith({ user_id: "user-1" }));
    expect(setOfflineScopeFromUser(null)).toBeNull();
    expect(postMessage).not.toHaveBeenCalled();
  });

  it("clears the scope through the controller", () => {
    const postMessage = vi.fn();
    setServiceWorker({
      controller: { postMessage },
      ready: Promise.resolve({ active: null, waiting: null, installing: null }),
    });

    clearOfflineScope();

    expect(postMessage).toHaveBeenCalledWith({ type: "CLEAR_OFFLINE_SCOPE" });
  });

  it("waits for ready and messages the active worker when not controlled", async () => {
    const postMessage = vi.fn();
    setServiceWorker({
      controller: null,
      ready: Promise.resolve({
        active: { postMessage },
        waiting: null,
        installing: null,
      }),
    });

    setOfflineScope("business-1:user-1");
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(postMessage).toHaveBeenCalledWith({
      type: "SET_OFFLINE_SCOPE",
      scope: "business-1:user-1",
    });
  });

  it("does nothing when service workers are unavailable", () => {
    expect(() => clearOfflineScope()).not.toThrow();
    expect(() => setOfflineScope("business-1:user-1")).not.toThrow();
  });
});
