"use client";

import { useEffect, useMemo, useState } from "react";
import { AlertCircle, ArrowLeftRight, Loader2, RefreshCw } from "lucide-react";
import {
  CURRENCIES,
  DEFAULT_CURRENCY_PAIR,
  convertAmount,
  fetchExchangeRate,
  formatAmount,
  formatRate,
  readLastCurrencyPair,
  saveLastCurrencyPair,
  validateAmount,
  type CurrencyCode,
  type ExchangeRate,
} from "@/lib/currency";

export function CurrencyConverter() {
  const [amountInput, setAmountInput] = useState("1");
  const [from, setFrom] = useState<CurrencyCode>(DEFAULT_CURRENCY_PAIR.from);
  const [to, setTo] = useState<CurrencyCode>(DEFAULT_CURRENCY_PAIR.to);
  const [pairReady, setPairReady] = useState(false);
  const [rate, setRate] = useState<ExchangeRate | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    const pair = readLastCurrencyPair();
    setFrom(pair.from);
    setTo(pair.to);
    setPairReady(true);
  }, []);

  useEffect(() => {
    if (!pairReady) return;
    saveLastCurrencyPair({ from, to });
  }, [from, to, pairReady]);

  useEffect(() => {
    if (!pairReady) return;

    const controller = new AbortController();
    let active = true;

    setRate(null);
    setError("");

    if (from === to) {
      setLoading(false);
      setRate({ from, to, rate: 1, fetchedAt: Date.now(), cached: false });
      return () => {
        active = false;
        controller.abort();
      };
    }

    setLoading(true);
    fetchExchangeRate(from, to, { signal: controller.signal })
      .then((result) => {
        if (!active) return;
        setRate(result);
      })
      .catch((failure: unknown) => {
        if (!active || controller.signal.aborted) return;
        setRate(null);
        setError(
          failure instanceof Error
            ? failure.message
            : "Could not fetch exchange rates. Please try again.",
        );
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
      controller.abort();
    };
  }, [from, to, pairReady, reloadKey]);

  const amount = useMemo(() => validateAmount(amountInput), [amountInput]);
  const converted = useMemo(() => {
    if (amount.value === null || !rate) return null;
    return convertAmount(amount.value, rate.rate, to);
  }, [amount.value, rate, to]);

  function swapCurrencies() {
    setFrom(to);
    setTo(from);
  }

  return (
    <section className="panel p-5 sm:p-6" aria-label="Currency converter">
      <div className="max-w-md">
        <label htmlFor="currency-amount" className="block text-sm font-medium">
          Amount
        </label>
        <input
          id="currency-amount"
          type="text"
          inputMode="decimal"
          autoComplete="off"
          placeholder="Enter amount"
          className="field mt-1.5"
          value={amountInput}
          onChange={(event) => setAmountInput(event.target.value)}
          aria-invalid={amount.error ? true : undefined}
          aria-describedby={amount.error ? "currency-amount-error" : undefined}
        />
        {amount.error && (
          <p id="currency-amount-error" role="alert" className="mt-1 text-xs text-danger">
            {amount.error}
          </p>
        )}
      </div>

      <div className="mt-5 grid items-end gap-3 sm:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]">
        <div>
          <label htmlFor="currency-from" className="mb-1.5 block text-sm font-medium">
            From
          </label>
          <select
            id="currency-from"
            aria-label="From currency"
            className="field"
            value={from}
            onChange={(event) => setFrom(event.target.value as CurrencyCode)}
          >
            {CURRENCIES.map((currency) => (
              <option key={currency.code} value={currency.code}>
                {currency.code} — {currency.name}
              </option>
            ))}
          </select>
        </div>
        <button
          type="button"
          onClick={swapCurrencies}
          aria-label="Swap currencies"
          title="Swap currencies"
          className="btn-secondary h-[42px] px-3"
        >
          <ArrowLeftRight size={16} aria-hidden="true" />
        </button>
        <div>
          <label htmlFor="currency-to" className="mb-1.5 block text-sm font-medium">
            To
          </label>
          <select
            id="currency-to"
            aria-label="To currency"
            className="field"
            value={to}
            onChange={(event) => setTo(event.target.value as CurrencyCode)}
          >
            {CURRENCIES.map((currency) => (
              <option key={currency.code} value={currency.code}>
                {currency.code} — {currency.name}
              </option>
            ))}
          </select>
        </div>
      </div>

      <div
        className="mt-6 rounded-xl border border-border-subtle bg-surface-muted p-5"
        aria-live="polite"
        aria-busy={loading}
      >
        {loading ? (
          <div className="flex items-center gap-2 text-sm text-muted" role="status">
            <Loader2 size={17} className="animate-spin" aria-hidden="true" />
            <span>Fetching exchange rate…</span>
          </div>
        ) : error ? (
          <div role="alert" className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div className="flex items-start gap-2 text-sm text-danger">
              <AlertCircle size={17} className="mt-0.5 shrink-0" aria-hidden="true" />
              <span>{error}</span>
            </div>
            <button
              type="button"
              className="btn-secondary shrink-0"
              onClick={() => setReloadKey((value) => value + 1)}
            >
              <RefreshCw size={15} aria-hidden="true" /> Try again
            </button>
          </div>
        ) : rate ? (
          <>
            {converted !== null ? (
              <p className="text-3xl font-bold tracking-tight text-foreground">
                {formatAmount(converted, to)} {to}
              </p>
            ) : (
              <p className="text-sm text-muted">
                {amount.error ? "Enter a valid amount to convert." : "Enter an amount to convert."}
              </p>
            )}
            <p className="mt-1.5 text-sm text-muted">{formatRate(rate.rate, from, to)}</p>
            {rate.date && (
              <p className="mt-1 text-xs text-subtle">ECB reference rate · {rate.date}</p>
            )}
          </>
        ) : null}
      </div>
    </section>
  );
}
