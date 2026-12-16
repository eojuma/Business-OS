export const SEARCH_ENTITIES = [
  "product",
  "customer",
  "supplier",
  "sale",
  "purchase",
] as const;

export type SearchEntity = (typeof SEARCH_ENTITIES)[number];

export type SearchResult = {
  type: SearchEntity;
  id: string;
  title: string;
  subtitle?: string;
  reference?: string;
  invoice_id?: string | null;
};

export const SEARCH_ENTITY_LABELS: Record<SearchEntity, string> = {
  product: "Product",
  customer: "Customer",
  supplier: "Supplier",
  sale: "Sale",
  purchase: "Purchase order",
};

export function isSearchEntity(value: unknown): value is SearchEntity {
  return (
    typeof value === "string" &&
    (SEARCH_ENTITIES as readonly string[]).includes(value)
  );
}

export function searchEntityLabel(entity: string): string {
  return isSearchEntity(entity) ? SEARCH_ENTITY_LABELS[entity] : "Record";
}

function query(value: string): string {
  return encodeURIComponent(value.trim());
}

/**
 * Case-insensitive substring match shared by pages that receive a `search`
 * deep link. A blank query matches everything so callers can filter
 * unconditionally.
 */
export function matchesSearch(
  values: Array<string | null | undefined>,
  search: string,
): boolean {
  const needle = search.trim().toLowerCase();
  if (!needle) return true;
  return values.some(
    (value) =>
      typeof value === "string" && value.toLowerCase().includes(needle),
  );
}

/**
 * Builds the destination for a search result. The server deliberately returns
 * entity data rather than URLs, so every route lives here where it can be
 * tested without rendering the command bar.
 */
export function searchResultHref(result: SearchResult): string {
  switch (result.type) {
    case "product":
      return `/dashboard/products?search=${query(result.title)}`;
    case "customer":
      return `/dashboard/customers?search=${query(result.title)}`;
    case "supplier":
      return `/dashboard/suppliers/${encodeURIComponent(result.id)}`;
    case "sale":
      if (result.invoice_id) {
        return `/dashboard/invoices/${encodeURIComponent(result.invoice_id)}`;
      }
      return `/dashboard/sales?tab=quotations&search=${query(
        result.reference || result.title,
      )}`;
    case "purchase":
      return `/dashboard/purchases?po_number=${query(
        result.reference || result.title,
      )}`;
    default:
      return "/dashboard";
  }
}
