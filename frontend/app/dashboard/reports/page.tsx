"use client";

import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { useLocations } from "@/hooks/useLocations";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";

interface DailySummary {
  date: string;
  total_revenue: number; // cents
  sale_count: number;
}

interface TaxRateSummary {
  tax_rate_id?: string;
  tax_name: string;
  rate_bps: number;
  tax_amount: number;
}

interface TaxSummary {
  from: string;
  to: string;
  output_tax: number;
  input_tax: number;
  withholding_tax: number;
  net_vat_payable: number;
  output_by_rate: TaxRateSummary[];
  input_by_rate: TaxRateSummary[];
}

function formatMoney(cents: number): string {
  return (Number(cents || 0) / 100).toFixed(2);
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString("en-KE", {
    weekday: "short",
    month: "short",
    day: "numeric",
  });
}

function rateLabel(rateBps: number): string {
  return `${(Number(rateBps || 0) / 100).toFixed(2)}%`;
}

/** Daily sales and periodic tax summary for roles with reporting access. */
export default function ReportsPage() {
  const { can } = usePermissions();
  const { selectedId } = useLocations();
  const canView = can(PERMISSIONS.reportsRead);
  const [summaries, setSummaries] = useState<DailySummary[]>([]);
  const [tax, setTax] = useState<TaxSummary | null>(null);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [loading, setLoading] = useState(true);
  const [taxLoading, setTaxLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!canView) {
      setLoading(false);
      setTaxLoading(false);
      return;
    }
    api
      .get("/reports/daily-sales", { params: selectedId ? { location_id: selectedId } : {} })
      .then((res) => setSummaries(res.data.data || []))
      .catch((err) => setError(err.response?.data?.error || "Failed to load report"))
      .finally(() => setLoading(false));
  }, [canView, selectedId]);

  useEffect(() => {
    if (!canView) return;
    const params: Record<string, string> = {};
    if (from) params.from = from;
    if (to) params.to = to;
    if (selectedId) params.location_id = selectedId;
    setTaxLoading(true);
    api
      .get("/reports/tax-summary", { params })
      .then((res) => setTax(res.data.data || null))
      .catch((err) => setError(err.response?.data?.error || "Failed to load tax summary"))
      .finally(() => setTaxLoading(false));
  }, [canView, from, to, selectedId]);

  const totalRevenue = summaries.reduce((sum, s) => sum + s.total_revenue, 0);
  const totalSales = summaries.reduce((sum, s) => sum + s.sale_count, 0);

  if (!canView) return <div className="panel p-6 text-sm text-muted">Your role does not have access to reports.</div>;
  if (loading) return <main className="p-8">Loading report...</main>;

  return (
    <main className="min-h-screen p-8">
      <h1 className="mb-2 text-2xl font-semibold">Reports</h1>
      <p className="mb-6 text-sm text-muted">Daily sales and periodic tax summary.</p>

      {error && <p className="mb-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{error}</p>}

      <section className="mb-10">
        <h2 className="mb-2 text-lg font-semibold">Daily sales</h2>
        <p className="mb-4 text-sm text-muted">Last 30 days</p>

        <div className="mb-6 grid max-w-2xl gap-4 sm:grid-cols-2">
          <div className="rounded-lg border border-border-subtle p-4">
            <p className="text-sm text-muted">Total Revenue</p>
            <p className="text-2xl font-semibold">KSh {formatMoney(totalRevenue)}</p>
          </div>
          <div className="rounded-lg border border-border-subtle p-4">
            <p className="text-sm text-muted">Total Sales</p>
            <p className="text-2xl font-semibold">{totalSales}</p>
          </div>
        </div>

        {summaries.length === 0 ? (
          <p className="text-muted">No sales recorded in this period yet.</p>
        ) : (
          <table className="w-full max-w-2xl border-collapse text-left">
            <thead>
              <tr className="border-b border-border-subtle text-sm text-muted">
                <th className="py-2">Date</th>
                <th className="py-2 text-right">Sales</th>
                <th className="py-2 text-right">Revenue</th>
              </tr>
            </thead>
            <tbody>
              {summaries.map((s) => (
                <tr key={s.date} className="border-b border-border-subtle">
                  <td className="py-2">{formatDate(s.date)}</td>
                  <td className="py-2 text-right">{s.sale_count}</td>
                  <td className="py-2 text-right">KSh {formatMoney(s.total_revenue)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>

      <section className="panel p-5">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <div>
            <p className="eyebrow">Statutory</p>
            <h2 className="mt-1 text-lg font-bold">Tax summary</h2>
          </div>
          <div className="flex flex-wrap gap-3">
            <label className="text-xs font-semibold text-muted">
              From
              <input type="date" className="field mt-1" value={from} onChange={(e) => setFrom(e.target.value)} />
            </label>
            <label className="text-xs font-semibold text-muted">
              To
              <input type="date" className="field mt-1" value={to} onChange={(e) => setTo(e.target.value)} />
            </label>
          </div>
        </div>

        {taxLoading ? (
          <p className="mt-5 text-sm text-muted">Loading tax summary…</p>
        ) : !tax ? (
          <p className="mt-5 text-sm text-muted">No tax data available.</p>
        ) : (
          <>
            <div className="mt-5 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
              <div className="rounded-lg border border-border-subtle p-4">
                <p className="text-sm text-muted">Output VAT</p>
                <p className="text-xl font-semibold">KSh {formatMoney(tax.output_tax)}</p>
              </div>
              <div className="rounded-lg border border-border-subtle p-4">
                <p className="text-sm text-muted">Input VAT</p>
                <p className="text-xl font-semibold">KSh {formatMoney(tax.input_tax)}</p>
              </div>
              <div className="rounded-lg border border-border-subtle p-4">
                <p className="text-sm text-muted">Withholding</p>
                <p className="text-xl font-semibold">KSh {formatMoney(tax.withholding_tax)}</p>
              </div>
              <div className="rounded-lg border border-border-subtle p-4">
                <p className="text-sm text-muted">Net VAT payable</p>
                <p className="text-xl font-semibold">KSh {formatMoney(tax.net_vat_payable)}</p>
              </div>
            </div>

            <div className="mt-6 grid gap-6 xl:grid-cols-2">
              {([
                ["Output VAT by rate", tax.output_by_rate],
                ["Input VAT by rate", tax.input_by_rate],
              ] as const).map(([title, rows]) => (
                <div key={title}>
                  <h3 className="mb-2 text-sm font-semibold">{title}</h3>
                  {rows.length === 0 ? (
                    <p className="text-sm text-muted">No entries in this period.</p>
                  ) : (
                    <table className="w-full text-left text-sm">
                      <thead className="text-xs uppercase text-muted">
                        <tr>
                          <th className="py-2">Tax</th>
                          <th className="py-2 text-right">Rate</th>
                          <th className="py-2 text-right">Amount</th>
                        </tr>
                      </thead>
                      <tbody>
                        {rows.map((row, index) => (
                          <tr key={`${row.tax_rate_id || "none"}-${index}`} className="border-t border-border-subtle">
                            <td className="py-2">{row.tax_name || "Tax"}</td>
                            <td className="py-2 text-right text-muted">{rateLabel(row.rate_bps)}</td>
                            <td className="py-2 text-right font-semibold">KSh {formatMoney(row.tax_amount)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  )}
                </div>
              ))}
            </div>
          </>
        )}
      </section>
    </main>
  );
}
