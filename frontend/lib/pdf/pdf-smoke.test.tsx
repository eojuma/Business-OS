// @vitest-environment node
import { createElement } from "react";
import { renderToBuffer } from "@react-pdf/renderer";
import { describe, expect, it } from "vitest";
import { InvoiceDocument } from "./invoice-document";
import { DeliveryNoteDocument } from "./delivery-note-document";
import { StockReportDocument } from "./stock-report-document";
import { buildDeliveryNotePdfData, buildInvoicePdfData, buildStockReportPdfData } from "./document-data";
import type { Invoice } from "@/lib/invoices";

const business = { name: "Acme", currency: "KES" };
const invoice: Invoice = {
  id: "s1", sale_id: "s1", invoice_number: "INV-1", status: "unpaid",
  issue_date: "2026-12-01", due_date: "2026-12-31", subtotal: 1000, discount: 0,
  tax_amount: 0, total_amount: 1000, amount_paid: 0, remaining_balance: 1000, is_overdue: false,
  customer: { id: "c1", name: "Customer" },
};

describe("PDF rendering", () => {
  it("renders invoice, delivery note and stock report PDFs", async () => {
    const invoiceBuffer = await renderToBuffer(createElement(InvoiceDocument, { data: buildInvoicePdfData(invoice, business) }) as never);
    const deliveryBuffer = await renderToBuffer(createElement(DeliveryNoteDocument, {
      data: buildDeliveryNotePdfData({ delivery_id: "d1", source_type: "sale", source_id: "s1", status: "pending", items: [] }, [], business),
    }) as never);
    const stockBuffer = await renderToBuffer(createElement(StockReportDocument, {
      data: buildStockReportPdfData([{ id: "p1", name: "Cement", unit: "bag" }], [{ product_id: "p1", quantity: 3, low_stock_threshold: 2 }], "Main store", business),
    }) as never);
    for (const buffer of [invoiceBuffer, deliveryBuffer, stockBuffer]) {
      expect(buffer.length).toBeGreaterThan(100);
      expect(buffer.subarray(0, 4).toString()).toBe("%PDF");
    }
  });
});
