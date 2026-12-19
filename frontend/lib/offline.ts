export const OFFLINE_READ_ONLY_MESSAGE =
  "Offline: changes require a connection. Reconnect and try again.";

export type OfflineScopeUser = {
  id?: string | null;
  business_id?: string | null;
};

function nonEmptyString(value: unknown): string | null {
  return typeof value === "string" && value.trim() ? value : null;
}

/** Builds the cache scope from the signed-in user's business and user ids. */
export function offlineScopeForUser(
  user: OfflineScopeUser | null | undefined,
): string | null {
  const businessId = nonEmptyString(user?.business_id);
  const userId = nonEmptyString(user?.id);
  if (!businessId || !userId) return null;
  return `${businessId}:${userId}`;
}

function decodeJwtPayload(token: string): Record<string, unknown> | null {
  const part = token.split(".")[1];
  if (!part) return null;
  try {
    const normalized = part.replace(/-/g, "+").replace(/_/g, "/");
    const padded = normalized.padEnd(Math.ceil(normalized.length / 4) * 4, "=");
    const decoded = JSON.parse(atob(padded)) as unknown;
    return decoded && typeof decoded === "object"
      ? (decoded as Record<string, unknown>)
      : null;
  } catch {
    return null;
  }
}

/** Builds the cache scope from the business_id and user_id JWT claims. */
export function offlineScopeFromToken(
  token: string | null | undefined,
): string | null {
  if (!token) return null;
  const claims = decodeJwtPayload(token);
  if (!claims) return null;
  return offlineScopeForUser({
    id: nonEmptyString(claims.user_id),
    business_id: nonEmptyString(claims.business_id),
  });
}

function postToServiceWorker(message: Record<string, unknown>): void {
  if (typeof navigator === "undefined" || !("serviceWorker" in navigator)) return;
  const container = navigator.serviceWorker;
  if (!container) return;
  if (container.controller) {
    container.controller.postMessage(message);
    return;
  }
  if (typeof container.ready?.then !== "function") return;
  void container.ready
    .then((registration) => {
      const target =
        registration.active || registration.waiting || registration.installing;
      target?.postMessage(message);
    })
    .catch(() => {
      // Registration can be unavailable (private mode, unsupported context).
    });
}

/** Tells the service worker which signed-in data scope may be cached. */
export function setOfflineScope(scope: string | null | undefined): void {
  if (!scope) return;
  postToServiceWorker({ type: "SET_OFFLINE_SCOPE", scope });
}

/** Tells the service worker to drop every cached data response for the scope. */
export function clearOfflineScope(): void {
  postToServiceWorker({ type: "CLEAR_OFFLINE_SCOPE" });
}

/** Keeps the service worker's cache scope aligned with the session token. */
export function setOfflineScopeFromToken(token: string | null | undefined): void {
  const scope = offlineScopeFromToken(token);
  if (scope) setOfflineScope(scope);
}

/** Keeps the service worker's cache scope aligned with the signed-in user. */
export function setOfflineScopeFromUser(
  user: OfflineScopeUser | null | undefined,
): string | null {
  const scope = offlineScopeForUser(user);
  if (scope) setOfflineScope(scope);
  return scope;
}
