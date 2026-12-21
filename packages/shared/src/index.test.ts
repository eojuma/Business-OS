import { describe, expect, it } from "vitest";
import {
  assistantPreviewSchema,
  canConfirmPreview,
  cartLinesView,
  cartSubtotal,
  createSaleRequestSchema,
  filterInventory,
  formatCount,
  formatMoney,
  matchesProductSearch,
  mergeInventory,
  movementLabel,
  parsePositiveInteger,
  productSchema,
  quoteLineSchema,
  roleLabel,
  summarizeStock,
  toAssistantHistory,
  userSchema,
  can,
  PERMISSIONS,
  buildSaleRequest,
  ZERO_UUID,
} from "./index";

const product = productSchema.parse({
  id: "p1",
  business_id: "b1",
  name: "Cement 50kg",
  category: "Building",
  unit: "bag",
  price: 65000,
  sku: "CEM-50",
  barcode: "12345",
});

const level = (product_id: string, quantity: number, threshold = 10) => ({
  id: `${product_id}-${quantity}`,
  business_id: "b1",
  location_id: "l1",
  product_id,
  quantity,
  low_stock_threshold: threshold,
});

describe("schemas", () => {
  it("defaults optional user, product and sale fields", () => {
    const user = userSchema.parse({
      id: "u1",
      business_id: "b1",
      name: "Amina",
      email: "amina@example.com",
      role: "owner",
    });
    expect(user.active).toBe(true);

    const minimal = productSchema.parse({
      id: "p1",
      business_id: "b1",
      name: "Nails",
      unit: "kg",
      price: 1000,
    });
    expect(minimal.category).toBe("");
    expect(minimal.cost_price).toBe(0);
  });

  it("validates sale requests and quote lines", () => {
    expect(() =>
      createSaleRequestSchema.parse({ sale_type: "cash", items: [] }),
    ).toThrow();
    expect(
      createSaleRequestSchema.parse({
        sale_type: "credit",
        customer_id: "c1",
        items: [{ product_id: "p1", quantity: 2 }],
      }).customer_id,
    ).toBe("c1");
    expect(quoteLineSchema.parse({ product_id: "p1", quantity: 2, unit_price: 500, subtotal: 1000, total: 1000 }).discount).toBe(0);
  });

  it("reads the capitalized assistant preview fields and confirmation rules", () => {
    const preview = assistantPreviewSchema.parse({
      Kind: "sale",
      Understood: true,
      ProductID: "p1",
      ProductName: "Cement",
      Quantity: 2,
      UnitPrice: 65000,
      TotalAmount: 130000,
      Message: "Sell 2 x Cement...",
    });
    expect(canConfirmPreview(preview)).toBe(true);
    expect(canConfirmPreview({ ...preview, Kind: "answer" })).toBe(false);
    expect(canConfirmPreview({ ...preview, Understood: false })).toBe(false);
    expect(canConfirmPreview({ ...preview, ProductID: ZERO_UUID })).toBe(false);
    expect(canConfirmPreview({ ...preview, Quantity: 0 })).toBe(false);
  });
});

describe("permissions and formatting", () => {
  it("mirrors the web role matrix", () => {
    expect(can("owner", PERMISSIONS.salesCreate)).toBe(true);
    expect(can("cashier", PERMISSIONS.salesCreate)).toBe(true);
    expect(can("cashier", PERMISSIONS.analyticsRead)).toBe(false);
    expect(can("warehouse", PERMISSIONS.salesCreate)).toBe(false);
    expect(can("accountant", PERMISSIONS.analyticsRead)).toBe(true);
    expect(can("unknown", PERMISSIONS.salesCreate)).toBe(false);
    expect(roleLabel("cashier")).toBe("Sales / Cashier");
    expect(roleLabel("custom")).toBe("custom");
  });

  it("formats currencies and counts like the web app", () => {
    expect(formatMoney(65000)).toBe("KSh 650.00");
    expect(formatMoney(123456)).toContain("1,234.56");
    expect(formatMoney(undefined)).toBe("KSh 0.00");
    expect(formatCount(1200)).toContain("1,200");
  });
});

describe("inventory and cart helpers", () => {
  it("summarizes stock across locations and flags low stock", () => {
    expect(summarizeStock([])).toEqual({
      quantity: 0,
      lowStockThreshold: 0,
      lowStock: false,
      locations: 0,
    });
    expect(summarizeStock([level("p1", 12, 10), level("p1", 5, 10)])).toEqual({
      quantity: 17,
      lowStockThreshold: 10,
      lowStock: true,
      locations: 2,
    });
  });

  it("merges products and filters by name, category, SKU and barcode", () => {
    const rows = mergeInventory([product], [level("p1", 4)]);
    expect(rows[0]).toMatchObject({ quantity: 4, lowStock: true, locations: 1 });
    expect(matchesProductSearch(product, "cem")).toBe(true);
    expect(matchesProductSearch(product, "building")).toBe(true);
    expect(matchesProductSearch(product, "cem-50")).toBe(true);
    expect(matchesProductSearch(product, "12345")).toBe(true);
    expect(matchesProductSearch(product, "paint")).toBe(false);
    expect(filterInventory(rows, "")).toHaveLength(1);
    expect(filterInventory(rows, "paint")).toHaveLength(0);
  });

  it("builds cart views and sale request payloads", () => {
    const view = cartLinesView([{ productId: "p1", quantity: 3 }], [product]);
    expect(view[0].subtotal).toBe(195000);
    expect(cartSubtotal(view)).toBe(195000);
    expect(cartLinesView([{ productId: "missing", quantity: 1 }], [product])).toEqual([]);

    expect(
      buildSaleRequest({
        saleType: "credit",
        customerId: "c1",
        note: "  deliver Friday  ",
        lines: [{ productId: "p1", quantity: 2 }],
      }),
    ).toEqual({
      sale_type: "credit",
      customer_id: "c1",
      note: "deliver Friday",
      items: [{ product_id: "p1", quantity: 2 }],
    });
  });

  it("validates integer quantities and labels movements", () => {
    expect(parsePositiveInteger("3")).toBe(3);
    expect(parsePositiveInteger("0")).toBeNull();
    expect(parsePositiveInteger("1.5")).toBeNull();
    expect(parsePositiveInteger("abc")).toBeNull();
    expect(movementLabel("transfer_out")).toBe("Transfer out");
    expect(movementLabel("custom")).toBe("custom");
  });
});

describe("assistant history", () => {
  it("keeps the backend eight-turn history window", () => {
    const entries = Array.from({ length: 10 }, (_, i) => ({
      role: (i % 2 === 0 ? "user" : "assistant") as "user" | "assistant",
      text: `turn ${i}`,
    }));
    const trimmed = toAssistantHistory(entries);
    expect(trimmed).toHaveLength(8);
    expect(trimmed[0].text).toBe("turn 2");
    expect(trimmed[7].text).toBe("turn 9");
    expect(toAssistantHistory([{ role: "user", text: "   " }])).toEqual([]);
  });
});
