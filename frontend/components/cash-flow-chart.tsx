"use client";

import { cashLinePath, forecastDate, weeklyNet, type ForecastPoint } from "@/lib/forecast";
import { formatMoney } from "@/components/app-shell";

type Props = {
  series: ForecastPoint[];
};

/** Lightweight SVG cash projection chart with weekly net bars. */
export function CashFlowChart({ series }: Props) {
  if (series.length === 0) {
    return <div className="flex h-56 items-center justify-center rounded-lg border border-dashed border-border text-sm text-muted">No forecast data yet.</div>;
  }
  const width = 720;
  const height = 220;
  const path = cashLinePath(series, width, height);
  const weekly = weeklyNet(series);
  const maxWeekly = Math.max(...weekly.map((week) => Math.abs(week.net)), 1);
  const first = series[0].closing_cash;
  const last = series[series.length - 1].closing_cash;

  return (
    <div className="space-y-4">
      <div className="overflow-x-auto rounded-lg border border-border-subtle bg-surface p-3">
        <svg viewBox={`0 0 ${width} ${height + 24}`} className="min-w-[560px] w-full" role="img" aria-label="Projected cash balance">
          <defs>
            <linearGradient id="cash-area" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="rgb(37 99 235)" stopOpacity="0.22" />
              <stop offset="100%" stopColor="rgb(37 99 235)" stopOpacity="0" />
            </linearGradient>
          </defs>
          <path d={`${path} L${width - 8},${height} L8,${height} Z`} fill="url(#cash-area)" />
          <path d={path} fill="none" stroke="rgb(37 99 235)" strokeWidth="2.5" strokeLinejoin="round" />
          <text x="8" y={height + 18} className="fill-muted" fontSize="11">{forecastDate(series[0].date)}</text>
          <text x={width - 8} y={height + 18} textAnchor="end" className="fill-muted" fontSize="11">{forecastDate(series[series.length - 1].date)}</text>
        </svg>
      </div>
      <div className="grid gap-4 lg:grid-cols-[1fr_1.2fr]">
        <div className="grid grid-cols-2 gap-3">
          <div className="rounded-lg border border-border-subtle p-3">
            <p className="text-xs text-muted">Opening</p>
            <p className="text-lg font-semibold">{formatMoney(first)}</p>
          </div>
          <div className="rounded-lg border border-border-subtle p-3">
            <p className="text-xs text-muted">Projected close</p>
            <p className={`text-lg font-semibold ${last < 0 ? "text-danger" : ""}`}>{formatMoney(last)}</p>
          </div>
        </div>
        <div className="rounded-lg border border-border-subtle p-3">
          <p className="mb-2 text-xs font-semibold uppercase tracking-wide text-muted">Weekly net movement</p>
          <div className="flex h-20 items-end gap-1">
            {weekly.map((week) => (
              <div key={week.label} className="group flex flex-1 flex-col items-center justify-end gap-1" title={`${week.label}: ${formatMoney(week.net)}`}>
                <div
                  className={`w-full max-w-5 rounded-sm ${week.net >= 0 ? "bg-primary-solid" : "bg-danger"}`}
                  style={{ height: `${Math.max(3, (Math.abs(week.net) / maxWeekly) * 72)}px` }}
                />
              </div>
            ))}
          </div>
          <div className="mt-1 flex justify-between text-[10px] text-subtle">
            <span>{weekly[0]?.label}</span>
            <span>{weekly[weekly.length - 1]?.label}</span>
          </div>
        </div>
      </div>
    </div>
  );
}
