export const DEFAULT_API_BASE_URL = "http://localhost:8080/api/v1";

/**
 * Expo inlines EXPO_PUBLIC_* variables at build time. Keep this as a direct
 * property access so the value is replaced by the bundler.
 */
export function getApiBaseUrl(): string {
  const configured = process.env.EXPO_PUBLIC_API_URL;
  return (configured && configured.trim()) || DEFAULT_API_BASE_URL;
}
