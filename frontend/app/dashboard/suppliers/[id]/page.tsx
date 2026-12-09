"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ArrowLeft } from "lucide-react";
import { api } from "@/lib/api";
import { PageHeader, formatMoney } from "@/components/app-shell";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";
import {
  gradeLabel,
  scoreText,
  scoreTone,
  trendMonthLabel,
  trendRejectedShare,
  type SupplierScorecard,
} from "@/lib/supplier-scorecard";

type Supplier = {
  id: string;
  name: string;
  phone: string;
  email?: string;
  address?: string;
  outstanding_balance: number;
  payment_terms: string;
  due_date?: string | null;
  quality_rating?: number | null;
  quality_note?: string;
};
type Payment = { id: string; amount: number; note?: string; created_at: string };

function formatDate(value: string): string {
  return new Date(value).toLocaleDateString("en-KE", { day: "numeric", month: "short", year: "numeric", timeZone: "UTC" });
}

const toneClass: Record<ReturnType<typeof scoreTone>, string> = {
  success: "text-primary",
  warning: "text-warning-strong",
  danger: "text-danger",
  muted: "text-muted",
};

export default function SupplierDetailPage({ params }: { params: { id: string } }) {
  const { can } = usePermissions();
  const [supplier, setSupplier] = useState<Supplier | null>(null);
  const [payments, setPayments] = useState<Payment[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [supplierReload, setSupplierReload] = useState(0);
  const [historyLoading, setHistoryLoading] = useState(true);
  const [historyError, setHistoryError] = useState(false);
  const [historyReload, setHistoryReload] = useState(0);
  const [asOf, setAsOf] = useState<string | null>(null);
  const [scorecard, setScorecard] = useState<SupplierScorecard | null>(null);
  const [scorecardLoading, setScorecardLoading] = useState(true);
  const [scorecardError, setScorecardError] = useState(false);
  const [scorecardReload, setScorecardReload] = useState(0);
  const [qualityRating, setQualityRating] = useState("0");
  const [qualityNote, setQualityNote] = useState("");
  const [qualitySaving, setQualitySaving] = useState(false);
  const [qualityError, setQualityError] = useState("");
  const [qualitySaved, setQualitySaved] = useState(false);

  // Keep the aging report's selected date when navigating back.
  useEffect(() => {
    const value = new URLSearchParams(window.location.search).get("as_of");
    setAsOf(value && /^\d{4}-\d{2}-\d{2}$/.test(value) ? value : null);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError("");
    setSupplier(null);
    api
      .get(`/suppliers/${encodeURIComponent(params.id)}`, { signal: controller.signal })
      .then((response) => {
        if (!controller.signal.aborted) {
          const data: Supplier = response.data.data;
          setSupplier(data);
          setQualityRating(String(data.quality_rating ?? 0));
          setQualityNote(data.quality_note ?? "");
        }
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return;
        const status = (reason as { response?: { status?: number } }).response?.status;
        setError(status === 404 ? "Supplier not found." : "Could not load this supplier. Please try again.");
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [params.id, supplierReload]);

  // Payment history loads and retries independently so a slow or failing
  // history request never hides the supplier details.
  useEffect(() => {
    const controller = new AbortController();
    setHistoryLoading(true);
    setHistoryError(false);
    setPayments([]);
    api
      .get(`/suppliers/${encodeURIComponent(params.id)}/payments`, { signal: controller.signal })
      .then((response) => {
        if (!controller.signal.aborted) setPayments(response.data.data || []);
      })
      .catch(() => {
        if (!controller.signal.aborted) setHistoryError(true);
      })
      .finally(() => {
        if (!controller.signal.aborted) setHistoryLoading(false);
      });
    return () => controller.abort();
  }, [params.id, historyReload]);

  const backHref = asOf
    ? `/dashboard/suppliers?tab=aging&as_of=${asOf}`
    : "/dashboard/suppliers?tab=aging";

  // The scorecard is independent of the details request so a slow metric query
  // never blocks the balance and payment history.
  useEffect(() => {
    const controller = new AbortController();
    setScorecardLoading(true);
    setScorecardError(false);
    api
      .get(`/suppliers/${encodeURIComponent(params.id)}/scorecard?months=6`, { signal: controller.signal })
      .then((response) => {
        if (!controller.signal.aborted) setScorecard(response.data.data);
      })
      .catch(() => {
        if (!controller.signal.aborted) setScorecardError(true);
      })
      .finally(() => {
        if (!controller.signal.aborted) setScorecardLoading(false);
      });
    return () => controller.abort();
  }, [params.id, scorecardReload]);

  async function saveQuality(event: React.FormEvent) {
    event.preventDefault();
    setQualitySaving(true);
    setQualityError("");
    setQualitySaved(false);
    try {
      const response = await api.patch(`/suppliers/${encodeURIComponent(params.id)}/quality`, {
        rating: Number(qualityRating),
        note: qualityNote,
      });
      const updated: Supplier = response.data.data;
      setSupplier(updated);
      setQualityRating(String(updated.quality_rating ?? 0));
      setQualityNote(updated.quality_note ?? "");
      setQualitySaved(true);
      setScorecardReload((value) => value + 1);
    } catch {
      setQualityError("Could not save the quality rating. Please try again.");
    } finally {
      setQualitySaving(false);
    }
  }

  return (
    <>
      <Link href={backHref} className="mb-5 inline-flex items-center gap-2 text-sm font-medium text-primary hover:underline">
        <ArrowLeft size={16} /> Back to aging report
      </Link>
      <PageHeader eyebrow="Suppliers" title={supplier?.name || "Supplier details"} description="Outstanding balance, payment terms and recorded payments." />
      {loading ? (
        <p className="panel p-10 text-center text-muted" role="status">Loading supplier…</p>
      ) : error ? (
        <div className="panel p-8 text-center" role="alert">
          <p>{error}</p>
          <button type="button" className="btn-secondary mt-4" onClick={() => setSupplierReload((value) => value + 1)}>Try again</button>
        </div>
      ) : supplier && (
        <div className="space-y-6">
          <dl className="grid gap-4 sm:grid-cols-3">
            <div className="panel p-5"><dt className="text-sm text-muted">Outstanding balance</dt><dd className="mt-2 break-words text-2xl font-bold">{formatMoney(supplier.outstanding_balance)}</dd></div>
            <div className="panel p-5"><dt className="text-sm text-muted">Saved due date (UTC)</dt><dd className="mt-2 text-lg font-semibold">{supplier.due_date ? formatDate(supplier.due_date) : "No due date"}</dd></div>
            <div className="panel p-5"><dt className="text-sm text-muted">Payment terms</dt><dd className="mt-2 text-lg font-semibold">{supplier.payment_terms === "due_on_receipt" ? "Due on receipt" : supplier.payment_terms.replace(/^net/, "Net ")}</dd></div>
          </dl>
          <section className="panel p-5" aria-labelledby="scorecard-heading">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h2 id="scorecard-heading" className="font-semibold">Performance scorecard</h2>
                <p className="mt-1 text-sm text-muted">
                  Delivery, price stability, and quality over the last {scorecard?.period.months ?? 6} months.
                </p>
              </div>
              {scorecard && (
                <div className="text-right">
                  <p className={`text-3xl font-bold ${toneClass[scoreTone(scorecard.overall_score)]}`}>
                    {scoreText(scorecard.overall_score)}
                  </p>
                  <p className="text-xs font-bold uppercase text-muted">
                    {scorecard.grade ? `${scorecard.grade} · ${gradeLabel(scorecard.grade)}` : gradeLabel(scorecard.grade)}
                  </p>
                </div>
              )}
            </div>

            {scorecardLoading ? (
              <p className="mt-4 text-sm text-muted" role="status">Loading scorecard…</p>
            ) : scorecardError ? (
              <div className="mt-4" role="alert">
                <p className="text-sm text-danger">Could not load the performance scorecard.</p>
                <button type="button" className="btn-secondary mt-3" onClick={() => setScorecardReload((value) => value + 1)}>
                  Try again
                </button>
              </div>
            ) : scorecard && (
              <div className="mt-4 space-y-5">
                <dl className="grid gap-3 sm:grid-cols-3">
                  <div className="rounded-lg border border-border-subtle p-4">
                    <dt className="text-sm text-muted">On-time delivery</dt>
                    <dd className={`mt-1 text-2xl font-bold ${toneClass[scoreTone(scorecard.delivery.on_time_rate)]}`}>
                      {scoreText(scorecard.delivery.on_time_rate)}
                    </dd>
                    <dd className="mt-1 text-xs text-muted">
                      {scorecard.delivery.on_time} on time · {scorecard.delivery.late} late
                      {scorecard.delivery.average_days_late > 0
                        ? ` · avg ${scorecard.delivery.average_days_late} days late`
                        : ""}
                      {scorecard.delivery.pending > 0 ? ` · ${scorecard.delivery.pending} overdue open` : ""}
                    </dd>
                  </div>
                  <div className="rounded-lg border border-border-subtle p-4">
                    <dt className="text-sm text-muted">Price stability</dt>
                    <dd className={`mt-1 text-2xl font-bold ${toneClass[scoreTone(scorecard.price.stability_score)]}`}>
                      {scoreText(scorecard.price.stability_score)}
                    </dd>
                    <dd className="mt-1 text-xs text-muted">
                      {scorecard.price.products.length} product{scorecard.price.products.length === 1 ? "" : "s"} with
                      receipt price history
                    </dd>
                  </div>
                  <div className="rounded-lg border border-border-subtle p-4">
                    <dt className="text-sm text-muted">Quality</dt>
                    <dd className={`mt-1 text-2xl font-bold ${toneClass[scoreTone(scorecard.quality.score)]}`}>
                      {scoreText(scorecard.quality.score)}
                    </dd>
                    <dd className="mt-1 text-xs text-muted">
                      Receipt accuracy {scoreText(scorecard.quality.accuracy_rate)} · {scorecard.quality.rejected_units}{" "}
                      rejected of {scorecard.quality.ordered_units} units
                    </dd>
                  </div>
                </dl>

                {scorecard.price.products.length > 0 && (
                  <div className="overflow-x-auto rounded-lg border border-border-subtle">
                    <table className="w-full min-w-[520px] text-left text-sm">
                      <caption className="sr-only">Received price history by product</caption>
                      <thead className="bg-surface-muted text-xs uppercase text-muted">
                        <tr>
                          <th scope="col" className="px-4 py-3">Product</th>
                          <th scope="col" className="px-4 py-3 text-right">Last cost</th>
                          <th scope="col" className="px-4 py-3 text-right">Average</th>
                          <th scope="col" className="px-4 py-3 text-right">Range</th>
                          <th scope="col" className="px-4 py-3 text-right">Last change</th>
                        </tr>
                      </thead>
                      <tbody>
                        {scorecard.price.products.map((product) => (
                          <tr key={product.product_id} className="border-t border-border-subtle">
                            <td className="px-4 py-3">
                              <span className="font-medium">{product.product_name}</span>
                              <span className="block text-xs text-muted">{product.purchase_count} receipts</span>
                            </td>
                            <td className="px-4 py-3 text-right">{formatMoney(product.last_cost)}</td>
                            <td className="px-4 py-3 text-right">{formatMoney(product.average_cost)}</td>
                            <td className="px-4 py-3 text-right">{scoreText(product.range_pct)}</td>
                            <td className={`px-4 py-3 text-right ${toneClass[scoreTone(
                              product.variance_pct === null ? null : Math.max(0, 100 - Math.abs(product.variance_pct)),
                            )]}`}>
                              {product.variance_pct === null ? "—" : `${product.variance_pct > 0 ? "+" : ""}${product.variance_pct.toFixed(1)}%`}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                <div className="overflow-x-auto rounded-lg border border-border-subtle">
                  <table className="w-full min-w-[560px] text-left text-sm">
                    <caption className="sr-only">Monthly delivery and quality trends</caption>
                    <thead className="bg-surface-muted text-xs uppercase text-muted">
                      <tr>
                        <th scope="col" className="px-4 py-3">Month</th>
                        <th scope="col" className="px-4 py-3 text-right">Delivered</th>
                        <th scope="col" className="px-4 py-3 text-right">On time</th>
                        <th scope="col" className="px-4 py-3 text-right">Accuracy</th>
                        <th scope="col" className="px-4 py-3 text-right">Rejected units</th>
                      </tr>
                    </thead>
                    <tbody>
                      {scorecard.trends.map((trend) => (
                        <tr key={trend.month} className="border-t border-border-subtle">
                          <td className="px-4 py-3">{trendMonthLabel(trend.month)}</td>
                          <td className="px-4 py-3 text-right">{trend.delivered}</td>
                          <td className={`px-4 py-3 text-right ${toneClass[scoreTone(trend.on_time_rate)]}`}>
                            {scoreText(trend.on_time_rate)}
                          </td>
                          <td className={`px-4 py-3 text-right ${toneClass[scoreTone(trend.accuracy_rate)]}`}>
                            {scoreText(trend.accuracy_rate)}
                          </td>
                          <td className="px-4 py-3 text-right text-muted">{trendRejectedShare(trend)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>

                {can(PERMISSIONS.suppliersManage) && (
                  <form onSubmit={saveQuality} className="rounded-lg border border-border-subtle p-4">
                    <h3 className="font-semibold">Manual quality rating</h3>
                    <p className="mt-1 text-sm text-muted">
                      Combines with receipt accuracy. A rating of zero clears the manual score.
                    </p>
                    <div className="mt-3 grid gap-3 sm:grid-cols-[140px_1fr_auto] sm:items-end">
                      <div>
                        <label htmlFor="quality-rating" className="text-xs font-semibold text-muted">Rating</label>
                        <select
                          id="quality-rating"
                          className="field mt-1 w-full"
                          value={qualityRating}
                          onChange={(event) => {
                            setQualityRating(event.target.value);
                            setQualitySaved(false);
                          }}
                        >
                          <option value="0">No rating</option>
                          <option value="1">1 · Very poor</option>
                          <option value="2">2 · Poor</option>
                          <option value="3">3 · Acceptable</option>
                          <option value="4">4 · Good</option>
                          <option value="5">5 · Excellent</option>
                        </select>
                      </div>
                      <div>
                        <label htmlFor="quality-note" className="text-xs font-semibold text-muted">Note</label>
                        <input
                          id="quality-note"
                          className="field mt-1 w-full"
                          value={qualityNote}
                          maxLength={500}
                          placeholder="Packaging, grading, or consistency notes"
                          onChange={(event) => {
                            setQualityNote(event.target.value);
                            setQualitySaved(false);
                          }}
                        />
                      </div>
                      <button type="submit" className="btn-primary" disabled={qualitySaving}>
                        {qualitySaving ? "Saving…" : "Save rating"}
                      </button>
                    </div>
                    {qualityError && <p className="mt-2 text-sm text-danger" role="alert">{qualityError}</p>}
                    {qualitySaved && <p className="mt-2 text-sm text-primary" role="status">Quality rating saved.</p>}
                  </form>
                )}
              </div>
            )}
          </section>
          <section className="panel p-5" aria-labelledby="contact-heading">
            <h2 id="contact-heading" className="font-semibold">Contact details</h2>
            <dl className="mt-4 grid gap-4 text-sm sm:grid-cols-3">
              <div><dt className="text-muted">Phone</dt><dd className="mt-1 break-words">{supplier.phone || "Not provided"}</dd></div>
              <div><dt className="text-muted">Email</dt><dd className="mt-1 break-words">{supplier.email || "Not provided"}</dd></div>
              <div><dt className="text-muted">Address</dt><dd className="mt-1 break-words">{supplier.address || "Not provided"}</dd></div>
            </dl>
          </section>
          <section className="panel overflow-hidden" aria-labelledby="payments-heading">
            <h2 id="payments-heading" className="border-b border-border-subtle px-5 py-4 font-semibold">Payment history</h2>
            {historyLoading ? (
              <p className="p-5 text-sm text-muted" role="status">Loading payments…</p>
            ) : historyError ? (
              <div className="p-5" role="alert"><p className="text-sm text-danger">Could not load payment history.</p><button type="button" className="btn-secondary mt-3" onClick={() => setHistoryReload((value) => value + 1)}>Try again</button></div>
            ) : payments.length === 0 ? (
              <p className="p-5 text-sm text-muted">No payments recorded.</p>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full min-w-[440px] text-left text-sm">
                  <caption className="sr-only">Recorded payments for {supplier.name}</caption>
                  <thead className="bg-surface-muted text-xs uppercase text-muted"><tr><th scope="col" className="px-5 py-3">Date (UTC)</th><th scope="col" className="px-5 py-3">Note</th><th scope="col" className="px-5 py-3 text-right">Amount</th></tr></thead>
                  <tbody>{payments.map((payment) => (
                    <tr key={payment.id} className="border-t border-border-subtle"><td className="px-5 py-4">{formatDate(payment.created_at)}</td><td className="px-5 py-4 text-muted">{payment.note || "—"}</td><td className="px-5 py-4 text-right font-medium">{formatMoney(payment.amount)}</td></tr>
                  ))}</tbody>
                </table>
              </div>
            )}
          </section>
        </div>
      )}
    </>
  );
}
