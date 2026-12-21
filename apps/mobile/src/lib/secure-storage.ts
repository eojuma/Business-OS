import * as SecureStore from "expo-secure-store";
import { userSchema, type User } from "@business-os/shared";

export const SESSION_TOKEN_KEY = "business_os_token";
export const SESSION_USER_KEY = "business_os_user";
export const THEME_PREFERENCE_KEY = "business_os_theme";

let token: string | null = null;
let user: User | null = null;
let loaded = false;

export type StoredSession = {
  token: string | null;
  user: User | null;
};

async function readItem(key: string): Promise<string | null> {
  try {
    return await SecureStore.getItemAsync(key);
  } catch {
    return null;
  }
}

async function writeItem(key: string, value: string): Promise<void> {
  try {
    await SecureStore.setItemAsync(key, value);
  } catch {
    // Secure storage may be unavailable in tests or unsupported environments.
    // The in-memory session still works for the current launch.
  }
}

async function removeItem(key: string): Promise<void> {
  try {
    await SecureStore.deleteItemAsync(key);
  } catch {
    // Ignore unavailable storage.
  }
}

function parseCachedUser(raw: string | null): User | null {
  if (!raw) return null;
  try {
    const parsed = userSchema.safeParse(JSON.parse(raw));
    return parsed.success ? parsed.data : null;
  } catch {
    return null;
  }
}

/** Loads the persisted token and cached user once per app launch. */
export async function loadSession(): Promise<StoredSession> {
  if (loaded) return { token, user };
  const [storedToken, storedUser] = await Promise.all([
    readItem(SESSION_TOKEN_KEY),
    readItem(SESSION_USER_KEY),
  ]);
  token = storedToken || null;
  user = parseCachedUser(storedUser);
  loaded = true;
  return { token, user };
}

export async function saveSession(nextToken: string, nextUser: User): Promise<void> {
  token = nextToken;
  user = nextUser;
  loaded = true;
  await Promise.all([
    writeItem(SESSION_TOKEN_KEY, nextToken),
    writeItem(SESSION_USER_KEY, JSON.stringify(nextUser)),
  ]);
}

export async function clearSession(): Promise<void> {
  token = null;
  user = null;
  loaded = true;
  await Promise.all([removeItem(SESSION_TOKEN_KEY), removeItem(SESSION_USER_KEY)]);
}

export async function readThemePreference(): Promise<string | null> {
  return readItem(THEME_PREFERENCE_KEY);
}

export async function writeThemePreference(value: string): Promise<void> {
  await writeItem(THEME_PREFERENCE_KEY, value);
}

/** Test helper: resets the in-memory cache between cases. */
export function resetSessionCacheForTests(): void {
  token = null;
  user = null;
  loaded = false;
}
