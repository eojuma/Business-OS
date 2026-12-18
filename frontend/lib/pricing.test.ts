import { describe, expect, it } from "vitest";

import {
  buildSaleRequest,
  centsToMajor,
  discountInputToStored,
  discountStoredToInput,
  formatDiscountValue,
  formatPercentBps,
  majorToCents,
  normalizePromoCode,
  percentToBps,
  quoteDiscountLines,
  validatePromoCode,
  type PriceQuote,
} from "./pricing";

describe("promo helpers", () => {
  it("normalizes codes by trimming and upper-casing", () => {
    expect(normalizePromoCode("  save_10 ")).toBe("SAVE_10");
  });

  it("validates code length and characters", () => {
    expect(validatePromoCode("SAVE10")).toBeNull();
    expect(validatePromoCode("AB")).toMatch(/3–32/);
    expect(validatePromoCode("BAD CODE")).toMatch(/3–32/);
    expect(validatePromoCode(`A${"B".repeat(32)}`)).toMatch(/3–32/);
  });
});

describe("discount conversion helpers", () => {
  it("converts percentages to basis points and back", () => {
    expect(percentToBps("12.5")).toBe(1250);
    expect(percentToBps(100)).toBe(10000);
    expect(percentToBps("101")).toBeNull();
    expect(percentToBps("")).toBeNull();
    expect(formatPercentBps(1000)).toBe("10%");
    expect(formatPercentBps(1250)).toBe("12.5%");
  });

  it("converts cents and major units", () => {
    expect(majorToCents("12.50")).toBe(1250);
    expect(majorToCents("0")).toBe(0);
    expect(majorToCents("-1")).toBeNull();
    expect(majorToCents("abc")).toBeNull();
    expect(centsToMajor(1250)).toBe("12.50");
  });

  it("converts form inputs for both discount types", () => {
    expect(discountInputToStored("percent", "10")).toBe(1000);
    expect(discountInputToStored("fixed", "25.50")).toBe(2550);
    expect(discountStoredToInput("percent", 1250)).toBe("12.5");
    expect(discountStoredToInput("fixed", 2550)).toBe("25.50");
    expect(formatDiscountValue("percent", 1000)).toBe("10%");
    expect(formatDiscountValue("fixed", 100)).toContain("KSh");
  });
});

describe("buildSaleRequest", () => {
  const base = {
    saleType: "cash" as const,
    items: [{ productId: "p1", quantity: 2 }],
  };

  it("shares the same pricing fields for preview and save", () => {
    const input = {
      ...base,
      locationId: "loc-1",
      note: "Delivery",
      customerId: "cust-1",
      manualDiscountCents: 250,
      promoCode: " save10 ",
      loyaltyPoints: 20,
    };
    const first = buildSaleRequest(input);
    const second = buildSaleRequest(input);
    expect(first).toEqual(second);
    expect(first).toMatchObject({
      sale_type: "cash",
      location_id: "loc-1",
      customer_id: "cust-1",
      discount: 250,
      promo_code: "SAVE10",
      loyalty_points: 20,
      items: [{ product_id: "p1", quantity: 2 }],
    });
  });

  it("omits promo and loyalty fields for quotations", () => {
    const payload = buildSaleRequest({
      ...base,
      saleType: "quotation",
      promoCode: "SAVE10",
      loyaltyPoints: 20,
      manualDiscountCents: 100,
      validUntil: "2026-12-31T00:00:00.000Z",
    });
    expect(payload.promo_code).toBeUndefined();
    expect(payload.loyalty_points).toBeUndefined();
    expect(payload.discount).toBe(100);
    expect(payload.valid_until).toBe("2026-12-31T00:00:00.000Z");
  });

  it("includes walk-in details and credit-only fields", () => {
    const payload = buildSaleRequest({
      ...base,
      saleType: "credit",
      walkIn: { name: " Jane ", phone: " 0700 ", email: "" },
      dueDate: "2027-01-15T23:59:59.999Z",
      overrideCredit: true,
      loyaltyPoints: 0,
      manualDiscountCents: 0,
    });
    expect(payload.walk_in).toEqual({ name: "Jane", phone: "0700", email: "" });
    expect(payload.due_date).toBe("2027-01-15T23:59:59.999Z");
    expect(payload.override_credit).toBe(true);
    expect(payload.loyalty_points).toBeUndefined();
    expect(payload.discount).toBeUndefined();
  });
});

describe("quoteDiscountLines", () => {
  it("lists only applied discount components", () => {
    const quote: PriceQuote = {
      subtotal: 10000,
      tax_amount: 0,
      rule_discount: 1000,
      promo_discount: 500,
      loyalty_discount: 1000,
      manual_discount: 250,
      discount: 2750,
      total: 7250,
      promo_code: "SAVE",
      promo_valid: true,
      loyalty_enabled: true,
      loyalty_available_points: 100,
      loyalty_point_value_cents: 100,
      loyalty_min_redeem_points: 10,
      loyalty_points_redeemed: 10,
      loyalty_points_earned: 1,
      messages: [],
      lines: [],
    };
    expect(quoteDiscountLines(quote)).toEqual([
      { label: "Volume discounts", amount: 1000 },
      { label: "Promo SAVE", amount: 500 },
      { label: "Loyalty points", amount: 1000 },
      { label: "Manual discount", amount: 250 },
    ]);
    expect(quoteDiscountLines({ ...quote, promo_discount: 0, promo_code: undefined })).toHaveLength(3);
  });
});
