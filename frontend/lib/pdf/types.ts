export type BusinessBrandingSource = {
  name?: string;
  phone?: string;
  email?: string;
  address?: string;
  logo_url?: string;
  currency?: string;
};

export type PdfBranding = {
  name: string;
  phone?: string;
  email?: string;
  address?: string;
  logoUrl?: string;
  currency?: string;
};

export type InvoicePdfLine = {
  productName: string;
  quantity: number;
  unitPrice: number;
  taxLabel: string;
  amount: number;
};

export type InvoicePdfData = {
  branding: PdfBranding;
  invoiceNumber: string;
  issueDate: string;
  dueDate: string;
  status: string;
  customerName: string;
  customerPhone?: string;
  customerEmail?: string;
  lineItems: InvoicePdfLine[];
  subtotal: number;
  taxAmount: number;
  discount: number;
  total: number;
  amountPaid: number;
  balance: number;
};

export type DeliveryNotePdfItem = {
  productName: string;
  quantity: number;
};

export type DeliveryNotePdfData = {
  branding: PdfBranding;
  deliveryId: string;
  sourceType: string;
  sourceReference: string;
  status: string;
  carrier?: string;
  trackingNumber?: string;
  dispatchedAt?: string;
  deliveredAt?: string;
  notes?: string;
  items: DeliveryNotePdfItem[];
};

export type StockReportProduct = {
  id: string;
  name: string;
  unit: string;
  sku?: string;
  barcode?: string;
};

export type StockReportLevel = {
  product_id: string;
  quantity: number;
  low_stock_threshold: number;
};

export type StockReportPdfRow = {
  productName: string;
  code: string;
  unit: string;
  quantity: number;
  threshold: number;
  status: "Low" | "OK";
};

export type StockReportPdfData = {
  branding: PdfBranding;
  locationName: string;
  generatedAt: string;
  rows: StockReportPdfRow[];
  productCount: number;
  totalUnits: number;
  lowStockCount: number;
};
