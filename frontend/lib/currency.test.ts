// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  CURRENCIES,
  CurrencyApiError,
  DEFAULT_CURRENCY_PAIR,
  RATE_CACHE_TTL_MS,
  clearRateCache,
  convertAmount,
  currencyDecimals,
  fetchExchangeRate,
  formatAmount,
  formatRate,
  isSupportedCurrency,
  rateCacheKey,
  readCachedRate,
  readLastCurrencyPair,
  saveLastCurrencyPair,
  validateAmount,
} from "./currency";

const NOW = 1_700_000_000_000;

function jsonResponse(payload: unknown, ok = true, status = 200): Response {
  return {
    ok,
    status,
    json: async () => payload,
  } as Response;
}

beforeEach(() => {
  window.localStorage.clear();
  clearRateCache();
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("supported currencies", () => {
  it("includes at least 30 major currencies with unique codes", () => {
    expect(CURRENCIES.length).toBeGreaterThanOrEqual(30);
    const codes = CURRENCIES.map((currency) => currency.code);
    expect(new Set(codes).size).toBe(codes.length);

    for (const required of [
      "USD",
      "EUR",
      "GBP",
      "JPY",
      "CAD",
      "AUD",
      "INR",
      "BRL",
      "CNY",
      "KRW",
    ]) {
      expect(codes).toContain(required);
      expect(isSupportedCurrency(required)).toBe(true);
    }
    expect(isSupportedCurrency("XXX")).toBe(false);
  });

  it("uses 2 decimals except 4 for JPY and KRW", () => {
    expect(currencyDecimals("USD")).toBe(2);
    expect(currencyDecimals("EUR")).toBe(2);
    expect(currencyDecimals("JPY")).toBe(4);
    expect(currencyDecimals("KRW")).toBe(4);
  });
});

describe("amount validation and conversion", () => {
  it("accepts empty, integer, decimal, and leading-dot amounts", () => {
    expect(validateAmount("")).toEqual({ value: null, error: "" });
    expect(validateAmount("  ")).toEqual({ value: null, error: "" });
    expect(validateAmount("0")).toEqual({ value: 0, error: "" });
    expect(validateAmount("12.5")).toEqual({ value: 12.5, error: "" });
    expect(validateAmount("12.")).toEqual({ value: 12, error: "" });
    expect(validateAmount(".5")).toEqual({ value: 0.5, error: "" });
  });

  it("rejects non-numeric, negative, and malformed amounts", () => {
    expect(validateAmount("abc")).toEqual({ value: null, error: "Enter a valid amount." });
    expect(validateAmount("12abc")).toEqual({ value: null, error: "Enter a valid amount." });
    expect(validateAmount("1e3")).toEqual({ value: null, error: "Enter a valid amount." });
    expect(validateAmount("-")).toEqual({ value: null, error: "Enter a valid amount." });
    expect(validateAmount("-5")).toEqual({
      value: null,
      error: "Amount cannot be negative.",
    });
  });

  it("rounds converted amounts to 2 or 4 decimals", () => {
    expect(convertAmount(100, 0.93397, "EUR")).toBe(93.4);
    expect(formatAmount(convertAmount(100, 0.93397, "EUR"), "EUR")).toBe("93.40");
    expect(convertAmount(1, 1.23456, "JPY")).toBe(1.2346);
    expect(formatAmount(convertAmount(1, 1.23456, "JPY"), "JPY")).toBe("1.2346");
    expect(formatAmount(1234.5, "USD")).toBe("1,234.50");
  });

  it("formats the applied rate line", () => {
    expect(formatRate(0.92, "USD", "EUR")).toBe("1 USD = 0.92 EUR");
    expect(formatRate(190.1234, "GBP", "JPY")).toBe("1 GBP = 190.1234 JPY");
    expect(formatRate(Number.NaN, "USD", "EUR")).toBe("1 USD = — EUR");
  });
});

describe("exchange rate fetching and caching", () => {
  it("fetches a pair, caches it for 15 minutes, and refetches when stale", async () => {
    const fetchImpl = vi.fn().mockResolvedValue(
      jsonResponse({
        base: "USD",
        date: "2026-12-21",
        rates: { EUR: 0.92 },
      }),
    );

    const first = await fetchExchangeRate("USD", "EUR", {
      now: () => NOW,
      fetchImpl,
    });
    expect(first).toEqual({
      from: "USD",
      to: "EUR",
      rate: 0.92,
      date: "2026-12-21",
      fetchedAt: NOW,
      cached: false,
    });
    expect(fetchImpl).toHaveBeenCalledTimes(1);
    const url = new URL(String(fetchImpl.mock.calls[0][0]));
    expect(url.origin + url.pathname).toBe("https://api.frankfurter.dev/v1/latest");
    expect(url.searchParams.get("base")).toBe("USD");
    expect(url.searchParams.get("symbols")).toBe("EUR");

    const stillFresh = await fetchExchangeRate("USD", "EUR", {
      now: () => NOW + RATE_CACHE_TTL_MS - 1,
      fetchImpl,
    });
    expect(stillFresh.cached).toBe(true);
    expect(stillFresh.rate).toBe(0.92);
    expect(fetchImpl).toHaveBeenCalledTimes(1);

    const stale = await fetchExchangeRate("USD", "EUR", {
      now: () => NOW + RATE_CACHE_TTL_MS,
      fetchImpl,
    });
    expect(stale.cached).toBe(false);
    expect(fetchImpl).toHaveBeenCalledTimes(2);
  });

  it("persists cache entries in localStorage and rejects stale stored entries", async () => {
    const fetchImpl = vi.fn().mockResolvedValue(
      jsonResponse({ base: "USD", date: "2026-12-21", rates: { GBP: 0.79 } }),
    );
    await fetchExchangeRate("USD", "GBP", { now: () => NOW, fetchImpl });

    expect(rateCacheKey("usd", "gbp")).toBe("USD:GBP");
    expect(window.localStorage.getItem("currency-converter:rate-cache:v1")).toContain(
      '"USD:GBP"',
    );

    window.localStorage.setItem(
      "currency-converter:rate-cache:v1",
      JSON.stringify({
        "USD:CHF": { rate: 0.88, fetchedAt: NOW },
      }),
    );
    expect(readCachedRate("USD", "CHF", NOW + 1000)).toEqual({
      rate: 0.88,
      fetchedAt: NOW,
    });
    expect(readCachedRate("USD", "CHF", NOW + RATE_CACHE_TTL_MS)).toBeNull();
    expect(window.localStorage.getItem("currency-converter:rate-cache:v1")).not.toContain(
      "USD:CHF",
    );
  });

  it("returns a 1:1 rate without fetching for the same currency", async () => {
    const fetchImpl = vi.fn();
    const result = await fetchExchangeRate("USD", "USD", {
      now: () => NOW,
      fetchImpl,
    });
    expect(result.rate).toBe(1);
    expect(result.cached).toBe(false);
    expect(fetchImpl).not.toHaveBeenCalled();
  });

  it("reports API, network, malformed, and missing-rate failures clearly", async () => {
    const okFailure = await fetchExchangeRate("USD", "EUR", {
      now: () => NOW,
      fetchImpl: vi.fn().mockResolvedValue(jsonResponse({}, false, 503)),
    }).catch((error: unknown) => error);
    expect(okFailure).toBeInstanceOf(CurrencyApiError);
    expect((okFailure as Error).message).toBe(
      "Could not fetch exchange rates. Please try again.",
    );

    const networkFailure = await fetchExchangeRate("USD", "EUR", {
      now: () => NOW,
      fetchImpl: vi.fn().mockRejectedValue(new Error("offline")),
    }).catch((error: unknown) => error);
    expect(networkFailure).toBeInstanceOf(CurrencyApiError);
    expect((networkFailure as Error).message).toBe(
      "Could not fetch exchange rates. Check your connection and try again.",
    );

    const invalidPayload = await fetchExchangeRate("USD", "EUR", {
      now: () => NOW,
      fetchImpl: vi.fn().mockResolvedValue({ ok: true, json: async () => "nope" } as Response),
    }).catch((error: unknown) => error);
    expect((invalidPayload as Error).message).toBe(
      "Exchange rate service returned an invalid response.",
    );

    const missingRate = await fetchExchangeRate("USD", "EUR", {
      now: () => NOW,
      fetchImpl: vi.fn().mockResolvedValue(
        jsonResponse({ base: "USD", rates: { GBP: 0.79 } }),
      ),
    }).catch((error: unknown) => error);
    expect((missingRate as Error).message).toBe(
      "Exchange rate unavailable for this currency pair.",
    );
  });

  it("propagates aborted fetches", async () => {
    const abortError = new DOMException("Aborted", "AbortError");
    await expect(
      fetchExchangeRate("USD", "EUR", {
        now: () => NOW,
        fetchImpl: vi.fn().mockRejectedValue(abortError),
      }),
    ).rejects.toBe(abortError);
  });
});

describe("last used currency pair", () => {
  it("defaults to USD to EUR and ignores invalid stored values", () => {
    expect(readLastCurrencyPair()).toEqual(DEFAULT_CURRENCY_PAIR);
    window.localStorage.setItem("currency-converter:last-pair:v1", "not-json");
    expect(readLastCurrencyPair()).toEqual(DEFAULT_CURRENCY_PAIR);
    window.localStorage.setItem(
      "currency-converter:last-pair:v1",
      JSON.stringify({ from: "USD", to: "XXX" }),
    );
    expect(readLastCurrencyPair()).toEqual(DEFAULT_CURRENCY_PAIR);
  });

  it("persists and reads a valid pair", () => {
    saveLastCurrencyPair({ from: "GBP", to: "JPY" });
    expect(readLastCurrencyPair()).toEqual({ from: "GBP", to: "JPY" });
  });
});
