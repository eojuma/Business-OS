export type DiscountType = "percent" | "fixed";
export type DiscountScope = "all" | "product" | "category";
export type SaleType = "cash" | "credit" | "quotation";

export interface DiscountRule {
  id: string;
  name: string;
  scope: DiscountScope;
  product_id?: string;
  category?: string;
  min_quantity: number;
  discount_type: DiscountType;
  value: number;
  priority: number;
  active: boolean;
}

export interface PromoCode {
  id: string;
  code: string;
  description: string;
  discount_type: DiscountType;
  value: number;
  min_subtotal: number;
  starts_at?: string;
  ends_at?: string;
  max_uses: number;
  used_count: number;
  active: boolean;
}

export interface LoyaltySettings {
  business_id?: string;
  enabled: boolean;
  earn_points_per_100: number;
  point_value_cents: number;
  min_redeem_points: number;
  max_redeem_percent: number;
}

export interface QuoteLine {
  product_id: string;
  quantity: number;
  unit_price: number;
  subtotal: number;
  discount: number;
  rule_id?: string;
  rule_name?: string;
  total: number;
}

export interface PriceQuote {
  subtotal: number;
  tax_amount: number;
  rule_discount: number;
  promo_discount: number;
  loyalty_discount: number;
  manual_discount: number;
  discount: number;
  total: number;
  promo_code?: string;
  promo_valid: boolean;
  loyalty_enabled: boolean;
  loyalty_available_points: number;
  loyalty_point_value_cents: number;
  loyalty_min_redeem_points: number;
  loyalty_points_redeemed: number;
  loyalty_points_earned: number;
  messages: string[];
  lines: QuoteLine[];
}

export interface SaleRequestItem {
  product_id: string;
  quantity: number;
}

export interface SaleRequestInput {
  saleType: SaleType;
  locationId?: string;
  note?: string;
  items: { productId: string; quantity: number }[];
  customerId?: string;
  walkIn?: { name?: string; phone?: string; email?: string } | null;
  dueDate?: string;
  overrideCredit?: boolean;
  manualDiscountCents?: number;
  promoCode?: string;
  loyaltyPoints?: number;
  validUntil?: string;
}

export interface SaleRequestPayload {
  sale_type: SaleType;
  location_id?: string;
  note: string;
  items: SaleRequestItem[];
  customer_id?: string;
  walk_in?: { name: string; phone: string; email: string };
  due_date?: string;
  valid_until?: string;
  override_credit?: boolean;
  discount?: number;
  promo_code?: string;
  loyalty_points?: number;
}

export const PROMO_CODE_PATTERN = /^[A-Z0-9][A-Z0-9_-]{2,31}$/;

/** Trims and upper-cases a promo code for display and submission. */
export function normalizePromoCode(code: string): string {
  return (code || "").trim().toUpperCase();
}

/** Validates a normalized promo code, returning a message when invalid. */
export function validatePromoCode(code: string): string | null {
  const normalized = normalizePromoCode(code);
  if (!PROMO_CODE_PATTERN.test(normalized)) {
    return "Code must be 3–32 characters using letters, digits, underscores or hyphens.";
  }
  return null;
}

/** Converts a percentage string (e.g. "12.5") to basis points. */
export function percentToBps(value: string | number): number | null {
  const percent = typeof value === "number" ? value : Number(String(value).trim());
  if (String(value).trim() === "" || !Number.isFinite(percent)) return null;
  if (percent < 0 || percent > 100) return null;
  return Math.round(percent * 100);
}

/** Formats basis points as a concise percentage (1000 -> "10%"). */
export function formatPercentBps(bps: number): string {
  const percent = (Number(bps || 0) / 100).toFixed(2);
  return `${percent.replace(/\.?0+$/, "") || "0"}%`;
}

/** Converts major currency units (e.g. "12.50") to integer cents. */
export function majorToCents(value: string | number): number | null {
  if (typeof value === "string" && value.trim() === "") return null;
  const amount = typeof value === "number" ? value : Number(String(value).trim());
  if (!Number.isFinite(amount) || amount < 0) return null;
  return Math.round(amount * 100);
}

/** Formats integer cents as a major-unit input string ("12.50"). */
export function centsToMajor(cents: number): string {
  return (Number(cents || 0) / 100).toFixed(2);
}

/** Human-readable discount value stored in backend units. */
export function formatDiscountValue(type: DiscountType, value: number): string {
  if (type === "percent") return formatPercentBps(value);
  return `KSh ${(Number(value || 0) / 100).toLocaleString("en-KE", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}

export function discountInputToStored(type: DiscountType, raw: string): number | null {
  return type === "percent" ? percentToBps(raw) : majorToCents(raw);
}

export function discountStoredToInput(type: DiscountType, value: number): string {
  return type === "percent" ? String(Number(value || 0) / 100) : centsToMajor(value);
}

/** Builds the exact request body used by both preview and save. */
export function buildSaleRequest(input: SaleRequestInput): SaleRequestPayload {
  const payload: SaleRequestPayload = {
    sale_type: input.saleType,
    note: input.note ?? "",
    items: input.items.map((item) => ({
      product_id: item.productId,
      quantity: item.quantity,
    })),
  };
  if (input.locationId) payload.location_id = input.locationId;
  if (input.customerId) {
    payload.customer_id = input.customerId;
  } else if (input.walkIn && (input.walkIn.name?.trim() || input.walkIn.phone?.trim())) {
    payload.walk_in = {
      name: (input.walkIn.name ?? "").trim(),
      phone: (input.walkIn.phone ?? "").trim(),
      email: (input.walkIn.email ?? "").trim(),
    };
  }
  if (input.saleType === "credit" && input.dueDate) {
    payload.due_date = input.dueDate;
  }
  if (input.saleType === "credit" && input.overrideCredit) {
    payload.override_credit = true;
  }
  if (input.saleType === "quotation" && input.validUntil) {
    payload.valid_until = input.validUntil;
  }
  if ((input.manualDiscountCents ?? 0) > 0) {
    payload.discount = input.manualDiscountCents;
  }
  if (input.saleType !== "quotation") {
    const code = normalizePromoCode(input.promoCode ?? "");
    if (code) payload.promo_code = code;
    if ((input.loyaltyPoints ?? 0) > 0) {
      payload.loyalty_points = Math.floor(input.loyaltyPoints as number);
    }
  }
  return payload;
}

/** Concise labels for a quote's stacked discount lines. */
export function quoteDiscountLines(quote: PriceQuote): { label: string; amount: number }[] {
  const rows: { label: string; amount: number }[] = [];
  if (quote.rule_discount > 0) rows.push({ label: "Volume discounts", amount: quote.rule_discount });
  if (quote.promo_discount > 0) {
    rows.push({
      label: quote.promo_code ? `Promo ${quote.promo_code}` : "Promo code",
      amount: quote.promo_discount,
    });
  }
  if (quote.loyalty_discount > 0) rows.push({ label: "Loyalty points", amount: quote.loyalty_discount });
  if (quote.manual_discount > 0) rows.push({ label: "Manual discount", amount: quote.manual_discount });
  return rows;
}
