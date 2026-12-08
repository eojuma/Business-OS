import { createElement } from "react";
import { api } from "@/lib/api";
import type { Invoice } from "@/lib/invoices";
import { buildDeliveryNotePdfData, buildInvoicePdfData, buildStockReportPdfData } from "./document-data";
import type { BusinessBrandingSource, StockReportLevel, StockReportProduct } from "./types";

type DeliveryNoteInput = {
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
};

async function loadBusiness(): Promise<BusinessBrandingSource | null> {
  try {
    const res = await api.get("/business");
    return res.data.data || null;
  } catch {
    return null;
  }
}

function saveBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  URL.revokeObjectURL(url);
}

async function render(document: Parameters<typeof import("@react-pdf/renderer").pdf>[0]): Promise<Blob> {
  const { pdf } = await import("@react-pdf/renderer");
  return pdf(document).toBlob();
}

export async function downloadInvoicePdf(invoice: Invoice): Promise<void> {
  const [business, { InvoiceDocument }] = await Promise.all([loadBusiness(), import("./invoice-document")]);
  const data = buildInvoicePdfData(invoice, business);
  const blob = await render(createElement(InvoiceDocument, { data }) as never);
  saveBlob(blob, `${invoice.invoice_number}.pdf`);
}

export async function downloadDeliveryNotePdf(note: DeliveryNoteInput): Promise<void> {
  const [business, productsRes, { DeliveryNoteDocument }] = await Promise.all([
    loadBusiness(),
    api.get("/products"),
    import("./delivery-note-document"),
  ]);
  const data = buildDeliveryNotePdfData(note, productsRes.data.data || [], business);
  const blob = await render(createElement(DeliveryNoteDocument, { data }) as never);
  saveBlob(blob, `delivery-${note.delivery_id.slice(0, 8)}.pdf`);
}

export async function downloadStockReportPdf(
  products: StockReportProduct[],
  levels: StockReportLevel[],
  locationName: string,
): Promise<void> {
  const [business, { StockReportDocument }] = await Promise.all([loadBusiness(), import("./stock-report-document")]);
  const data = buildStockReportPdfData(products, levels, locationName, business);
  const blob = await render(createElement(StockReportDocument, { data }) as never);
  saveBlob(blob, `stock-report-${new Date().toISOString().slice(0, 10)}.pdf`);
}
