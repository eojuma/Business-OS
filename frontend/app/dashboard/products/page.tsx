"use client";

import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";

interface Product {
  id: string;
  name: string;
  category: string;
  unit: string;
  price: number; // cents
  sku?: string;
  tax_rate_id?: string | null;
  price_includes_tax: boolean;
  tax_name?: string;
  tax_rate_bps: number;
}

type TaxRate = {
  id: string;
  name: string;
  kind: "vat" | "withholding";
  rate_bps: number;
  active: boolean;
};

function formatMoney(cents: number): string {
  return (cents / 100).toFixed(2);
}

/** Product catalogue with role-gated price and creation controls. */
export default function ProductsPage() {
  const { can } = usePermissions();
  const canManage = can(PERMISSIONS.productsManage);
  const [products, setProducts] = useState<Product[]>([]);
  const [taxRates, setTaxRates] = useState<TaxRate[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  // form state
  const [name, setName] = useState("");
  const [category, setCategory] = useState("");
  const [unit, setUnit] = useState("");
  const [priceInput, setPriceInput] = useState(""); // shillings, as typed
  const [taxRateId, setTaxRateId] = useState("");
  const [priceIncludesTax, setPriceIncludesTax] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState("");

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editPrice, setEditPrice] = useState("");
  const [saving, setSaving] = useState(false);

  /** Saves a price change for product managers. */
  async function savePrice(id: string) {
    const cents = Math.round(parseFloat(editPrice) * 100);
    if (isNaN(cents) || cents < 0) {
      setError("Enter a valid price");
      return;
    }
    setSaving(true);
    try {
      await api.patch(`/products/${id}`, { price: cents });
      setEditingId(null);
      setEditPrice("");
      await loadProducts();
    } catch (err: any) {
      setError(err.response?.data?.error || "Failed to update price");
    } finally {
      setSaving(false);
    }
  }

  /** Updates a product's VAT rate or inclusive-pricing flag. */
  async function saveTax(id: string, taxRateId: string, priceIncludesTax: boolean) {
    try {
      await api.patch(`/products/${id}`, {
        tax_rate_id: taxRateId,
        price_includes_tax: priceIncludesTax,
      });
      await loadProducts();
    } catch (err: any) {
      setError(err.response?.data?.error || "Failed to update tax");
    }
  }

  /** Loads the product catalogue. */
  async function loadProducts() {
    try {
      const res = await api.get("/products");
      setProducts(res.data.data || []);
    } catch (err: any) {
      setError(err.response?.data?.error || "Failed to load products");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    loadProducts();
  }, []);

  useEffect(() => {
    if (!canManage) return;
    api
      .get("/tax-rates")
      .then((res) => setTaxRates((res.data.data || []).filter((rate: TaxRate) => rate.kind === "vat" && rate.active)))
      .catch(() => setTaxRates([]));
  }, [canManage]);

  /** Creates a product from the add form. */
  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFormError("");
    setSubmitting(true);

    try {
    
      const priceCents = Math.round(parseFloat(priceInput) * 100);
      if (isNaN(priceCents) || priceCents < 0) {
        setFormError("Enter a valid price");
        setSubmitting(false);
        return;
      }

      await api.post("/products", {
        name,
        category,
        unit,
        price: priceCents,
        tax_rate_id: taxRateId || null,
        price_includes_tax: priceIncludesTax,
      });

      setName("");
      setCategory("");
      setUnit("");
      setPriceInput("");
      setTaxRateId("");
      setPriceIncludesTax(false);
      await loadProducts();
    } catch (err: any) {
      setFormError(err.response?.data?.error || "Failed to add product");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="min-h-screen p-8">
      <h1 className="mb-6 text-2xl font-semibold">Products</h1>

      {canManage && (
      <form
        onSubmit={handleSubmit}
        className="mb-8 grid max-w-2xl gap-3 rounded-lg border border-border-subtle p-4 sm:grid-cols-2"
      >
        {formError && (
          <p className="text-sm text-danger sm:col-span-2">{formError}</p>
        )}
        <input
          type="text"
          placeholder="Name (e.g. Cement 50kg)"
          value={name}
          onChange={(e) => setName(e.target.value)}
          className="rounded border border-border px-3 py-2"
          required
        />
        <input
          type="text"
          placeholder="Category (e.g. Building Materials)"
          value={category}
          onChange={(e) => setCategory(e.target.value)}
          className="rounded border border-border px-3 py-2"
        />
        <input
          type="text"
          placeholder="Unit (e.g. bag, piece, kg)"
          value={unit}
          onChange={(e) => setUnit(e.target.value)}
          className="rounded border border-border px-3 py-2"
          required
        />
        <input
          type="text"
          placeholder="Price (KSh, e.g. 450.50)"
          value={priceInput}
          onChange={(e) => setPriceInput(e.target.value)}
          className="rounded border border-border px-3 py-2"
          required
        />
        <select
          className="rounded border border-border px-3 py-2"
          value={taxRateId}
          onChange={(e) => setTaxRateId(e.target.value)}
        >
          <option value="">Default VAT rate</option>
          {taxRates.map((rate) => (
            <option key={rate.id} value={rate.id}>
              {rate.name} ({(rate.rate_bps / 100).toFixed(2)}%)
            </option>
          ))}
        </select>
        <label className="flex items-center gap-2 text-sm text-muted">
          <input
            type="checkbox"
            checked={priceIncludesTax}
            onChange={(e) => setPriceIncludesTax(e.target.checked)}
          />
          Price already includes tax
        </label>
        <button
          type="submit"
          disabled={submitting}
          className="rounded bg-brand-600 px-3 py-2 text-white disabled:opacity-50 sm:col-span-2"
        >
          {submitting ? "Adding..." : "Add product"}
        </button>
      </form>
      )}

      {loading ? (
        <p>Loading products...</p>
      ) : error ? (
        <p className="text-danger">{error}</p>
      ) : products.length === 0 ? (
        <p className="text-muted">No products yet — add your first one above.</p>
      ) : (
        <table className="w-full max-w-2xl border-collapse text-left">
          <thead>
            <tr className="border-b border-border-subtle text-sm text-muted">
              <th className="py-2">Name</th>
              <th className="py-2">Category</th>
              <th className="py-2">Unit</th>
              <th className="py-2">Tax</th>
              <th className="py-2 text-right">Price</th>
              {canManage && <th className="py-2 text-right">Adjust</th>}
            </tr>
          </thead>
          <tbody>
            {products.map((p) => (
              <tr key={p.id} className="border-b border-border-subtle">
                <td className="py-2">{p.name}</td>
                <td className="py-2">{p.category || "—"}</td>
                <td className="py-2">{p.unit}</td>
                <td className="py-2 text-xs text-muted">
                  {canManage ? (
                    <div className="space-y-1">
                      <select
                        className="rounded border border-border px-2 py-1 text-xs"
                        value={p.tax_rate_id || ""}
                        onChange={(e) => void saveTax(p.id, e.target.value, p.price_includes_tax)}
                      >
                        <option value="">Default VAT</option>
                        {taxRates.map((rate) => (
                          <option key={rate.id} value={rate.id}>
                            {rate.name}
                          </option>
                        ))}
                      </select>
                      <label className="flex items-center gap-1">
                        <input
                          type="checkbox"
                          checked={p.price_includes_tax}
                          onChange={(e) => void saveTax(p.id, p.tax_rate_id || "", e.target.checked)}
                        />
                        incl.
                      </label>
                    </div>
                  ) : (
                    <>
                      {p.tax_name ? `${p.tax_name} · ${(p.tax_rate_bps / 100).toFixed(2)}%` : "No tax"}
                      {p.price_includes_tax ? " · incl." : ""}
                    </>
                  )}
                </td>
                <td className="py-2 text-right">KSh {formatMoney(p.price)}</td>
                {canManage && <td className="py-2 text-right">
                  {editingId === p.id ? (
                    <span className="inline-flex items-center gap-2">
                      <input
                        type="text"
                        value={editPrice}
                        onChange={(e) => setEditPrice(e.target.value)}
                        placeholder="New price"
                        className="w-24 rounded border border-border px-2 py-1 text-sm"
                      />
                      <button
                        onClick={() => savePrice(p.id)}
                        disabled={saving}
                        className="rounded bg-brand-600 px-2 py-1 text-xs text-white disabled:opacity-50"
                      >
                        Save
                      </button>
                      <button
                        onClick={() => {
                          setEditingId(null);
                          setEditPrice("");
                        }}
                        className="text-xs text-muted"
                      >
                        Cancel
                      </button>
                    </span>
                  ) : (
                    <button
                      onClick={() => {
                        setEditingId(p.id);
                        setEditPrice((p.price / 100).toString());
                      }}
                      className="text-xs font-semibold text-brand-600"
                    >
                      Adjust price
                    </button>
                  )}
                </td>}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </main>
  );
}