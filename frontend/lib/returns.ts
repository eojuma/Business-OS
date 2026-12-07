export type RefundMethod = "cash" | "credit_note";

export interface ReturnableSaleLine {
  id: string;
  product_id: string;
  product_name?: string;
  quantity: number;
  returned_qty?: number;
  unit_price: number;
  subtotal: number;
}

export interface ReturnableSale {
  id: string;
  sale_type: string;
  customer_id?: string;
  customer_name?: string;
  total_amount: number;
  discount: number;
  created_at: string;
  line_items?: ReturnableSaleLine[];
}

export interface SaleReturnItem {
  id: string;
  product_id: string;
  product_name?: string;
  quantity: number;
  unit_price: number;
  net_amount: number;
}

export interface SaleReturn {
  id: string;
  sale_id: string;
  status: string;
  refund_method: RefundMethod;
  refund_amount: number;
  restock: boolean;
  note?: string;
  created_at: string;
  items?: SaleReturnItem[];
}

/** Quantity still available to return on a sold line. */
export function remainingReturnable(line: ReturnableSaleLine): number {
  const remaining = Number(line.quantity || 0) - Number(line.returned_qty || 0);
  return remaining > 0 ? remaining : 0;
}

/** Refund for a gross line value after applying the sale discount pro rata. */
export function proratedRefund(sale: Pick<ReturnableSale, "discount" | "total_amount">, gross: number): number {
  const subtotal = Number(sale.total_amount || 0) + Number(sale.discount || 0);
  if (subtotal <= 0 || !sale.discount || gross <= 0) return Math.max(0, Math.round(gross));
  const discount = Math.round((sale.discount * gross) / subtotal);
  return Math.max(0, Math.round(gross) - discount);
}

/** A credit note needs a customer to hold the credit. */
export function canCreditNote(sale: ReturnableSale): boolean {
  return Boolean(sale.customer_id);
}

export function refundMethodLabel(method: RefundMethod): string {
  return method === "credit_note" ? "Credit note" : "Cash refund";
}

/** Sales that can receive a return: completed (non-quotation) sales. */
export function isReturnableSale(sale: Pick<ReturnableSale, "sale_type">): boolean {
  return sale.sale_type !== "quotation";
}
