export type QuotationStatus = "draft" | "sent" | "accepted" | "expired";

export interface Quotation {
  id: string;
  sale_type: string;
  status?: string;
  effective_status?: string;
  valid_until?: string;
  customer_id?: string;
  customer_name?: string;
  total_amount: number;
  discount: number;
  created_at: string;
  converted_sale_id?: string;
  source_quotation_id?: string;
  invoice?: { invoice_number: string; due_date: string };
}

const STATUS_LABELS: Record<QuotationStatus, string> = {
  draft: "Draft",
  sent: "Sent",
  accepted: "Accepted",
  expired: "Expired",
};

/** Resolves the stored status plus validity into an effective status. */
export function effectiveStatus(quotation: Quotation, now: Date = new Date()): QuotationStatus {
  const raw = (quotation.effective_status || quotation.status || "draft").toLowerCase();
  if (raw === "accepted" || raw === "expired") return raw;
  if (quotation.valid_until) {
    const until = new Date(quotation.valid_until).getTime();
    if (Number.isFinite(until) && until < now.getTime()) return "expired";
  }
  return raw === "sent" ? "sent" : "draft";
}

export function statusLabel(status: QuotationStatus): string {
  return STATUS_LABELS[status];
}

export function statusClass(status: QuotationStatus): string {
  switch (status) {
    case "accepted":
      return "bg-success-soft text-success";
    case "sent":
      return "bg-primary-soft text-primary-hover";
    case "expired":
      return "bg-danger-soft text-danger";
    default:
      return "bg-hover text-muted";
  }
}

/** A quotation can be converted unless it was already converted or expired. */
export function canConvert(quotation: Quotation, now: Date = new Date()): boolean {
  if (quotation.converted_sale_id) return false;
  return effectiveStatus(quotation, now) !== "expired";
}

/** Allowed forward transition from the current effective status. */
export function nextStatuses(quotation: Quotation, now: Date = new Date()): QuotationStatus[] {
  switch (effectiveStatus(quotation, now)) {
    case "draft":
      return ["sent"];
    case "sent":
      return ["accepted"];
    default:
      return [];
  }
}

export function canTransition(from: QuotationStatus, to: QuotationStatus): boolean {
  return (from === "draft" && to === "sent") || (from === "sent" && to === "accepted");
}
