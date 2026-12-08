import { api } from "@/lib/api";

export type ScannedProduct = {
  id: string;
  name: string;
  unit: string;
  price?: number;
  cost_price?: number;
  tax_rate_bps?: number;
  barcode?: string;
  sku?: string;
};

/** Normalizes scanner input without changing case. */
export function normalizeScanCode(raw: string): string {
  return raw.trim();
}

/** Adds a scanned product to a sale, incrementing an existing line. */
export function addScannedSaleItem<T extends { productId: string; quantity: number }>(
  items: T[],
  productId: string,
): T[] {
  const existing = items.find((item) => item.productId === productId);
  if (existing) {
    return items.map((item) =>
      item.productId === productId ? { ...item, quantity: item.quantity + 1 } : item,
    );
  }
  return [...items, { productId, quantity: 1 } as T];
}

/** Adds a scanned product to a purchase, pre-filling the product cost. */
export function addScannedPurchaseRow<T extends { product_id: string; quantity: string; unit_cost: string; note: string }>(
  rows: T[],
  product: Pick<ScannedProduct, "id" | "cost_price">,
): T[] {
  const existing = rows.find((row) => row.product_id === product.id);
  if (existing) {
    return rows.map((row) =>
      row.product_id === product.id
        ? { ...row, quantity: String(Number(row.quantity || 0) + 1) }
        : row,
    );
  }
  const cost = Number(product.cost_price || 0);
  const scanned = {
    product_id: product.id,
    quantity: "1",
    unit_cost: cost > 0 ? (cost / 100).toFixed(2) : "",
    note: "",
  } as T;
  const emptyIndex = rows.findIndex(
    (row) => !row.product_id && !row.quantity && !row.unit_cost && !row.note,
  );
  if (emptyIndex >= 0) {
    return rows.map((row, index) => (index === emptyIndex ? scanned : row));
  }
  return [...rows, scanned];
}

/** Finds a purchase line by product and increments its receive quantity. */
export function incrementReceiveValue<T extends { product_id: string; quantity: number; received_qty?: number }>(
  values: Record<number, string>,
  items: T[],
  productId: string,
): { values: Record<number, string>; index: number } | null {
  const index = items.findIndex(
    (item) => item.product_id === productId && item.quantity - (item.received_qty || 0) > 0,
  );
  if (index < 0) return null;
  const outstanding = items[index].quantity - (items[index].received_qty || 0);
  const current = Math.max(0, Number(values[index] || 0));
  const next = Math.min(outstanding, current + 1);
  return { values: { ...values, [index]: String(next) }, index };
}

export function generatedBarcode(): string {
  const value =
    typeof crypto !== "undefined" && "randomUUID" in crypto
      ? crypto.randomUUID().replace(/-/g, "").slice(0, 12).toUpperCase()
      : `${Date.now()}`;
  return `BC-${value}`;
}

/** Looks up one product by its exact barcode value. */
export async function lookupProductByCode(code: string): Promise<ScannedProduct> {
  const normalized = normalizeScanCode(code);
  if (!normalized) throw new Error("Scan or enter a barcode");
  const res = await api.get("/products/lookup", { params: { code: normalized } });
  return res.data.data as ScannedProduct;
}
