import type { Invoice } from "@/lib/invoices";
import type {
  BusinessBrandingSource,
  DeliveryNotePdfData,
  InvoicePdfData,
  PdfBranding,
  StockReportPdfData,
  StockReportLevel,
  StockReportProduct,
  StockReportPdfRow,
} from "./types";

export function toBranding(business: BusinessBrandingSource | null): PdfBranding {
  return {
    name: business?.name || "Business OS",
    phone: business?.phone,
    email: business?.email,
    address: business?.address,
    logoUrl: business?.logo_url,
    currency: business?.currency || "KES",
  };
}

export function buildInvoicePdfData(invoice: Invoice, business: BusinessBrandingSource | null): InvoicePdfData {
  const branding = toBranding(business);
  return {
    branding,
    invoiceNumber: invoice.invoice_number,
    issueDate: invoice.issue_date,
    dueDate: invoice.due_date,
    status: invoice.is_overdue ? "overdue" : invoice.status,
    customerName: invoice.customer?.name || "Walk-in customer",
    customerPhone: invoice.customer?.phone,
    customerEmail: invoice.customer?.email,
    lineItems: (invoice.line_items || []).map((item) => ({
      productName: item.product_name || "Item",
      quantity: item.quantity,
      unitPrice: item.unit_price,
      taxLabel: item.tax_amount > 0 ? `${item.tax_name || "VAT"} ${(item.tax_rate_bps / 100).toFixed(2)}%` : "—",
      amount: item.subtotal,
    })),
    subtotal: invoice.subtotal,
    taxAmount: invoice.tax_amount,
    discount: invoice.discount,
    total: invoice.total_amount,
    amountPaid: invoice.amount_paid,
    balance: invoice.remaining_balance,
  };
}

export function buildDeliveryNotePdfData(
  note: {
    delivery_id: string;
    source_type: string;
    source_id: string;
    status: string;
    carrier?: string;
    tracking_number?: string;
    dispatched_at?: string;
    delivered_at?: string;
    notes?: string;
    items?: { product_id: string; quantity: number }[];
  },
  products: { id: string; name: string }[],
  business: BusinessBrandingSource | null,
): DeliveryNotePdfData {
  const names = new Map(products.map((product) => [product.id, product.name]));
  return {
    branding: toBranding(business),
    deliveryId: note.delivery_id,
    sourceType: note.source_type,
    sourceReference: `${note.source_type.toUpperCase()} ${note.source_id.slice(0, 8).toUpperCase()}`,
    status: note.status,
    carrier: note.carrier,
    trackingNumber: note.tracking_number,
    dispatchedAt: note.dispatched_at || undefined,
    deliveredAt: note.delivered_at || undefined,
    notes: note.notes,
    items: (note.items || []).map((item) => ({
      productName: names.get(item.product_id) || "Product",
      quantity: item.quantity,
    })),
  };
}

export function buildStockReportPdfData(
  products: StockReportProduct[],
  levels: StockReportLevel[],
  locationName: string,
  business: BusinessBrandingSource | null,
): StockReportPdfData {
  const byProduct = new Map(levels.map((level) => [level.product_id, level]));
  const rows: StockReportPdfRow[] = products
    .map((product) => {
      const level = byProduct.get(product.id);
      const quantity = level?.quantity ?? 0;
      const threshold = level?.low_stock_threshold ?? 0;
      return {
        productName: product.name,
        code: product.barcode || product.sku || "",
        unit: product.unit,
        quantity,
        threshold,
        status: quantity <= threshold ? "Low" : "OK",
      } as StockReportPdfRow;
    })
    .sort((a, b) => a.productName.localeCompare(b.productName));
  return {
    branding: toBranding(business),
    locationName,
    generatedAt: new Date().toISOString(),
    rows,
    productCount: rows.length,
    totalUnits: rows.reduce((total, row) => total + row.quantity, 0),
    lowStockCount: rows.filter((row) => row.status === "Low").length,
  };
}
