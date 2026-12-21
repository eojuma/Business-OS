import type { Product, SaleItemInput, SaleType, StockLevel } from "./schemas";

export type InventoryRow = {
  product: Product;
  quantity: number;
  lowStockThreshold: number;
  lowStock: boolean;
  locations: number;
};

export type InventorySummary = {
  quantity: number;
  lowStockThreshold: number;
  lowStock: boolean;
  locations: number;
};

/** Aggregates stock levels for one product across locations. */
export function summarizeStock(levels: ReadonlyArray<StockLevel>): InventorySummary {
  if (levels.length === 0) {
    return { quantity: 0, lowStockThreshold: 0, lowStock: false, locations: 0 };
  }
  let quantity = 0;
  let lowStockThreshold = Number.POSITIVE_INFINITY;
  let lowStock = false;
  for (const level of levels) {
    quantity += level.quantity;
    lowStockThreshold = Math.min(lowStockThreshold, level.low_stock_threshold);
    if (level.quantity <= level.low_stock_threshold) lowStock = true;
  }
  return {
    quantity,
    lowStockThreshold,
    lowStock,
    locations: levels.length,
  };
}

/** Joins the product catalogue with inventory levels and low-stock flags. */
export function mergeInventory(
  products: ReadonlyArray<Product>,
  levels: ReadonlyArray<StockLevel>,
): InventoryRow[] {
  const byProduct = new Map<string, StockLevel[]>();
  for (const level of levels) {
    const list = byProduct.get(level.product_id) ?? [];
    list.push(level);
    byProduct.set(level.product_id, list);
  }
  return products.map((product) => {
    const summary = summarizeStock(byProduct.get(product.id) ?? []);
    return { product, ...summary };
  });
}

/** Case-insensitive product search across name, category, SKU and barcode. */
export function matchesProductSearch(product: Product, query: string): boolean {
  const needle = query.trim().toLowerCase();
  if (!needle) return true;
  return [product.name, product.category, product.sku ?? "", product.barcode ?? ""].some(
    (value) => value.toLowerCase().includes(needle),
  );
}

export function filterInventory(rows: ReadonlyArray<InventoryRow>, query: string): InventoryRow[] {
  return rows.filter((row) => matchesProductSearch(row.product, query));
}

export type CartLine = {
  productId: string;
  quantity: number;
};

export type CartLineView = {
  product: Product;
  quantity: number;
  subtotal: number;
};

/** Displays cart lines with catalogue prices; the backend remains authoritative. */
export function cartLinesView(
  lines: ReadonlyArray<CartLine>,
  products: ReadonlyArray<Product>,
): CartLineView[] {
  const byId = new Map(products.map((product) => [product.id, product]));
  return lines.flatMap((line) => {
    const product = byId.get(line.productId);
    if (!product) return [];
    return [
      {
        product,
        quantity: line.quantity,
        subtotal: product.price * line.quantity,
      },
    ];
  });
}

export function cartSubtotal(lines: ReadonlyArray<CartLineView>): number {
  return lines.reduce((sum, line) => sum + line.subtotal, 0);
}

export function buildSaleRequest(input: {
  saleType: SaleType;
  lines: ReadonlyArray<CartLine>;
  customerId?: string;
  locationId?: string;
  note?: string;
}) {
  const request: {
    sale_type: SaleType;
    customer_id?: string;
    location_id?: string;
    note?: string;
    items: SaleItemInput[];
  } = {
    sale_type: input.saleType,
    items: input.lines.map((line) => ({
      product_id: line.productId,
      quantity: line.quantity,
    })),
  };
  if (input.customerId) request.customer_id = input.customerId;
  if (input.locationId) request.location_id = input.locationId;
  if (input.note && input.note.trim()) request.note = input.note.trim();
  return request;
}

/** Validates a whole-number quantity entry and returns null when invalid. */
export function parsePositiveInteger(raw: string): number | null {
  const trimmed = raw.trim();
  if (!/^\d+$/.test(trimmed)) return null;
  const value = Number(trimmed);
  if (!Number.isSafeInteger(value) || value <= 0) return null;
  return value;
}

export const MOVEMENT_LABELS: Record<string, string> = {
  restock: "Restock",
  sale: "Sale",
  adjustment: "Adjustment",
  return: "Return",
  transfer_in: "Transfer in",
  transfer_out: "Transfer out",
};

export function movementLabel(type: string): string {
  return MOVEMENT_LABELS[type] ?? type;
}
