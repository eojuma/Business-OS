// @vitest-environment jsdom
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CurrencyConverter } from "@/components/currency-converter";
import { clearRateCache, saveLastCurrencyPair } from "@/lib/currency";

const fetchMock = vi.fn();

function jsonResponse(payload: unknown, ok = true, status = 200): Response {
  return {
    ok,
    status,
    json: async () => payload,
  } as Response;
}

function mockRates(rates: Record<string, number>) {
  fetchMock.mockImplementation(async (input: string) => {
    const url = new URL(input);
    const base = url.searchParams.get("base") ?? "";
    const symbol = url.searchParams.get("symbols") ?? "";
    return jsonResponse({
      base,
      date: "2026-12-21",
      rates: { [symbol]: rates[`${base}:${symbol}`] },
    });
  });
}

beforeEach(() => {
  window.localStorage.clear();
  clearRateCache();
  fetchMock.mockReset();
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("CurrencyConverter", () => {
  it("renders amount, side-by-side selectors, swap button, result and rate", async () => {
    mockRates({ "USD:EUR": 0.92 });

    render(<CurrencyConverter />);

    expect(await screen.findByText("0.92 EUR")).toBeTruthy();
    expect(screen.getByText("1 USD = 0.92 EUR")).toBeTruthy();
    expect(screen.getByText("ECB reference rate · 2026-12-21")).toBeTruthy();
    expect((screen.getByLabelText("Amount") as HTMLInputElement).value).toBe("1");
    expect((screen.getByLabelText("From currency") as HTMLSelectElement).value).toBe("USD");
    expect((screen.getByLabelText("To currency") as HTMLSelectElement).value).toBe("EUR");
    expect(screen.getByRole("button", { name: "Swap currencies" })).toBeTruthy();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("converts instantly on amount changes and validates empty or non-numeric input", async () => {
    const user = userEvent.setup();
    mockRates({ "USD:EUR": 0.92 });
    render(<CurrencyConverter />);
    await screen.findByText("0.92 EUR");

    const amount = screen.getByLabelText("Amount");
    await user.clear(amount);
    await user.type(amount, "10");

    expect(await screen.findByText("9.20 EUR")).toBeTruthy();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    await user.clear(amount);
    expect(await screen.findByText("Enter an amount to convert.")).toBeTruthy();
    expect(screen.queryByText("9.20 EUR")).toBeNull();

    await user.type(amount, "abc");
    expect((await screen.findByRole("alert")).textContent).toContain("Enter a valid amount.");
    expect(screen.getByText("Enter a valid amount to convert.")).toBeTruthy();
    expect(amount.getAttribute("aria-invalid")).toBe("true");
    expect(amount.getAttribute("aria-describedby")).toBe("currency-amount-error");
  });

  it("swaps the currencies, converts in the new direction and persists the pair", async () => {
    const user = userEvent.setup();
    mockRates({ "USD:EUR": 0.92, "EUR:USD": 1.09 });
    render(<CurrencyConverter />);
    await screen.findByText("0.92 EUR");

    await user.click(screen.getByRole("button", { name: "Swap currencies" }));

    await waitFor(() =>
      expect((screen.getByLabelText("From currency") as HTMLSelectElement).value).toBe("EUR"),
    );
    expect((screen.getByLabelText("To currency") as HTMLSelectElement).value).toBe("USD");
    expect(await screen.findByText("1.09 USD")).toBeTruthy();
    expect(screen.getByText("1 EUR = 1.09 USD")).toBeTruthy();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    await waitFor(() =>
      expect(
        JSON.parse(window.localStorage.getItem("currency-converter:last-pair:v1") ?? "null"),
      ).toEqual({ from: "EUR", to: "USD" }),
    );
  });

  it("shows a loading spinner until the rate request resolves", async () => {
    let resolveFetch!: (response: Response) => void;
    fetchMock.mockImplementation(
      () =>
        new Promise<Response>((resolve) => {
          resolveFetch = resolve;
        }),
    );

    render(<CurrencyConverter />);

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    expect(screen.getByRole("status").textContent).toContain("Fetching exchange rate");
    expect(screen.getByText("Fetching exchange rate…")).toBeTruthy();

    await act(async () => {
      resolveFetch(
        jsonResponse({ base: "USD", date: "2026-12-21", rates: { EUR: 0.92 } }),
      );
    });

    expect(await screen.findByText("0.92 EUR")).toBeTruthy();
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("shows an API error and recovers with Try again", async () => {
    const user = userEvent.setup();
    fetchMock
      .mockResolvedValueOnce(jsonResponse({}, false, 503))
      .mockResolvedValueOnce(
        jsonResponse({ base: "USD", date: "2026-12-21", rates: { EUR: 0.92 } }),
      );

    render(<CurrencyConverter />);

    expect((await screen.findByRole("alert")).textContent).toContain(
      "Could not fetch exchange rates. Please try again.",
    );
    await user.click(screen.getByRole("button", { name: "Try again" }));

    expect(await screen.findByText("0.92 EUR")).toBeTruthy();
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("restores the last pair and uses 4 decimals for JPY", async () => {
    saveLastCurrencyPair({ from: "GBP", to: "JPY" });
    mockRates({ "GBP:JPY": 190.1234 });

    render(<CurrencyConverter />);

    await waitFor(() =>
      expect((screen.getByLabelText("From currency") as HTMLSelectElement).value).toBe("GBP"),
    );
    expect((screen.getByLabelText("To currency") as HTMLSelectElement).value).toBe("JPY");
    expect(await screen.findByText("190.1234 JPY")).toBeTruthy();
    expect(screen.getByText("1 GBP = 190.1234 JPY")).toBeTruthy();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("does not fetch when source and target are the same currency", async () => {
    const user = userEvent.setup();
    mockRates({ "USD:EUR": 0.92 });
    render(<CurrencyConverter />);
    await screen.findByText("0.92 EUR");

    await user.selectOptions(screen.getByLabelText("To currency"), "USD");

    expect(await screen.findByText("1.00 USD")).toBeTruthy();
    expect(screen.getByText("1 USD = 1.00 USD")).toBeTruthy();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
