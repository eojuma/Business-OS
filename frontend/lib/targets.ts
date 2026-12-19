import { centsToMajor, majorToCents } from "./pricing";

export type TargetScope = "business" | "product" | "category";
export type TargetStatus = "in_progress" | "threshold_reached" | "achieved";

export interface SalesTarget {
  id: string;
  month: string;
  scope: TargetScope;
  product_id?: string;
  product_name?: string;
  category?: string;
  target_amount: number;
  alert_threshold_percent: number;
  actual_amount: number;
  remaining_amount: number;
  progress_percent: number;
  threshold_reached: boolean;
  achieved: boolean;
  status: TargetStatus;
  created_at: string;
  updated_at: string;
}

export interface TargetProductOption {
  id: string;
  name: string;
  category?: string;
}

const MONTH_PATTERN = /^(\d{4})-(0[1-9]|1[0-2])$/;
const MONTH_NAMES = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December",
];

/** Returns the UTC calendar month in YYYY-MM, matching the backend default. */
export function currentTargetMonth(now: Date = new Date()): string {
  return `${now.getUTCFullYear()}-${String(now.getUTCMonth() + 1).padStart(2, "0")}`;
}

/** Formats YYYY-MM for display without timezone conversion. */
export function formatTargetMonth(month: string): string {
  const match = MONTH_PATTERN.exec((month || "").trim());
  if (!match) return month || "—";
  const monthIndex = Number(match[2]) - 1;
  return `${MONTH_NAMES[monthIndex]} ${match[1]}`;
}

/** Returns a short human label for the target scope. */
export function targetLabel(target: Pick<SalesTarget, "scope" | "product_name" | "category">): string {
  if (target.scope === "product") return target.product_name || "Product";
  if (target.scope === "category") {
    return target.category ? `Category: ${target.category}` : "Category";
  }
  return "All sales";
}

/** Returns a human label for a target status. */
export function targetStatusLabel(status: TargetStatus): string {
  if (status === "achieved") return "Achieved";
  if (status === "threshold_reached") return "Threshold reached";
  return "In progress";
}

/** Formats a progress percentage with at most two decimals. */
export function formatTargetPercent(percent: number): string {
  const value = Number.isFinite(percent) ? percent : 0;
  return `${value.toFixed(2).replace(/\.?0+$/, "") || "0"}%`;
}

/** Clamps progress width to the 0-100 range used by progress bars. */
export function progressBarWidth(percent: number): number {
  if (!Number.isFinite(percent) || percent <= 0) return 0;
  if (percent >= 100) return 100;
  return percent;
}

/** Converts a positive major-unit amount to integer cents, or null if invalid. */
export function targetAmountToCents(raw: string): number | null {
  const cents = majorToCents(raw);
  if (cents === null || cents <= 0) return null;
  return cents;
}

/** Formats integer cents as a major-unit input value. */
export function targetAmountInput(cents: number): string {
  return centsToMajor(cents);
}

/** Validates the create/update amount and threshold fields. */
export function validateTargetDraft(input: {
  amount: string;
  threshold: string;
}): { amountCents?: number; thresholdPercent?: number; error?: string } {
  const amountCents = targetAmountToCents(input.amount);
  if (amountCents === null) {
    return { error: "Enter a target amount greater than zero." };
  }
  if (input.threshold.trim() === "") {
    return { error: "Enter an alert threshold between 1 and 100%." };
  }
  const thresholdPercent = Number(input.threshold);
  if (!Number.isInteger(thresholdPercent) || thresholdPercent < 1 || thresholdPercent > 100) {
    return { error: "Alert threshold must be a whole number between 1 and 100%." };
  }
  return { amountCents, thresholdPercent };
}
