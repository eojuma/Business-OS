export type CreditSignal = "ok" | "hold" | "over_limit";

export interface CreditCustomer {
  credit_limit: number;
  balance: number;
  credit_hold?: boolean;
}

export const AGING_BUCKETS = [
  { key: "current", label: "Current" },
  { key: "days_1_30", label: "1-30 days" },
  { key: "days_31_60", label: "31-60 days" },
  { key: "days_61_90", label: "61-90 days" },
  { key: "days_90_plus", label: "90+ days" },
] as const;

export type AgingBucketKey = (typeof AGING_BUCKETS)[number]["key"];

export function agingBucketLabel(key: AgingBucketKey): string {
  return AGING_BUCKETS.find((b) => b.key === key)?.label ?? key;
}

/** Whether a new credit amount would need an explicit override. */
export function creditSignal(customer: CreditCustomer, amount: number): CreditSignal {
  if (customer.credit_hold) return "hold";
  if (customer.balance + amount > customer.credit_limit) return "over_limit";
  return "ok";
}

export function needsCreditOverride(customer: CreditCustomer, amount: number): boolean {
  return creditSignal(customer, amount) !== "ok";
}

/** Days an invoice is past its due date (UTC calendar days), never negative. */
export function daysOverdue(dueDate: string | Date, now: Date = new Date()): number {
  const due = new Date(dueDate);
  if (Number.isNaN(due.getTime())) return 0;
  const day = 24 * 60 * 60 * 1000;
  const diff = Math.floor((now.getTime() - due.getTime()) / day);
  return diff > 0 ? diff : 0;
}
