// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { SearchResult } from "@/lib/search";

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  get: vi.fn(),
}));

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: mocks.push }),
}));

vi.mock("@/lib/api", () => ({ api: { get: mocks.get } }));

import { GlobalSearchProvider, GlobalSearchTrigger } from "@/components/global-search";

const PRODUCT: SearchResult = {
  type: "product",
  id: "product-1",
  title: "Cement 50kg",
  subtitle: "Building",
};

const CUSTOMER: SearchResult = {
  type: "customer",
  id: "customer-1",
  title: "Acme Ltd",
  subtitle: "0700000000",
};

function renderSearch() {
  return render(
    <GlobalSearchProvider>
      <GlobalSearchTrigger />
    </GlobalSearchProvider>,
  );
}

function response(results: SearchResult[]) {
  return Promise.resolve({ data: { data: { query: "ce", results } } });
}

async function openSearch() {
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: "Open global search" }));
  const input = screen.getByRole("combobox");
  await waitFor(() => expect(document.activeElement).toBe(input));
  return { user, input };
}

beforeEach(() => {
  mocks.push.mockReset();
  mocks.get.mockReset().mockResolvedValue(response([]));
});

afterEach(cleanup);

describe("global search command bar", () => {
  it("opens from the trigger and focuses the input", async () => {
    renderSearch();
    expect(screen.queryByRole("dialog")).toBeNull();

    await openSearch();

    expect(screen.getByRole("dialog", { name: "Global search" })).not.toBeNull();
  });

  it("opens with Ctrl+K and closes with Escape", async () => {
    renderSearch();
    fireEvent.keyDown(window, { key: "k", ctrlKey: true });
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeNull());

    fireEvent.keyDown(screen.getByRole("combobox"), { key: "Escape" });

    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("does not query until two characters are typed", async () => {
    renderSearch();
    const { user, input } = await openSearch();

    await user.type(input, "c");
    await new Promise((resolve) => setTimeout(resolve, 350));

    expect(mocks.get).not.toHaveBeenCalled();
    expect(screen.getByText(/type at least 2 characters/i)).not.toBeNull();
  });

  it("debounces the query and renders ranked results with labels", async () => {
    mocks.get.mockResolvedValue(response([PRODUCT, CUSTOMER]));
    renderSearch();
    const { user, input } = await openSearch();

    await user.type(input, "ce");

    await waitFor(() => {
      expect(mocks.get).toHaveBeenCalledWith("/search", { params: { q: "ce" } });
    });
    expect(await screen.findByText("Cement 50kg")).not.toBeNull();
    expect(screen.getByText("Product")).not.toBeNull();
    expect(screen.getByText("Customer")).not.toBeNull();
  });

  it("navigates results with arrow keys and Enter", async () => {
    mocks.get.mockResolvedValue(response([PRODUCT, CUSTOMER]));
    renderSearch();
    const { user, input } = await openSearch();

    await user.type(input, "ce");
    await screen.findByText("Cement 50kg");

    await user.keyboard("{ArrowDown}");
    await user.keyboard("{Enter}");

    expect(mocks.push).toHaveBeenCalledWith(
      "/dashboard/customers?search=Acme%20Ltd",
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("opens a result on click", async () => {
    mocks.get.mockResolvedValue(response([PRODUCT]));
    renderSearch();
    const { user, input } = await openSearch();

    await user.type(input, "ce");
    await user.click(await screen.findByText("Cement 50kg"));

    expect(mocks.push).toHaveBeenCalledWith(
      "/dashboard/products?search=Cement%2050kg",
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("shows an empty state when nothing matches", async () => {
    mocks.get.mockResolvedValue(response([]));
    renderSearch();
    const { user, input } = await openSearch();

    await user.type(input, "zz");

    expect(await screen.findByText(/no matches for/i)).not.toBeNull();
  });

  it("shows an error and recovers on the next query", async () => {
    mocks.get.mockRejectedValueOnce(new Error("network"));
    mocks.get.mockResolvedValueOnce(response([PRODUCT]));
    renderSearch();
    const { user, input } = await openSearch();

    await user.type(input, "ce");

    expect(await screen.findByRole("alert")).not.toBeNull();
    expect(screen.getByRole("alert").textContent).toContain("Search failed");

    await user.type(input, "m");

    expect(await screen.findByText("Cement 50kg")).not.toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("ignores a stale response from an earlier query", async () => {
    let resolveFirst: (value: unknown) => void = () => {};
    let resolveSecond: (value: unknown) => void = () => {};
    mocks.get
      .mockReturnValueOnce(new Promise((resolve) => (resolveFirst = resolve)))
      .mockReturnValueOnce(new Promise((resolve) => (resolveSecond = resolve)));

    renderSearch();
    const { user, input } = await openSearch();

    await user.type(input, "ce");
    await waitFor(() => expect(mocks.get).toHaveBeenCalledTimes(1));

    await user.type(input, "m");
    await waitFor(() => expect(mocks.get).toHaveBeenCalledTimes(2));

    await act(async () => {
      resolveSecond(response([CUSTOMER]));
    });
    expect(await screen.findByText("Acme Ltd")).not.toBeNull();

    await act(async () => {
      resolveFirst(response([PRODUCT]));
    });

    // The older query must not replace the newer result list.
    expect(screen.queryByText("Cement 50kg")).toBeNull();
    expect(screen.getByText("Acme Ltd")).not.toBeNull();
  });
});
