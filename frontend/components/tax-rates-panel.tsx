"use client";

import { useEffect, useState } from "react";
import { Plus, Power } from "lucide-react";
import { api } from "@/lib/api";

type TaxRate = {
  id: string;
  name: string;
  kind: "vat" | "withholding";
  rate_bps: number;
  is_default: boolean;
  active: boolean;
};

function errorMessage(error: unknown, fallback: string): string {
  const e = error as { response?: { data?: { error?: string } } };
  return e.response?.data?.error || fallback;
}

/** Finance-gated tax-rate configuration shown in workspace settings. */
export function TaxRatesPanel() {
  const [rates, setRates] = useState<TaxRate[]>([]);
  const [name, setName] = useState("");
  const [kind, setKind] = useState<"vat" | "withholding">("vat");
  const [percent, setPercent] = useState("16");
  const [isDefault, setIsDefault] = useState(false);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  async function load() {
    try {
      const res = await api.get("/tax-rates");
      setRates(res.data.data || []);
      setError("");
    } catch (e) {
      setError(errorMessage(e, "Failed to load tax rates"));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void load();
  }, []);

  async function create(event: React.FormEvent) {
    event.preventDefault();
    const rateBps = Math.round(Number(percent) * 100);
    if (!Number.isFinite(rateBps) || rateBps < 0 || rateBps > 10000) {
      setError("Enter a rate between 0 and 100%");
      return;
    }
    setSaving(true);
    setError("");
    try {
      await api.post("/tax-rates", {
        name: name.trim(),
        kind,
        rate_bps: rateBps,
        is_default: isDefault,
      });
      setName("");
      setIsDefault(false);
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to create tax rate"));
    } finally {
      setSaving(false);
    }
  }

  async function makeDefault(rate: TaxRate) {
    setError("");
    try {
      await api.patch(`/tax-rates/${rate.id}`, { is_default: true, active: true });
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to set default tax rate"));
    }
  }

  async function deactivate(rate: TaxRate) {
    setError("");
    try {
      await api.delete(`/tax-rates/${rate.id}`);
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to disable tax rate"));
    }
  }

  return (
    <section className="mb-6">
      <div className="panel p-5">
        <div>
          <p className="eyebrow">Finance</p>
          <h2 className="mt-1 text-lg font-bold">Tax rates</h2>
          <p className="mt-1 text-sm text-muted">
            Configure VAT and withholding. Products can override the default VAT rate.
          </p>
        </div>

        {error && <p className="mt-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{error}</p>}

        <form onSubmit={create} className="mt-5 grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
          <input
            className="field"
            placeholder="Name (e.g. VAT 16%)"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
          />
          <select className="field" value={kind} onChange={(e) => setKind(e.target.value as "vat" | "withholding")}>
            <option value="vat">VAT</option>
            <option value="withholding">Withholding</option>
          </select>
          <label className="text-xs font-semibold text-muted">
            Rate %
            <input
              className="field mt-1"
              type="number"
              min="0"
              max="100"
              step="0.01"
              value={percent}
              onChange={(e) => setPercent(e.target.value)}
              required
            />
          </label>
          <label className="flex items-end gap-2 pb-2 text-sm text-muted">
            <input type="checkbox" checked={isDefault} onChange={(e) => setIsDefault(e.target.checked)} />
            Default {kind === "vat" ? "VAT" : "withholding"}
          </label>
          <button className="btn-primary" disabled={saving}>
            <Plus size={15} /> {saving ? "Saving…" : "Add rate"}
          </button>
        </form>

        <div className="mt-5 overflow-x-auto">
          {loading ? (
            <p className="text-sm text-muted">Loading tax rates…</p>
          ) : rates.length === 0 ? (
            <p className="text-sm text-muted">No tax rates configured yet.</p>
          ) : (
            <table className="w-full text-left text-sm">
              <thead className="text-xs uppercase text-muted">
                <tr>
                  <th className="py-2">Name</th>
                  <th className="py-2">Kind</th>
                  <th className="py-2 text-right">Rate</th>
                  <th className="py-2 text-right">Default</th>
                  <th className="py-2 text-right">Status</th>
                  <th className="py-2 text-right">Action</th>
                </tr>
              </thead>
              <tbody>
                {rates.map((rate) => (
                  <tr key={rate.id} className="border-t border-border-subtle">
                    <td className="py-3 font-semibold">{rate.name}</td>
                    <td className="py-3 capitalize text-muted">{rate.kind}</td>
                    <td className="py-3 text-right">{(rate.rate_bps / 100).toFixed(2)}%</td>
                    <td className="py-3 text-right">{rate.is_default ? "Yes" : "—"}</td>
                    <td className="py-3 text-right">{rate.active ? "Active" : "Disabled"}</td>
                    <td className="py-3 text-right">
                      <div className="flex justify-end gap-2">
                        {rate.active && !rate.is_default && (
                          <button
                            type="button"
                            className="btn-secondary py-1.5 text-xs"
                            onClick={() => makeDefault(rate)}
                          >
                            Set default
                          </button>
                        )}
                        {rate.active && (
                          <button
                            type="button"
                            className="btn-secondary py-1.5 text-xs"
                            onClick={() => deactivate(rate)}
                          >
                            <Power size={13} /> Disable
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>
    </section>
  );
}
