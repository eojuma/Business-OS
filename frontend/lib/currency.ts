export const CURRENCIES = [
  { code: "USD", name: "US Dollar" },
  { code: "EUR", name: "Euro" },
  { code: "GBP", name: "British Pound" },
  { code: "JPY", name: "Japanese Yen" },
  { code: "CAD", name: "Canadian Dollar" },
  { code: "AUD", name: "Australian Dollar" },
  { code: "CHF", name: "Swiss Franc" },
  { code: "CNY", name: "Chinese Yuan" },
  { code: "INR", name: "Indian Rupee" },
  { code: "BRL", name: "Brazilian Real" },
  { code: "KRW", name: "South Korean Won" },
  { code: "MXN", name: "Mexican Peso" },
  { code: "SGD", name: "Singapore Dollar" },
  { code: "HKD", name: "Hong Kong Dollar" },
  { code: "NZD", name: "New Zealand Dollar" },
  { code: "SEK", name: "Swedish Krona" },
  { code: "NOK", name: "Norwegian Krone" },
  { code: "DKK", name: "Danish Krone" },
  { code: "PLN", name: "Polish Zloty" },
  { code: "CZK", name: "Czech Koruna" },
  { code: "HUF", name: "Hungarian Forint" },
  { code: "RON", name: "Romanian Leu" },
  { code: "TRY", name: "Turkish Lira" },
  { code: "ZAR", name: "South African Rand" },
  { code: "ILS", name: "Israeli New Shekel" },
  { code: "ISK", name: "Icelandic Krona" },
  { code: "IDR", name: "Indonesian Rupiah" },
  { code: "MYR", name: "Malaysian Ringgit" },
  { code: "PHP", name: "Philippine Peso" },
  { code: "THB", name: "Thai Baht" },
] as const;

export type CurrencyCode = (typeof CURRENCIES)[number]["code"];

export type Currency = (typeof CURRENCIES)[number];

export type CurrencyPair = {
  from: CurrencyCode;
  to: CurrencyCode;
};

export const DEFAULT_CURRENCY_PAIR: CurrencyPair = {
  from: "USD",
  to: "EUR",
};

export const RATE_CACHE_TTL_MS = 15 * 60 * 1000;

const RATE_CACHE_STORAGE_KEY = "currency-converter:rate-cache:v1";
const LAST_PAIR_STORAGE_KEY = "currency-converter:last-pair:v1";

export const FRANKFURTER_API_URL = "https://api.frankfurter.dev/v1/latest";

const CURRENCY_CODES = new Set<string>(CURRENCIES.map((currency) => currency.code));

export type CachedRate = {
  rate: number;
  fetchedAt: number;
  date?: string;
};

export type ExchangeRate = {
  from: CurrencyCode;
  to: CurrencyCode;
  rate: number;
  date?: string;
  fetchedAt: number;
  cached: boolean;
};

export type FetchExchangeRateOptions = {
  signal?: AbortSignal;
  now?: () => number;
  fetchImpl?: typeof fetch;
};

export type AmountValidation = {
  value: number | null;
  error: string;
};

export class CurrencyApiError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "CurrencyApiError";
  }
}

const memoryCache = new Map<string, CachedRate>();

/** Returns true when a code is in the supported currency list. */
export function isSupportedCurrency(code: string): code is CurrencyCode {
  return CURRENCY_CODES.has(code);
}

/** Number of decimal places used when converting to a currency. */
export function currencyDecimals(code: string): 2 | 4 {
  return code === "JPY" || code === "KRW" ? 4 : 2;
}

/** Validates a user-entered amount and returns a clear inline error. */
export function validateAmount(raw: string): AmountValidation {
  const trimmed = raw.trim();
  if (trimmed === "") {
    return { value: null, error: "" };
  }
  if (/^-(?:\d+(?:\.\d*)?|\.\d+)$/.test(trimmed)) {
    return { value: null, error: "Amount cannot be negative." };
  }
  if (!/^(\d+(\.\d*)?|\.\d+)$/.test(trimmed)) {
    return { value: null, error: "Enter a valid amount." };
  }
  const value = Number(trimmed);
  if (!Number.isFinite(value)) {
    return { value: null, error: "Enter a valid amount." };
  }
  return { value, error: "" };
}

