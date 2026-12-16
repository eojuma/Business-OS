"use client";

import { useCallback, useEffect, useState } from "react";

import { api } from "@/lib/api";
import { formatMoney } from "@/components/app-shell";
import { SearchFilterNotice } from "@/components/search-filter-notice";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";
import { matchesSearch } from "@/lib/search";
import {
  canConvert,
  effectiveStatus,
  nextStatuses,
  statusClass,
  statusLabel,
  type Quotation,
  type QuotationStatus,
} from "@/lib/quotations";

const FILTERS: { value: string; label: string }[] = [
  { value: "", label: "All quotations" },
  { value: "draft", label: "Draft" },
  { value: "sent", label: "Sent" },
  { value: "accepted", label: "Accepted" },
  { value: "expired", label: "Expired" },
];

function formatDate(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleDateString("en-KE", { year: "numeric", month: "short", day: "numeric" });
}

export function QuotationsPanel({
  initialSearch = "",
}: {
  /** Customer name carried by a global search deep link. */
  initialSearch?: string;
} = {}) {
  const { can } = usePermissions();
  const canCreate = can(PERMISSIONS.salesCreate);

  const [status, setStatus] = useState("");
  const [items, setItems] = useState<Quotation[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busyId, setBusyId] = useState("");

  const [convertTarget, setConvertTarget] = useState<Quotation | null>(null);
  const [convertType, setConvertType] = useState<"credit" | "cash">("credit");
  const [convertDue, setConvertDue] = useState("");
  const [converting, setConverting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const params: Record<string, string> = { type: "quotation" };
      if (status) params.status = status;
      const res = await api.get("/sales", { params });
      setItems(res.data.data || []);
    } catch (err: any) {
      setError(err.response?.data?.error || "Failed to load quotations");
    } finally {
      setLoading(false);
    }
  }, [status]);

  useEffect(() => {
    load();
  }, [load]);

  async function advance(quotation: Quotation, target: QuotationStatus) {
    setBusyId(quotation.id);
    setError("");
    setNotice("");
    try {
      await api.patch(`/sales/${quotation.id}/status`, { status: target });
      await load();
    } catch (err: any) {
      setError(err.response?.data?.error || "Failed to update status");
    } finally {
      setBusyId("");
    }
  }

  function openConvert(quotation: Quotation) {
    setConvertTarget(quotation);
    setConvertType("credit");
    setConvertDue("");
    setError("");
    setNotice("");
  }

  async function submitConvert() {
    if (!convertTarget) return;
    setConverting(true);
    setError("");
    try {
      const payload: Record<string, string> = { sale_type: convertType };
      if (convertType === "credit" && convertDue) {
        payload.due_date = new Date(`${convertDue}T23:59:59.999`).toISOString();
      }
      const res = await api.post(`/sales/${convertTarget.id}/convert`, payload);
      const invoice = res.data?.data?.invoice;
      setNotice(invoice?.invoice_number ? `Converted — invoice ${invoice.invoice_number}` : "Quotation converted.");
      setConvertTarget(null);
      await load();
    } catch (err: any) {
      setError(err.response?.data?.error || "Failed to convert quotation");
    } finally {
      setConverting(false);
    }
  }

  const visibleItems = items.filter((quotation) =>
    matchesSearch(
      [quotation.customer_name, quotation.invoice?.invoice_number],
      initialSearch,
    ),
  );

  return (
    <section className="space-y-4">
      <SearchFilterNotice label="Customer" />
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <p className="eyebrow">Quotations</p>
          <p className="text-sm text-muted">Track validity and convert accepted quotes into invoices.</p>
        </div>
        <label className="flex items-center gap-2 text-sm">
          <span className="text-muted">Status</span>
          <select className="field py-1.5" value={status} onChange={(e) => setStatus(e.target.value)}>
            {FILTERS.map((f) => (
              <option key={f.value} value={f.value}>
                {f.label}
              </option>
            ))}
          </select>
        </label>
      </div>

      {error && <p className="rounded-lg bg-danger-soft p-3 text-sm text-danger">{error}</p>}
      {notice && <p className="rounded-lg bg-success-soft p-3 text-sm text-success">{notice}</p>}

      {convertTarget && (
        <div className="panel space-y-3 p-5">
          <p className="font-semibold">Convert quotation</p>
          <p className="text-sm text-muted">
            {convertTarget.customer_name || "Walk-in customer"} — {formatMoney(convertTarget.total_amount)}
          </p>
          <div className="flex flex-wrap items-center gap-4 text-sm">
            <label className="flex items-center gap-2">
              <input type="radio" name="convert-type" checked={convertType === "credit"} onChange={() => setConvertType("credit")} />
              Credit sale (invoice on account)
            </label>
            <label className="flex items-center gap-2">
              <input type="radio" name="convert-type" checked={convertType === "cash"} onChange={() => setConvertType("cash")} />
              Cash sale (paid invoice)
            </label>
          </div>
          {convertType === "credit" && (
            <label className="block text-sm">
              <span className="mb-1.5 block font-semibold">Due date (optional, defaults to 30 days)</span>
              <input type="date" className="field" value={convertDue} onChange={(e) => setConvertDue(e.target.value)} />
            </label>
          )}
          <div className="flex gap-2">
            <button type="button" className="btn-primary" disabled={converting} onClick={submitConvert}>
              {converting ? "Converting..." : "Convert to invoice"}
            </button>
            <button type="button" className="btn-secondary" disabled={converting} onClick={() => setConvertTarget(null)}>
              Cancel
            </button>
          </div>
        </div>
      )}

      {loading ? (
        <p className="panel p-6 text-sm text-muted">Loading quotations...</p>
      ) : visibleItems.length === 0 ? (
        <p className="panel p-6 text-sm text-muted">
          {initialSearch
            ? `No quotations match “${initialSearch}”.`
            : "No quotations match this filter."}
        </p>
      ) : (
        <div className="panel divide-y divide-border-subtle">
          {visibleItems.map((quotation) => {
            const effective = effectiveStatus(quotation);
            const steps = nextStatuses(quotation);
            const converted = Boolean(quotation.converted_sale_id);
            return (
              <div key={quotation.id} className="flex flex-wrap items-center justify-between gap-3 p-4">
                <div className="min-w-0">
                  <p className="truncate text-sm font-semibold">{quotation.customer_name || "Walk-in customer"}</p>
                  <p className="text-xs text-muted">
                    {formatMoney(quotation.total_amount)} · valid until {formatDate(quotation.valid_until)}
                    {converted && quotation.invoice?.invoice_number ? ` · invoice ${quotation.invoice.invoice_number}` : ""}
                  </p>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className={`rounded-full px-2.5 py-1 text-xs font-bold ${statusClass(effective)}`}>
                    {statusLabel(effective)}
                  </span>
                  {canCreate &&
                    steps.map((target) => (
                      <button
                        key={target}
                        type="button"
                        className="btn-secondary text-xs"
                        disabled={busyId === quotation.id}
                        onClick={() => advance(quotation, target)}
                      >
                        Mark {statusLabel(target).toLowerCase()}
                      </button>
                    ))}
                  {canCreate && canConvert(quotation) && !converted && (
                    <button type="button" className="btn-primary text-xs" onClick={() => openConvert(quotation)}>
                      Convert
                    </button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
