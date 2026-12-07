"use client";

import { useEffect, useState } from "react";
import { AlertCircle, RefreshCw } from "lucide-react";
import { api } from "@/lib/api";
import { formatMoney } from "@/components/app-shell";

const buckets = [
  { key: "current", label: "Current", description: "Not overdue" },
  { key: "days_1_30", label: "1–30 days", description: "1 to 30 days overdue" },
  { key: "days_31_60", label: "31–60 days", description: "31 to 60 days overdue" },
  { key: "days_61_90", label: "61–90 days", description: "61 to 90 days overdue" },
  { key: "days_90_plus", label: "90+ days", description: "More than 90 days overdue" },
] as const;

type Bucket = (typeof buckets)[number]["key"];

type AgingCustomer = {
  invoice_id: string;
  customer_id: string;
  customer_name: string;
  remaining: number;
  due_date: string;
  days_overdue: number;
};

type AgingReport = Record<Bucket, AgingCustomer[]> & {
  as_of: string;
  totals: Record<Bucket, number>;
};

function formatDate(value: string): string {
  return new Date(value).toLocaleDateString("en-KE", {
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  });
}

export function CustomerAgingReport({ initialAsOf }: { initialAsOf?: string | null }) {
  const [asOf, setAsOf] = useState(() => initialAsOf || new Date().toISOString().slice(0, 10));
  const [report, setReport] = useState<AgingReport | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [reload, setReload] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError("");
    setReport(null);
    api
      .get("/customers/aging", {
        params: { as_of: `${asOf}T00:00:00Z` },
        signal: controller.signal,
      })
      .then((response) => {
        if (!controller.signal.aborted) setReport(response.data.data);
      })
      .catch((e: unknown) => {
        if (controller.signal.aborted) return;
        const failure = e as { response?: { data?: { error?: string } } };
        setError(failure.response?.data?.error || "Could not load the receivables aging report.");
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [asOf, reload]);

  return (
    <section aria-label="Receivables aging report" className="space-y-6">
      <div className="panel flex flex-col gap-4 p-5 sm:flex-row sm:items-end sm:justify-between">
        <div className="max-w-2xl">
          <h2 className="text-lg font-semibold">Receivables aging</h2>
          <p className="mt-1 text-sm text-muted">
            Open customer invoices aged against their due dates. Dates and overdue days use UTC.
          </p>
        </div>
        <div className="flex flex-wrap items-end gap-3">
          <label className="text-sm font-medium">
            As of date (UTC)
            <input
              type="date"
              className="field mt-1"
              value={asOf}
              onChange={(event) => setAsOf(event.target.value)}
            />
          </label>
          <button type="button" className="btn-secondary" onClick={() => setReload((v) => v + 1)} disabled={loading}>
            <RefreshCw size={15} /> Refresh
          </button>
        </div>
      </div>

      {loading ? (
        <div className="panel p-10 text-center text-muted" role="status">Loading aging report…</div>
      ) : error ? (
        <div className="panel p-8 text-center" role="alert">
          <AlertCircle className="mx-auto text-danger" aria-hidden="true" />
          <p className="mt-3 text-sm">{error}</p>
          <button type="button" className="btn-secondary mt-4" onClick={() => setReload((v) => v + 1)}>Try again</button>
        </div>
      ) : report && (
        <>
          <p className="text-sm text-muted">Aged as of {formatDate(report.as_of)} (UTC)</p>
          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
            {buckets.map((bucket) => (
              <a key={bucket.key} href={`#recv-aging-${bucket.key}`} className="min-w-0 rounded-xl border border-border p-4">
                <p className="text-sm font-semibold">{bucket.label}</p>
                <p className="mt-2 break-words text-xl font-bold">{formatMoney(report.totals[bucket.key])}</p>
                <p className="mt-1 text-xs text-muted">
                  {report[bucket.key].length} invoice{report[bucket.key].length === 1 ? "" : "s"}
                </p>
              </a>
            ))}
          </div>
          {buckets.map((bucket) => (
            <section key={bucket.key} id={`recv-aging-${bucket.key}`} className="panel overflow-hidden">
              <div className="border-b border-border-subtle px-5 py-3">
                <h3 className="font-semibold">{bucket.label}</h3>
                <p className="text-xs text-muted">{bucket.description}</p>
              </div>
              <div className="overflow-x-auto">
                <table className="w-full min-w-[520px] text-left text-sm">
                  <thead className="bg-surface-muted text-xs uppercase text-muted">
                    <tr>
                      <th scope="col" className="px-5 py-3">Customer</th>
                      <th scope="col" className="px-5 py-3">Due date (UTC)</th>
                      <th scope="col" className="px-5 py-3 text-right">Days overdue</th>
                      <th scope="col" className="px-5 py-3 text-right">Outstanding</th>
                    </tr>
                  </thead>
                  <tbody>
                    {report[bucket.key].length === 0 ? (
                      <tr><td colSpan={4} className="px-5 py-5 text-muted">No invoices in this bucket.</td></tr>
                    ) : (
                      report[bucket.key].map((row) => (
                        <tr key={row.invoice_id} className="border-t border-border-subtle">
                          <td className="px-5 py-4 font-medium">{row.customer_name}</td>
                          <td className="px-5 py-4 text-muted">{formatDate(row.due_date)}</td>
                          <td className="px-5 py-4 text-right tabular-nums">{row.days_overdue}</td>
                          <td className="px-5 py-4 text-right font-medium tabular-nums">{formatMoney(row.remaining)}</td>
                        </tr>
                      ))
                    )}
                  </tbody>
                </table>
              </div>
            </section>
          ))}
        </>
      )}
    </section>
  );
}
