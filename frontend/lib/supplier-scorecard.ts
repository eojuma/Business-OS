export type ScorecardPeriod = {
  from: string;
  to: string;
  months: number;
};

export type DeliveryScorecard = {
  evaluated_purchases: number;
  on_time: number;
  late: number;
  on_time_rate: number | null;
  average_days_late: number;
  pending: number;
};

export type PricePoint = {
  purchased_at: string;
  unit_cost: number;
  quantity: number;
};

export type ProductPriceHistory = {
  product_id: string;
  product_name: string;
  last_cost: number;
  average_cost: number;
  min_cost: number;
  max_cost: number;
  variance_pct: number | null;
  range_pct: number | null;
  purchase_count: number;
  points: PricePoint[];
};

export type PriceScorecard = {
  stability_score: number | null;
  products: ProductPriceHistory[];
};

export type QualityScorecard = {
  manual_rating: number | null;
  manual_note: string;
  ordered_units: number;
  rejected_units: number;
  accuracy_rate: number | null;
  score: number | null;
};

export type ScoreTrend = {
  month: string;
  delivered: number;
  on_time: number;
  on_time_rate: number | null;
  ordered_units: number;
  rejected_units: number;
  accuracy_rate: number | null;
};

export type SupplierScorecard = {
  supplier_id: string;
  supplier_name: string;
  period: ScorecardPeriod;
  overall_score: number | null;
  grade: string;
  delivery: DeliveryScorecard;
  price: PriceScorecard;
  quality: QualityScorecard;
  trends: ScoreTrend[];
};

export type ScoreTone = "success" | "warning" | "danger" | "muted";

/** Human label for a score percentage, or a neutral label when data is missing. */
export function scoreText(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return "No data";
  return `${value.toFixed(1)}%`;
}

/** Grade bucket used for colour cues. Missing data stays neutral. */
export function scoreTone(value: number | null | undefined): ScoreTone {
  if (value === null || value === undefined || Number.isNaN(value)) return "muted";
  if (value >= 85) return "success";
  if (value >= 70) return "warning";
  return "danger";
}

/** Short explanation of the scorecard grade letter. */
export function gradeLabel(grade: string): string {
  switch (grade) {
    case "A":
      return "Excellent";
    case "B":
      return "Reliable";
    case "C":
      return "Watch";
    case "D":
      return "At risk";
    default:
      return "Not rated";
  }
}

/** Formats a scorecard month (YYYY-MM) without shifting the day across zones. */
export function trendMonthLabel(month: string): string {
  const [year, rawMonth] = month.split("-");
  const index = Number(rawMonth) - 1;
  const labels = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  if (!year || !Number.isInteger(index) || index < 0 || index > 11) return month;
  return `${labels[index]} ${year}`;
}

/** Unit rejected share for a month, used by the trend table. */
export function trendRejectedShare(trend: ScoreTrend): string {
  if (trend.ordered_units <= 0) return "—";
  return `${trend.rejected_units} of ${trend.ordered_units}`;
}
