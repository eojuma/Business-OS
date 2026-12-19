"use client";

import { useEffect, useState } from "react";

export type OfflineStatus = {
  online: boolean;
  usingCachedData: boolean;
};

function browserOnline(): boolean {
  if (typeof navigator === "undefined" || typeof navigator.onLine !== "boolean") {
    return true;
  }
  return navigator.onLine;
}

/** Tracks connectivity and whether the service worker served saved data. */
export function useOfflineStatus(): OfflineStatus {
  const [online, setOnline] = useState(browserOnline);
  const [usingCachedData, setUsingCachedData] = useState(false);

  useEffect(() => {
    setOnline(browserOnline());
    const handleOnline = () => setOnline(true);
    const handleOffline = () => setOnline(false);
    window.addEventListener("online", handleOnline);
    window.addEventListener("offline", handleOffline);

    const container =
      typeof navigator !== "undefined" && "serviceWorker" in navigator
        ? navigator.serviceWorker
        : null;
    const handleMessage = (event: MessageEvent) => {
      const type = (event.data as { type?: unknown } | null)?.type;
      if (type === "OFFLINE_CACHE_FALLBACK") setUsingCachedData(true);
      else if (type === "OFFLINE_NETWORK_SUCCESS") setUsingCachedData(false);
    };
    container?.addEventListener?.("message", handleMessage);

    return () => {
      window.removeEventListener("online", handleOnline);
      window.removeEventListener("offline", handleOffline);
      container?.removeEventListener?.("message", handleMessage);
    };
  }, []);

  return { online, usingCachedData };
}
