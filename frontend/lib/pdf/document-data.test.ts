import { describe, expect, it } from "vitest";
import { buildDeliveryNotePdfData, buildInvoicePdfData, buildStockReportPdfData, toBranding } from "./document-data";
import type { Invoice } from "@/lib/invoices";

const business = {
  name: "Acme Hardware",
  phone: "0700 000 000",
  email: "shop@acme.test",
  address: "1 Main Street",
  logo_url: "https://example.com/logo.png",
  currency: "KES",
};

const invoice: Invoice = {
  id: "sale-1",
  sale_id: "sale-1",
  invoice_number: "INV-2026-0001",
  status: "partial",
  issue_date: "2026-12-01T00:00:00Z",
  due_date: "2026-12-31T00:00:00Z",
  subtotal: 1160,
  discount: 100,
  tax_amount: 160,
  total_amount: 1060,
  amount_paid: 500,
  remaining_balance: 560,
  is_overdue: false,
  customer: { id: "c1", name: "Jane Customer", phone: "0711", email: "jane@test" },
  line_items: [
    { id: "l1", product_id: "p1", product_name: "Cement", quantity: 1, unit_price: 1000, subtotal: 1160, net_amount: 1000, tax_amount: 160, tax_name: "VAT", tax_rate_bps: 1600, tax_inclusive: false },
  ],
};

describe("PDF document data", () => {
  it("builds branded invoice totals and layout-critical fields", () => {
    expect(toBranding(business).name).toBe("Acme Hardware");
    const data = buildInvoicePdfData(invoice, business);
    expect(data).toMatchObject({
      invoiceNumber: "INV-2026-0001",
      customerName: "Jane Customer",
      subtotal: 1160,
      taxAmount: 160,
      discount: 100,
      total: 1060,
      amountPaid: 500,
      balance: 560,
    });
    expect(data.lineItems[0]).toMatchObject({ productName: "Cement", amount: 1160, taxLabel: "VAT 16.00%" });
  });

  it("builds delivery note items with product names", () => {
    const data = buildDeliveryNotePdfData(
      { delivery_id: "d1", source_type: "sale", source_id: "s1", status: "dispatched", carrier: "Courier", items: [{ product_id: "p1", quantity: 3 }] },
      [{ id: "p1", name: "Cement" }],
      business,
    );
    expect(data.items).toEqual([{ productName: "Cement", quantity: 3 }]);
    expect(data.sourceReference).toContain("SALE");
    expect(data.branding.name).toBe("Acme Hardware");
  });

  it("builds stock report totals and low-stock status", () => {
    const data = buildStockReportPdfData(
      [{ id: "p1", name: "Cement", unit: "bag", barcode: "BC-1" }, { id: "p2", name: "Nails", unit: "kg" }],
      [{ product_id: "p1", quantity: 2, low_stock_threshold: 5 }, { product_id: "p2", quantity: 20, low_stock_threshold: 5 }],
      "Main store",
      business,
    );
    expect(data.productCount).toBe(2);
    expect(data.totalUnits).toBe(22);
    expect(data.lowStockCount).toBe(1);
    expect(data.rows[0]).toMatchObject({ productName: "Cement", code: "BC-1", status: "Low" });
  });
});
