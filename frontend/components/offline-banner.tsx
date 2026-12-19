"use client";

import { WifiOff } from "lucide-react";
import { useOfflineStatus } from "@/hooks/useOfflineStatus";
import { OFFLINE_READ_ONLY_MESSAGE } from "@/lib/offline";

/** Shows the read-only offline policy and cached-data notice while it applies. */
export function OfflineBanner() {
  const { online, usingCachedData } = useOfflineStatus();
  if (online && !usingCachedData) return null;

  const message = !online
    ? usingCachedData
      ? `${OFFLINE_READ_ONLY_MESSAGE} Showing saved data.`
      : OFFLINE_READ_ONLY_MESSAGE
    : "Showing saved data from your last connection. Fresh data will load when the network responds.";

  return (
    <div
      role="status"
      aria-live="polite"
      className="flex items-center justify-center gap-2 border-b border-warning/30 bg-warning-soft px-4 py-2 text-center text-xs font-medium text-warning-strong"
    >
      <WifiOff size={15} aria-hidden className="shrink-0" />
      <span>{message}</span>
    </div>
  );
}
