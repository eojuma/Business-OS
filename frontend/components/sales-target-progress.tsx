"use client";

import { useEffect, useState } from "react";
import { AlertTriangle, CheckCircle2, Target } from "lucide-react";
import { api } from "@/lib/api";
import { formatMoney } from "@/components/app-shell";
import {
  currentTargetMonth,
  formatTargetMonth,
  formatTargetPercent,
  progressBarWidth,
  targetLabel,
  targetStatusLabel,
  type SalesTarget,
  type TargetStatus,
} from "@/lib/targets";

type StatusTone = {
  badge: string;
  bar: string;
  icon: typeof Target;
};

const STATUS_TONES: Record<TargetStatus, StatusTone> = {
  achieved: {
    badge: "bg-primary-soft text-primary",
    bar: "bg-primary-solid",
    icon: CheckCircle2,
  },
  threshold_reached: {
    badge: "bg-warning-soft text-warning-strong",
    bar: "bg-warning",
    icon: AlertTriangle,
  },
  in_progress: {
    badge: "bg-surface-muted text-muted",
    bar: "bg-primary-solid",
    icon: Target,
  },
};

/** Shows monthly sales-target progress against net revenue actuals. */
export function SalesTargetProgress({ className = "" }: { className?: string }) {
  const [targets, setTargets] = useState<SalesTarget[]>([]);
  const [month, setMonth] = useState(currentTargetMonth());
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    setLoading(true);
    api
      .get("/sales-targets")
      .then((res) => {
        if (!active) return;
        const rows: SalesTarget[] = res.data.data || [];
        setTargets(rows);
        if (rows[0]?.month) setMonth(rows[0].month);
        setError("");
      })
      .catch((e) => {
        if (!active) return;
        setError(e.response?.data?.error || "Unable to load sales targets");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  if (loading) {
    return (
      <section className={`panel p-5 ${className}`}>
        <p className="eyebrow">Sales targets</p>
        <h2 className="mt-1 text-lg font-bold">Monthly progress</h2>
        <p className="mt-3 text-sm text-muted">Loading sales targets…</p>
      </section>
    );
  }

  if (error) {
    return (
      <section className={`panel p-5 ${className}`}>
        <p className="eyebrow">Sales targets</p>
        <h2 className="mt-1 text-lg font-bold">Monthly progress</h2>
        <p className="mt-3 rounded-lg bg-danger-soft p-3 text-sm text-danger">{error}</p>
      </section>
    );
  }

  return (
    <section className={`panel p-5 ${className}`}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p className="eyebrow">Sales targets</p>
          <h2 className="mt-1 text-lg font-bold">Monthly progress</h2>
          <p className="mt-1 text-sm text-muted">
            {formatTargetMonth(month)} net revenue against business-wide targets.
          </p>
        </div>
        <span className="rounded-lg bg-primary-soft p-2.5 text-primary">
          <Target size={18} />
        </span>
      </div>

      {targets.length === 0 ? (
        <p className="mt-4 text-sm text-muted">
          No sales targets set for {formatTargetMonth(month)} yet.
        </p>
      ) : (
        <div className="mt-5 grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {targets.map((target) => {
            const tone = STATUS_TONES[target.status] || STATUS_TONES.in_progress;
            const StatusIcon = tone.icon;
            return (
              <div key={target.id} className="rounded-lg border border-border-subtle p-4">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <p className="truncate text-sm font-semibold">{targetLabel(target)}</p>
                    <p className="mt-0.5 text-xs text-muted">
                      {formatMoney(target.actual_amount)} of {formatMoney(target.target_amount)}
                    </p>
                  </div>
                  <span
                    className={`inline-flex shrink-0 items-center gap-1 rounded-full px-2.5 py-1 text-xs font-bold ${tone.badge}`}
                  >
                    <StatusIcon size={13} />
                    {targetStatusLabel(target.status)}
                  </span>
                </div>
                <div className="mt-4 h-2 rounded-full bg-surface-muted">
                  <div
                    className={`h-2 rounded-full ${tone.bar}`}
                    style={{ width: `${progressBarWidth(target.progress_percent)}%` }}
                  />
                </div>
                <div className="mt-2 flex items-center justify-between text-xs text-muted">
                  <span>{formatTargetPercent(target.progress_percent)} reached</span>
                  <span>
                    {target.achieved
                      ? "Target achieved"
                      : `${formatMoney(target.remaining_amount)} remaining`}
                  </span>
                </div>
                <p className="mt-2 text-xs text-subtle">
                  Alert threshold {target.alert_threshold_percent}%
                </p>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
