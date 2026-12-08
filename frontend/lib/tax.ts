export type TaxLine = {
  net: number;
  tax: number;
  gross: number;
};

/** Formats a basis-point rate as a percentage string (1600 -> "16%"). */
export function formatTaxRate(rateBps: number): string {
  const percent = Number(rateBps || 0) / 100;
  return `${Number.isInteger(percent) ? percent.toFixed(0) : percent.toFixed(2)}%`;
}

/** Computes a line's net, tax and gross amounts with backend-compatible rounding. */
export function computeTaxLine(
  unitAmount: number,
  quantity: number,
  rateBps: number,
  inclusive: boolean,
): TaxLine {
  const amount = Math.max(0, Math.round(unitAmount || 0));
  const qty = Math.max(0, Math.round(quantity || 0));
  const rate = Math.max(0, Math.min(10000, Math.round(rateBps || 0)));
  const base = amount * qty;
  if (rate === 0 || base === 0) {
    return { net: base, tax: 0, gross: base };
  }
  if (inclusive) {
    const tax = Math.round((base * rate) / (10000 + rate));
    return { net: base - tax, tax, gross: base };
  }
  const tax = Math.round((base * rate) / 10000);
  return { net: base, tax, gross: base + tax };
}
