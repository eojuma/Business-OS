import { describe, expect, it } from "vitest";
import {
  addScannedPurchaseRow,
  addScannedSaleItem,
  incrementReceiveValue,
  normalizeScanCode,
} from "./scan";

describe("scan helpers", () => {
  it("trims scanner input without changing case", () => {
    expect(normalizeScanCode("  BC-42 \n")).toBe("BC-42");
  });

  it("increments an existing sale line or appends a new one", () => {
    const existing = [{ productId: "p1", quantity: 2 }];
    expect(addScannedSaleItem(existing, "p1")).toEqual([{ productId: "p1", quantity: 3 }]);
    expect(addScannedSaleItem(existing, "p2")).toEqual([
      { productId: "p1", quantity: 2 },
      { productId: "p2", quantity: 1 },
    ]);
  });

  it("adds purchase rows with product cost pre-filled", () => {
    const rows = addScannedPurchaseRow(
      [{ product_id: "", quantity: "", unit_cost: "", note: "" }],
      { id: "p1", cost_price: 1250 },
    );
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({ product_id: "p1", quantity: "1", unit_cost: "12.50" });
    const incremented = addScannedPurchaseRow(rows, { id: "p1", cost_price: 1250 });
    expect(incremented.filter((row) => row.product_id === "p1")).toHaveLength(1);
    expect(incremented.find((row) => row.product_id === "p1")?.quantity).toBe("2");
  });

  it("increments receive lines and respects the outstanding quantity", () => {
    const items = [
      { product_id: "p1", quantity: 3, received_qty: 1 },
      { product_id: "p2", quantity: 2, received_qty: 2 },
    ];
    expect(incrementReceiveValue({}, items, "p1")).toEqual({ values: { 0: "1" }, index: 0 });
    expect(incrementReceiveValue({ 0: "2" }, items, "p1")).toEqual({ values: { 0: "2" }, index: 0 });
    expect(incrementReceiveValue({}, items, "p2")).toBeNull();
  });
});
