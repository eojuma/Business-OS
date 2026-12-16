import { describe, expect, it } from "vitest";
import {
  matchesSearch,
  searchEntityLabel,
  searchResultHref,
  type SearchResult,
} from "@/lib/search";

function result(overrides: Partial<SearchResult>): SearchResult {
  return { type: "product", id: "product-1", title: "Cement", ...overrides };
}

describe("matchesSearch", () => {
  it("matches a blank query against everything", () => {
    expect(matchesSearch(["Cement"], "")).toBe(true);
    expect(matchesSearch(["Cement"], "   ")).toBe(true);
    expect(matchesSearch([null, undefined], "")).toBe(true);
  });

  it("matches case-insensitively across any field", () => {
    expect(matchesSearch(["Portland Cement", "Building"], "cement")).toBe(true);
    expect(matchesSearch(["Portland Cement", "CEM-50"], "cem-50")).toBe(true);
    expect(matchesSearch(["Portland Cement"], "portland cem")).toBe(true);
  });

  it("ignores null and undefined fields", () => {
    expect(matchesSearch([null, undefined, "Acme"], "acme")).toBe(true);
    expect(matchesSearch([null, undefined], "acme")).toBe(false);
  });

  it("does not match a missing substring", () => {
    expect(matchesSearch(["Cement", "Building"], "steel")).toBe(false);
  });
});

describe("searchEntityLabel", () => {
  it("labels every known entity", () => {
    expect(searchEntityLabel("product")).toBe("Product");
    expect(searchEntityLabel("customer")).toBe("Customer");
    expect(searchEntityLabel("supplier")).toBe("Supplier");
    expect(searchEntityLabel("sale")).toBe("Sale");
    expect(searchEntityLabel("purchase")).toBe("Purchase order");
  });

  it("falls back for an unknown entity", () => {
    expect(searchEntityLabel("invoice")).toBe("Record");
  });
});

describe("searchResultHref", () => {
  it("links products and customers to their filtered lists", () => {
    expect(searchResultHref(result({ type: "product", title: "Cement 50kg" }))).toBe(
      "/dashboard/products?search=Cement%2050kg",
    );
    expect(
      searchResultHref(result({ type: "customer", title: "Acme & Sons" })),
    ).toBe("/dashboard/customers?search=Acme%20%26%20Sons");
  });

  it("links a supplier to its detail page", () => {
    expect(
      searchResultHref(result({ type: "supplier", id: "supplier-9", title: "Acme" })),
    ).toBe("/dashboard/suppliers/supplier-9");
  });

  it("links an invoiced sale to the invoice", () => {
    expect(
      searchResultHref(
        result({
          type: "sale",
          invoice_id: "invoice-7",
          reference: "INV-2026-0001",
        }),
      ),
    ).toBe("/dashboard/invoices/invoice-7");
  });

  it("links a quotation to the filtered quotations tab", () => {
    expect(
      searchResultHref(
        result({
          type: "sale",
          invoice_id: null,
          reference: "Acme Ltd",
          title: "Quotation 1234abcd",
        }),
      ),
    ).toBe("/dashboard/sales?tab=quotations&search=Acme%20Ltd");
  });

  it("links a purchase order to the filtered purchases list", () => {
    expect(
      searchResultHref(
        result({ type: "purchase", reference: "PO-2026-0042", title: "PO-2026-0042" }),
      ),
    ).toBe("/dashboard/purchases?po_number=PO-2026-0042");
  });

  it("falls back to the title when a reference is missing", () => {
    expect(
      searchResultHref(result({ type: "purchase", reference: undefined, title: "PO-1" })),
    ).toBe("/dashboard/purchases?po_number=PO-1");
  });
});