/** Converts an amount and rounds to the target currency's precision. */
export function convertAmount(amount: number, rate: number, target: string): number {
  const decimals = currencyDecimals(target);
  return Number((amount * rate).toFixed(decimals));
}

/** Formats a converted amount with grouping and the target's precision. */
export function formatAmount(amount: number, currency: string): string {
  const decimals = currencyDecimals(currency);
  return new Intl.NumberFormat("en-US", {
    minimumFractionDigits: decimals,
    maximumFractionDigits: decimals,
  }).format(amount);
}

/** Formats the applied exchange rate line, e.g. `1 USD = 0.92 EUR`. */
export function formatRate(rate: number, from: string, to: string): string {
  if (!Number.isFinite(rate) || rate <= 0) return `1 ${from} = — ${to}`;
  const formatted = new Intl.NumberFormat("en-US", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 4,
  }).format(rate);
  return `1 ${from} = ${formatted} ${to}`;
}

/** Stable cache key for a directed currency pair. */
export function rateCacheKey(from: string, to: string): string {
  return `${from.toUpperCase()}:${to.toUpperCase()}`;
}

function isCachedRate(value: unknown): value is CachedRate {
  if (!value || typeof value !== "object" || Array.isArray(value)) return false;
  const candidate = value as Record<string, unknown>;
  return (
    typeof candidate.rate === "number" &&
    Number.isFinite(candidate.rate) &&
    candidate.rate > 0 &&
    typeof candidate.fetchedAt === "number" &&
    Number.isFinite(candidate.fetchedAt) &&
    (candidate.date === undefined || typeof candidate.date === "string")
  );
}

function isFresh(entry: CachedRate, now: number): boolean {
  const age = now - entry.fetchedAt;
  return age >= 0 && age < RATE_CACHE_TTL_MS;
}

