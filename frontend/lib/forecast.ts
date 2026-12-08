export type ForecastPoint = {
  date: string;
  inflow: number;
  outflow: number;
  net: number;
  closing_cash: number;
};

export type ForecastSummary = {
  days: number;
  inflow: number;
  outflow: number;
  net: number;
  closing_cash: number;
};

export type ForecastReceivable = {
  ID: string;
  Reference: string;
  Counterparty: string;
  DueDate: string;
  Amount: number;
  Overdue: boolean;
};

export type ForecastPayable = ForecastReceivable;

export type ForecastRecurring = {
  category: string;
  monthly_amount: number;
  historical_total: number;
  lookback_days: number;
  projected_amount: number;
};

export type CashFlowForecast = {
  opening_cash: number;
  generated_at: string;
  horizon_days: number;
  lookback_days: number;
  confidence: string;
  confidence_notes: string[];
  assumptions: string[];
  series: ForecastPoint[];
  summaries: ForecastSummary[];
  receivables: ForecastReceivable[];
  payables: ForecastPayable[];
  recurring_costs: ForecastRecurring[];
};

export function forecastLabel(confidence: string): string {
  switch (confidence) {
    case "high":
      return "High confidence";
    case "medium":
      return "Medium confidence";
    default:
      return "Low confidence";
  }
}

export function forecastDate(value: string): string {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return date.toLocaleDateString("en-KE", { month: "short", day: "numeric" });
}

/** Returns a scaled SVG path for the projected cash line. */
export function cashLinePath(series: ForecastPoint[], width: number, height: number, padding = 8): string {
  if (series.length === 0) return "";
  const values = series.map((point) => point.closing_cash);
  const min = Math.min(...values);
  const max = Math.max(...values);
  const span = Math.max(1, max - min);
  const usableWidth = Math.max(1, width - padding * 2);
  const usableHeight = Math.max(1, height - padding * 2);
  return series
    .map((point, index) => {
      const x = padding + (index / Math.max(1, series.length - 1)) * usableWidth;
      const y = padding + (1 - (point.closing_cash - min) / span) * usableHeight;
      return `${index === 0 ? "M" : "L"}${x.toFixed(2)},${y.toFixed(2)}`;
    })
    .join(" ");
}

export function weeklyNet(series: ForecastPoint[]): { label: string; net: number }[] {
  const points: { label: string; net: number }[] = [];
  for (let index = 0; index < series.length; index += 7) {
    const week = series.slice(index, index + 7);
    points.push({
      label: forecastDate(week[0].date),
      net: week.reduce((total, point) => total + point.net, 0),
    });
  }
  return points;
}
