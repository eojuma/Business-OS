"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { Pencil, Plus, Target, Trash2, X } from "lucide-react";
import { api } from "@/lib/api";
import { formatMoney } from "@/components/app-shell";
import {
  currentTargetMonth,
  formatTargetMonth,
  formatTargetPercent,
  progressBarWidth,
  targetAmountInput,
  targetLabel,
  targetStatusLabel,
  validateTargetDraft,
  type SalesTarget,
  type TargetProductOption,
  type TargetScope,
} from "@/lib/targets";

function errorMessage(error: unknown, fallback: string): string {
  const e = error as { response?: { data?: { error?: string } } };
  return e.response?.data?.error || fallback;
}

/** Finance-gated monthly sales-target configuration. */
export function SalesTargetsPanel() {
  const [month, setMonth] = useState(currentTargetMonth());
  const [targets, setTargets] = useState<SalesTarget[]>([]);
  const [products, setProducts] = useState<TargetProductOption[]>([]);
  const [scope, setScope] = useState<TargetScope>("business");
  const [productId, setProductId] = useState("");
  const [category, setCategory] = useState("");
  const [amount, setAmount] = useState("");
  const [threshold, setThreshold] = useState("80");
  const [editingId, setEditingId] = useState("");
  const [editAmount, setEditAmount] = useState("");
  const [editThreshold, setEditThreshold] = useState("80");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [busyId, setBusyId] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const load = useCallback(async () => {
    if (!month) return;
    try {
      const [targetsRes, productsRes] = await Promise.all([
        api.get("/sales-targets", { params: { month } }),
        api.get("/products"),
      ]);
      setTargets(targetsRes.data.data || []);
      setProducts(productsRes.data.data || []);
      setError("");
    } catch (e) {
      setError(errorMessage(e, "Failed to load sales targets"));
    } finally {
      setLoading(false);
    }
  }, [month]);

  useEffect(() => {
    setLoading(true);
    setEditingId("");
    setNotice("");
    void load();
  }, [load]);

  const categories = useMemo(() => {
    const unique = new Map<string, string>();
    for (const product of products) {
      const value = (product.category || "").trim();
      if (value) unique.set(value.toLowerCase(), value);
    }
    return Array.from(unique.values()).sort((a, b) => a.localeCompare(b));
  }, [products]);

  async function create(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    setNotice("");
    if (!month) {
      setError("Choose a target month.");
      return;
    }
    if (scope === "product" && !productId) {
      setError("Choose a product for a product target.");
      return;
    }
    if (scope === "category" && !category.trim()) {
      setError("Enter a category for a category target.");
      return;
    }
    const draft = validateTargetDraft({ amount, threshold });
    if (draft.error) {
      setError(draft.error);
      return;
    }
    setSaving(true);
    try {
      await api.post("/sales-targets", {
        month,
        scope,
        product_id: scope === "product" ? productId : undefined,
        category: scope === "category" ? category.trim() : "",
        target_amount: draft.amountCents,
        alert_threshold_percent: draft.thresholdPercent,
      });
      setAmount("");
      setCategory("");
      setProductId("");
      setNotice("Sales target created.");
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to create sales target"));
    } finally {
      setSaving(false);
    }
  }

  function startEdit(target: SalesTarget) {
    setEditingId(target.id);
    setEditAmount(targetAmountInput(target.target_amount));
    setEditThreshold(String(target.alert_threshold_percent));
    setError("");
    setNotice("");
  }

  async function saveEdit(target: SalesTarget) {
    setError("");
    setNotice("");
    const draft = validateTargetDraft({ amount: editAmount, threshold: editThreshold });
    if (draft.error) {
      setError(draft.error);
      return;
    }
    setBusyId(target.id);
    try {
      await api.put(`/sales-targets/${target.id}`, {
        target_amount: draft.amountCents,
        alert_threshold_percent: draft.thresholdPercent,
      });
      setEditingId("");
      setNotice("Sales target updated.");
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to update sales target"));
    } finally {
      setBusyId("");
    }
  }

  async function remove(target: SalesTarget) {
    setError("");
    setNotice("");
    setBusyId(target.id);
    try {
      await api.delete(`/sales-targets/${target.id}`);
      if (editingId === target.id) setEditingId("");
      setNotice("Sales target deleted.");
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to delete sales target"));
    } finally {
      setBusyId("");
    }
  }

  return (
    <section className="mb-6">
      <div className="panel p-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <p className="eyebrow">Finance</p>
            <h2 className="mt-1 text-lg font-bold">Sales targets</h2>
            <p className="mt-1 text-sm text-muted">
              Set monthly net-revenue targets for the business, one product or a category.
              Alerts fire at the threshold and again at 100%.
            </p>
          </div>
          <span className="rounded-lg bg-primary-soft p-2.5 text-primary">
            <Target size={18} />
          </span>
        </div>

        {error && <p className="mt-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{error}</p>}
        {notice && <p className="mt-4 rounded-lg bg-primary-soft p-3 text-sm text-primary">{notice}</p>}

        <div className="mt-5 flex flex-wrap items-end gap-3">
          <label className="text-xs font-semibold text-muted">
            Target month
            <input
              className="field mt-1"
              type="month"
              aria-label="Target month"
              value={month}
              onChange={(e) => setMonth(e.target.value)}
              required
            />
          </label>
          <p className="pb-2 text-xs text-muted">
            Showing {formatTargetMonth(month)} · progress uses net revenue after discounts and completed returns.
          </p>
        </div>

        <form onSubmit={create} className="mt-5 grid gap-3 sm:grid-cols-2 xl:grid-cols-6">
          <label className="text-xs font-semibold text-muted">
            Scope
            <select
              className="field mt-1"
              aria-label="Target scope"
              value={scope}
              onChange={(e) => setScope(e.target.value as TargetScope)}
            >
              <option value="business">All sales</option>
              <option value="product">Product</option>
              <option value="category">Category</option>
            </select>
          </label>
          {scope === "product" ? (
            <label className="text-xs font-semibold text-muted">
              Product
              <select
                className="field mt-1"
                aria-label="Target product"
                value={productId}
                onChange={(e) => setProductId(e.target.value)}
                required
              >
                <option value="">Choose product</option>
                {products.map((product) => (
                  <option key={product.id} value={product.id}>{product.name}</option>
                ))}
              </select>
            </label>
          ) : scope === "category" ? (
            <label className="text-xs font-semibold text-muted">
              Category
              <input
                className="field mt-1"
                aria-label="Target category"
                list="sales-target-categories"
                placeholder="Choose or type a category"
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                required
              />
              <datalist id="sales-target-categories">
                {categories.map((value) => <option key={value} value={value} />)}
              </datalist>
            </label>
          ) : (
            <label className="text-xs font-semibold text-muted">
              Applies to
              <input className="field mt-1" aria-label="Target scope display" value="Entire business" disabled />
            </label>
          )}
          <label className="text-xs font-semibold text-muted">
            Target amount (KSh)
            <input
              className="field mt-1"
              type="number"
              min="0.01"
              step="0.01"
              aria-label="Target amount"
              value={amount}
              onChange={(e) => setAmount(e.target.value)}
              required
            />
          </label>
          <label className="text-xs font-semibold text-muted">
            Alert threshold (%)
            <input
              className="field mt-1"
              type="number"
              min="1"
              max="100"
              step="1"
              aria-label="Alert threshold percent"
              value={threshold}
              onChange={(e) => setThreshold(e.target.value)}
              required
            />
          </label>
          <div className="flex items-end sm:col-span-2 xl:col-span-2">
            <button className="btn-primary w-full" disabled={saving}>
              <Plus size={15} /> {saving ? "Saving…" : "Add sales target"}
            </button>
          </div>
        </form>

        <div className="mt-5 overflow-x-auto">
          {loading ? (
            <p className="text-sm text-muted">Loading sales targets…</p>
          ) : targets.length === 0 ? (
            <p className="text-sm text-muted">No sales targets for {formatTargetMonth(month)} yet.</p>
          ) : (
            <table className="w-full text-left text-sm">
              <thead className="text-xs uppercase text-muted">
                <tr>
                  <th className="py-2">Target</th>
                  <th className="py-2 text-right">Target amount</th>
                  <th className="py-2 text-right">Actual</th>
                  <th className="py-2">Progress</th>
                  <th className="py-2 text-right">Threshold</th>
                  <th className="py-2 text-right">Status</th>
                  <th className="py-2 text-right">Action</th>
                </tr>
              </thead>
              <tbody>
                {targets.map((target) => {
                  const editing = editingId === target.id;
                  const busy = busyId === target.id;
                  return (
                    <tr key={target.id} className="border-t border-border-subtle align-top">
                      <td className="py-3 font-semibold">
                        {targetLabel(target)}
                        <span className="mt-0.5 block text-xs font-normal capitalize text-muted">
                          {target.scope}
                        </span>
                      </td>
                      <td className="py-3 text-right">
                        {editing ? (
                          <input
                            className="field ml-auto max-w-36 py-1.5 text-right"
                            type="number"
                            min="0.01"
                            step="0.01"
                            aria-label={`Target amount for ${targetLabel(target)}`}
                            value={editAmount}
                            onChange={(e) => setEditAmount(e.target.value)}
                          />
                        ) : (
                          formatMoney(target.target_amount)
                        )}
                      </td>
                      <td className="py-3 text-right">{formatMoney(target.actual_amount)}</td>
                      <td className="min-w-40 py-3">
                        <div className="h-2 rounded-full bg-surface-muted">
                          <div
                            className={`h-2 rounded-full ${target.achieved ? "bg-primary-solid" : target.threshold_reached ? "bg-warning" : "bg-primary-solid"}`}
                            style={{ width: `${progressBarWidth(target.progress_percent)}%` }}
                          />
                        </div>
                        <p className="mt-1 text-xs text-muted">
                          {formatTargetPercent(target.progress_percent)}
                          {target.achieved ? " · achieved" : ` · ${formatMoney(target.remaining_amount)} left`}
                        </p>
                      </td>
                      <td className="py-3 text-right">
                        {editing ? (
                          <input
                            className="field ml-auto max-w-24 py-1.5 text-right"
                            type="number"
                            min="1"
                            max="100"
                            step="1"
                            aria-label={`Alert threshold for ${targetLabel(target)}`}
                            value={editThreshold}
                            onChange={(e) => setEditThreshold(e.target.value)}
                          />
                        ) : (
                          `${target.alert_threshold_percent}%`
                        )}
                      </td>
                      <td className="py-3 text-right text-xs font-semibold">
                        {targetStatusLabel(target.status)}
                      </td>
                      <td className="py-3 text-right">
                        <div className="flex justify-end gap-2">
                          {editing ? (
                            <>
                              <button
                                type="button"
                                className="btn-primary py-1.5 text-xs"
                                disabled={busy}
                                onClick={() => saveEdit(target)}
                              >
                                {busy ? "Saving…" : "Save"}
                              </button>
                              <button
                                type="button"
                                className="btn-secondary py-1.5 text-xs"
                                disabled={busy}
                                onClick={() => setEditingId("")}
                              >
                                <X size={13} /> Cancel
                              </button>
                            </>
                          ) : (
                            <>
                              <button
                                type="button"
                                className="btn-secondary py-1.5 text-xs"
                                disabled={busy}
                                onClick={() => startEdit(target)}
                              >
                                <Pencil size={13} /> Edit
                              </button>
                              <button
                                type="button"
                                className="btn-secondary py-1.5 text-xs"
                                disabled={busy}
                                onClick={() => remove(target)}
                              >
                                <Trash2 size={13} /> Delete
                              </button>
                            </>
                          )}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </div>
      </div>
    </section>
  );
}