function browserStorage(): Storage | null {
  if (typeof window === "undefined") return null;
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

function readStoredCache(): Record<string, CachedRate> {
  const storage = browserStorage();
  if (!storage) return {};
  try {
    const raw = storage.getItem(RATE_CACHE_STORAGE_KEY);
    if (!raw) return {};
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return {};
    const entries: Record<string, CachedRate> = {};
    for (const [key, value] of Object.entries(parsed as Record<string, unknown>)) {
      if (isCachedRate(value)) entries[key] = value;
    }
    return entries;
  } catch {
    return {};
  }
}

function writeStoredCache(entries: Record<string, CachedRate>): void {
  const storage = browserStorage();
  if (!storage) return;
  try {
    storage.setItem(RATE_CACHE_STORAGE_KEY, JSON.stringify(entries));
  } catch {
    // Storage can be unavailable or full; memory cache still works.
  }
}

/** Reads a fresh cached rate, falling back to localStorage across reloads. */
export function readCachedRate(
  from: string,
  to: string,
  now = Date.now(),
): CachedRate | null {
  const key = rateCacheKey(from, to);
  const inMemory = memoryCache.get(key);
  if (inMemory) {
    if (isFresh(inMemory, now)) return inMemory;
    memoryCache.delete(key);
  }

  const stored = readStoredCache();
  const persisted = stored[key];
  if (!persisted) return null;
  if (!isFresh(persisted, now)) {
    delete stored[key];
    writeStoredCache(stored);
    return null;
  }
  memoryCache.set(key, persisted);
  return persisted;
}

function writeCachedRate(from: string, to: string, entry: CachedRate): void {
  const key = rateCacheKey(from, to);
  memoryCache.set(key, entry);
  const stored = readStoredCache();
  for (const [existingKey, existing] of Object.entries(stored)) {
    if (!isFresh(existing, entry.fetchedAt)) delete stored[existingKey];
  }
  stored[key] = entry;
  writeStoredCache(stored);
}

/** Clears in-memory and persisted rate caches. */
export function clearRateCache(): void {
  memoryCache.clear();
  const storage = browserStorage();
  if (!storage) return;
  try {
    storage.removeItem(RATE_CACHE_STORAGE_KEY);
  } catch {
    // Ignore unavailable storage.
  }
}

function isAbortError(error: unknown): boolean {
  return (
    typeof error === "object" &&
    error !== null &&
    "name" in error &&
    (error as { name?: unknown }).name === "AbortError"
  );
}

/**
 * Fetches a single exchange rate from Frankfurter, using a fresh cached rate
 * for 15 minutes when available. Frankfurter uses ECB reference rates.
 */
export async function fetchExchangeRate(
  from: CurrencyCode,
  to: CurrencyCode,
  options: FetchExchangeRateOptions = {},
): Promise<ExchangeRate> {
  if (!isSupportedCurrency(from) || !isSupportedCurrency(to)) {
    throw new CurrencyApiError("Unsupported currency.");
  }

  const checkTime = options.now ? options.now() : Date.now();
  if (from === to) {
    return {
      from,
      to,
      rate: 1,
      fetchedAt: checkTime,
      cached: false,
    };
  }

  const cached = readCachedRate(from, to, checkTime);
  if (cached) {
    return {
      from,
      to,
      rate: cached.rate,
      date: cached.date,
      fetchedAt: cached.fetchedAt,
      cached: true,
    };
  }

  const url = new URL(FRANKFURTER_API_URL);
  url.searchParams.set("base", from);
  url.searchParams.set("symbols", to);

  const fetchImpl = options.fetchImpl ?? fetch;
  let response: Response;
  try {
    response = await fetchImpl(url.toString(), {
      signal: options.signal,
      headers: { Accept: "application/json" },
    });
  } catch (error) {
    if (isAbortError(error) || options.signal?.aborted) throw error;
    throw new CurrencyApiError(
      "Could not fetch exchange rates. Check your connection and try again.",
    );
  }

  if (!response.ok) {
    throw new CurrencyApiError("Could not fetch exchange rates. Please try again.");
  }

  let payload: unknown;
  try {
    payload = await response.json();
  } catch {
    throw new CurrencyApiError("Exchange rate service returned an invalid response.");
  }

  if (!payload || typeof payload !== "object" || Array.isArray(payload)) {
    throw new CurrencyApiError("Exchange rate service returned an invalid response.");
  }

  const data = payload as { date?: unknown; rates?: unknown };
  const rates =
    data.rates && typeof data.rates === "object" && !Array.isArray(data.rates)
      ? (data.rates as Record<string, unknown>)
      : null;
  const rate = rates ? Number(rates[to]) : Number.NaN;
  if (!Number.isFinite(rate) || rate <= 0) {
    throw new CurrencyApiError("Exchange rate unavailable for this currency pair.");
  }

  const fetchedAt = options.now ? options.now() : Date.now();
  const entry: CachedRate = {
    rate,
    fetchedAt,
    ...(typeof data.date === "string" ? { date: data.date } : {}),
  };
  writeCachedRate(from, to, entry);

  return {
    from,
    to,
    rate,
    date: entry.date,
    fetchedAt,
    cached: false,
  };
}

function parseCurrencyPair(raw: string | null): CurrencyPair | null {
  if (!raw) return null;
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return null;
    const candidate = parsed as Record<string, unknown>;
    if (
      typeof candidate.from !== "string" ||
      typeof candidate.to !== "string" ||
      !isSupportedCurrency(candidate.from) ||
      !isSupportedCurrency(candidate.to)
    ) {
      return null;
    }
    return { from: candidate.from, to: candidate.to };
  } catch {
    return null;
  }
}

/** Reads the last used pair, falling back to USD -> EUR. */
export function readLastCurrencyPair(): CurrencyPair {
  const storage = browserStorage();
  if (!storage) return DEFAULT_CURRENCY_PAIR;
  try {
    return parseCurrencyPair(storage.getItem(LAST_PAIR_STORAGE_KEY)) ?? DEFAULT_CURRENCY_PAIR;
  } catch {
    return DEFAULT_CURRENCY_PAIR;
  }
}

/** Persists the last used pair; storage failures are ignored. */
export function saveLastCurrencyPair(pair: CurrencyPair): void {
  const storage = browserStorage();
  if (!storage) return;
  try {
    storage.setItem(LAST_PAIR_STORAGE_KEY, JSON.stringify(pair));
  } catch {
    // Storage can be unavailable; the current session still works.
  }
}
