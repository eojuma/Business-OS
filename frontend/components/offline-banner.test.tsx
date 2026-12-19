// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { OfflineBanner } from "@/components/offline-banner";
import { OFFLINE_READ_ONLY_MESSAGE } from "@/lib/offline";

let serviceWorkerTarget: EventTarget;
let online = true;

function setOnline(value: boolean) {
  online = value;
  Object.defineProperty(window.navigator, "onLine", {
    configurable: true,
    value,
  });
}

beforeEach(() => {
  serviceWorkerTarget = new EventTarget();
  Object.defineProperty(window.navigator, "serviceWorker", {
    configurable: true,
    value: serviceWorkerTarget,
  });
  setOnline(true);
});

afterEach(() => {
  cleanup();
  Reflect.deleteProperty(window.navigator, "serviceWorker");
});

describe("OfflineBanner", () => {
  it("renders nothing while online and not using cached data", () => {
    const { container } = render(<OfflineBanner />);
    expect(container.firstChild).toBeNull();
  });

  it("shows the read-only message when offline", () => {
    setOnline(false);
    render(<OfflineBanner />);

    expect(screen.getByRole("status").textContent).toContain(
      OFFLINE_READ_ONLY_MESSAGE,
    );
  });

  it("shows the cached-data notice and clears it on network success", () => {
    render(<OfflineBanner />);

    act(() => {
      serviceWorkerTarget.dispatchEvent(
        new MessageEvent("message", {
          data: { type: "OFFLINE_CACHE_FALLBACK", url: "/api/v1/products" },
        }),
      );
    });
    expect(screen.getByRole("status").textContent).toContain(
      "Showing saved data from your last connection.",
    );

    act(() => {
      serviceWorkerTarget.dispatchEvent(
        new MessageEvent("message", {
          data: { type: "OFFLINE_NETWORK_SUCCESS" },
        }),
      );
    });
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("shows both offline policy and cached-data notice when both apply", () => {
    render(<OfflineBanner />);
    act(() => {
      serviceWorkerTarget.dispatchEvent(
        new MessageEvent("message", {
          data: { type: "OFFLINE_CACHE_FALLBACK" },
        }),
      );
      setOnline(false);
      window.dispatchEvent(new Event("offline"));
    });

    const text = screen.getByRole("status").textContent || "";
    expect(text).toContain(OFFLINE_READ_ONLY_MESSAGE);
    expect(text).toContain("Showing saved data.");
  });

  it("shows the read-only message when the browser goes offline", () => {
    render(<OfflineBanner />);
    act(() => {
      setOnline(false);
      window.dispatchEvent(new Event("offline"));
    });
    expect(screen.getByRole("status").textContent).toContain(
      OFFLINE_READ_ONLY_MESSAGE,
    );

    act(() => {
      setOnline(true);
      window.dispatchEvent(new Event("online"));
    });
    expect(screen.queryByRole("status")).toBeNull();
  });
});
