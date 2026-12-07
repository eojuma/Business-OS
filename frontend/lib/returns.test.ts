import { describe, expect, it } from "vitest";

import {
  canCreditNote,
  isReturnableSale,
  proratedRefund,
  refundMethodLabel,
  remainingReturnable,
  type ReturnableSale,
} from "./returns";

function sale(overrides: Partial<ReturnableSale> = {}): ReturnableSale {
  return {
    id: "s1",
    sale_type: "cash",
    total_amount: 1900,
    discount: 100,
    created_at: "2024-01-01T00:00:00Z",
    ...overrides,
  };
}

describe("remainingReturnable", () => {
  it("subtracts already returned units", () => {
    expect(remainingReturnable({ id: "l1", product_id: "p", quantity: 5, returned_qty: 2, unit_price: 100, subtotal: 500 })).toBe(3);
  });

  it("never goes negative", () => {
    expect(remainingReturnable({ id: "l1", product_id: "p", quantity: 2, returned_qty: 5, unit_price: 100, subtotal: 200 })).toBe(0);
  });
});

describe("proratedRefund", () => {
  it("applies the sale discount proportionally", () => {
    // subtotal 2000, discount 100 (5%); gross 1000 -> 50 discount -> 950.
    expect(proratedRefund(sale(), 1000)).toBe(950);
  });

  it("returns the gross amount without a discount", () => {
    expect(proratedRefund(sale({ discount: 0, total_amount: 2000 }), 500)).toBe(500);
  });
});

describe("credit note gating", () => {
  it("requires a customer", () => {
    expect(canCreditNote(sale())).toBe(false);
    expect(canCreditNote(sale({ customer_id: "c1" }))).toBe(true);
  });
});

describe("helpers", () => {
  it("labels refund methods", () => {
    expect(refundMethodLabel("credit_note")).toBe("Credit note");
    expect(refundMethodLabel("cash")).toBe("Cash refund");
  });

  it("excludes quotations from returns", () => {
    expect(isReturnableSale({ sale_type: "cash" })).toBe(true);
    expect(isReturnableSale({ sale_type: "quotation" })).toBe(false);
  });
});
