"use client";

import { useCallback, useEffect, useMemo, useState } from "react";

import { api } from "@/lib/api";
import { formatMoney } from "@/components/app-shell";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";
import {
  canCreditNote,
  isReturnableSale,
  proratedRefund,
  refundMethodLabel,
  remainingReturnable,
  type RefundMethod,
  type ReturnableSale,
  type SaleReturn,
} from "@/lib/returns";

function formatDate(value?: string): string {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleDateString("en-KE", { year: "numeric", month: "short", day: "numeric" });
}

export function ReturnsPanel() {
  const { can } = usePermissions();
  const canCreate = can(PERMISSIONS.salesCreate);

  const [sales, setSales] = useState<ReturnableSale[]>([]);
  const [returns, setReturns] = useState<SaleReturn[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const [saleId, setSaleId] = useState("");
  const [quantities, setQuantities] = useState<Record<string, string>>({});
  const [method, setMethod] = useState<RefundMethod>("cash");
  const [restock, setRestock] = useState(true);
  const [note, setNote] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const [salesRes, returnsRes] = await Promise.all([api.get("/sales"), api.get("/returns")]);
      const allSales: ReturnableSale[] = (salesRes.data.data || []).filter(isReturnableSale);
      setSales(allSales);
      setReturns(returnsRes.data.data || []);
    } catch (err: any) {
      setError(err.response?.data?.error || "Failed to load returns");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const selectedSale = useMemo(() => sales.find((s) => s.id === saleId) || null, [sales, saleId]);

  const estimatedRefund = useMemo(() => {
    if (!selectedSale) return 0;
    return (selectedSale.line_items || []).reduce((sum, line) => {
      const qty = parseInt(quantities[line.id] || "0", 10) || 0;
      if (qty <= 0) return sum;
      return sum + proratedRefund(selectedSale, line.unit_price * qty);
    }, 0);
  }, [selectedSale, quantities]);

  function selectSale(id: string) {
    setSaleId(id);
    setQuantities({});
    setMethod("cash");
    setRestock(true);
    setNote("");
    setNotice("");
    setError("");
  }

  function setQty(lineId: string, value: string, max: number) {
    const parsed = Math.max(0, Math.min(max, parseInt(value, 10) || 0));
    setQuantities((prev) => ({ ...prev, [lineId]: String(parsed) }));
  }

  async function submit() {
    if (!selectedSale) return;
    const items = Object.entries(quantities)
      .map(([lineId, raw]) => ({ sale_line_item_id: lineId, quantity: parseInt(raw, 10) || 0 }))
      .filter((item) => item.quantity > 0);
    if (items.length === 0) {
      setError("Choose at least one line and quantity to return.");
      return;
    }

    setSubmitting(true);
    setError("");
    setNotice("");
    try {
      const res = await api.post(`/sales/${selectedSale.id}/returns`, {
        refund_method: method,
        restock,
        note,
        items,
      });
      const ret: SaleReturn = res.data.data;
      setNotice(`Return recorded — ${refundMethodLabel(ret.refund_method)} of ${formatMoney(ret.refund_amount)}.`);
      selectSale("");
      await load();
    } catch (err: any) {
      setError(err.response?.data?.error || "Failed to record return");
    } finally {
      setSubmitting(false);
    }
  }

  if (loading) return <p className="panel p-6 text-sm text-muted">Loading returns...</p>;

  return (
    <section className="space-y-4">
      <div>
        <p className="eyebrow">Returns</p>
        <p className="text-sm text-muted">Return sold items, restock them, and refund by cash or credit note.</p>
      </div>

      {error && <p className="rounded-lg bg-danger-soft p-3 text-sm text-danger">{error}</p>}
      {notice && <p className="rounded-lg bg-success-soft p-3 text-sm text-success">{notice}</p>}

      {canCreate && (
        <div className="panel space-y-4 p-5">
          <label className="block text-sm">
            <span className="mb-1.5 block font-semibold">Sale to return against</span>
            <select className="field" value={saleId} onChange={(e) => selectSale(e.target.value)}>
              <option value="">Select a sale…</option>
              {sales.map((sale) => (
                <option key={sale.id} value={sale.id}>
                  {sale.customer_name || "Walk-in"} — {formatMoney(sale.total_amount)} — {formatDate(sale.created_at)}
                </option>
              ))}
            </select>
          </label>

          {selectedSale && (
            <>
              <div className="space-y-2">
                <p className="eyebrow">Lines</p>
                {(selectedSale.line_items || []).map((line) => {
                  const max = remainingReturnable(line);
                  return (
                    <div key={line.id} className="flex items-center gap-3 rounded-lg border border-border-subtle p-3">
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-sm font-semibold">{line.product_name || line.product_id}</p>
                        <p className="text-xs text-muted">
                          {formatMoney(line.unit_price)} each · {max} returnable
                        </p>
                      </div>
                      <input
                        type="number"
                        min={0}
                        max={max}
                        disabled={max === 0}
                        value={quantities[line.id] ?? ""}
                        onChange={(e) => setQty(line.id, e.target.value, max)}
                        className="w-20 rounded-md border border-border px-2 py-1.5 text-center text-sm"
                        aria-label={`Return quantity for ${line.product_name || line.product_id}`}
                      />
                    </div>
                  );
                })}
              </div>

              <div className="flex flex-wrap items-center gap-4 text-sm">
                <label className="flex items-center gap-2">
                  <input type="radio" name="refund-method" checked={method === "cash"} onChange={() => setMethod("cash")} />
                  Cash refund
                </label>
                <label className={`flex items-center gap-2 ${canCreditNote(selectedSale) ? "" : "opacity-50"}`}>
                  <input
                    type="radio"
                    name="refund-method"
                    checked={method === "credit_note"}
                    disabled={!canCreditNote(selectedSale)}
                    onChange={() => setMethod("credit_note")}
                  />
                  Credit note
                </label>
                <label className="flex items-center gap-2">
                  <input type="checkbox" checked={restock} onChange={(e) => setRestock(e.target.checked)} />
                  Restock items
                </label>
              </div>

              <label className="block text-sm">
                <span className="mb-1.5 block font-semibold">Note (optional)</span>
                <input className="field" value={note} onChange={(e) => setNote(e.target.value)} placeholder="Reason for return" />
              </label>

              <div className="flex items-center justify-between">
                <p className="text-sm text-muted">
                  Estimated refund: <span className="font-semibold text-foreground">{formatMoney(estimatedRefund)}</span>
                </p>
                <button type="button" className="btn-primary" disabled={submitting || estimatedRefund <= 0} onClick={submit}>
                  {submitting ? "Recording..." : "Record return"}
                </button>
              </div>
            </>
          )}
        </div>
      )}

      <div className="panel divide-y divide-border-subtle">
        <div className="flex items-center justify-between p-4">
          <p className="eyebrow">Return history</p>
          <p className="text-xs text-muted">{returns.length} return(s)</p>
        </div>
        {returns.length === 0 ? (
          <p className="p-6 text-sm text-muted">No returns recorded yet.</p>
        ) : (
          returns.map((ret) => (
            <div key={ret.id} className="flex flex-wrap items-center justify-between gap-3 p-4">
              <div className="min-w-0">
                <p className="text-sm font-semibold">{refundMethodLabel(ret.refund_method)}</p>
                <p className="text-xs text-muted">
                  {formatMoney(ret.refund_amount)} · {ret.items?.length || 0} line(s) · {formatDate(ret.created_at)}
                  {ret.restock ? " · restocked" : ""}
                </p>
              </div>
              <span className="rounded-full bg-hover px-2.5 py-1 text-xs font-bold text-muted">{ret.status}</span>
            </div>
          ))
        )}
      </div>
    </section>
  );
}
