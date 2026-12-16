"use client";

import { Suspense, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api } from "@/lib/api";
import { PageHeader } from "@/components/app-shell";
import { ProductLabelDialog } from "@/components/product-label";
import { ExportButton } from "@/components/export-button";
import { SearchFilterNotice } from "@/components/search-filter-notice";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";
import { matchesSearch } from "@/lib/search";
import { generatedBarcode } from "@/lib/scan";

interface Product {
  id: string;
  name: string;
  category: string;
  unit: string;
  price: number; // cents
  sku?: string;
  barcode?: string;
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
  return (
    <Suspense fallback={<p role="status" className="text-muted">Loading products…</p>}>
      <ProductsContent />
    </Suspense>
  );
}

function ProductsContent() {
  const { can } = usePermissions();
  const searchParams = useSearchParams();
  const searchFilter = (searchParams.get("search") ?? "").trim();
  const canRead = can(PERMISSIONS.productsRead);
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
  const [barcodeInput, setBarcodeInput] = useState("");
  const [labelProduct, setLabelProduct] = useState<Product | null>(null);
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

  /** Saves a barcode value or clears it. */
  async function saveBarcode(id: string, barcode: string) {
    try {
      await api.patch(`/products/${id}`, { barcode });
      await loadProducts();
    } catch (err: any) {
      setError(err.response?.data?.error || "Failed to update barcode");
    }
  }

  /** Generates a unique-looking label value for a product. */
  async function generateBarcodeFor(product: Product) {
    const barcode = generatedBarcode();
    await saveBarcode(product.id, barcode);
    setLabelProduct({ ...product, barcode });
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
        barcode: barcodeInput.trim(),
        tax_rate_id: taxRateId || null,
        price_includes_tax: priceIncludesTax,
      });

      setName("");
      setCategory("");
      setUnit("");
      setPriceInput("");
      setBarcodeInput("");
      setTaxRateId("");
      setPriceIncludesTax(false);
      await loadProducts();
    } catch (err: any) {
      setFormError(err.response?.data?.error || "Failed to add product");
    } finally {
      setSubmitting(false);
    }
  }

  const visibleProducts = products.filter((p) =>
    matchesSearch([p.name, p.category, p.sku, p.barcode], searchFilter),
  );

  return (
    <main className="min-h-screen p-8">
      <PageHeader
        eyebrow="Inventory"
        title="Products"
        description="Manage catalogue prices, tax rates and scannable product labels."
        action={canRead ? <ExportButton entity="products" /> : undefined}
      />

      <SearchFilterNotice />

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
        <input
          type="text"
          placeholder="Barcode / QR value (optional)"
          value={barcodeInput}
          onChange={(e) => setBarcodeInput(e.target.value)}
          className="rounded border border-border px-3 py-2"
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
      ) : visibleProducts.length === 0 ? (
        <p className="text-muted">
          {searchFilter
            ? `No products match “${searchFilter}”. Try a different name, category, SKU or barcode.`
            : "No products yet — add your first one above."}
        </p>
      ) : (
        <table className="w-full max-w-2xl border-collapse text-left">
          <thead>
            <tr className="border-b border-border-subtle text-sm text-muted">
              <th className="py-2">Name</th>
              <th className="py-2">Category</th>
              <th className="py-2">Unit</th>
              <th className="py-2">Barcode</th>
              <th className="py-2">Tax</th>
              <th className="py-2 text-right">Price</th>
              <th className="py-2 text-right">Label</th>
              {canManage && <th className="py-2 text-right">Adjust</th>}
            </tr>
          </thead>
          <tbody>
            {visibleProducts.map((p) => (
              <tr key={p.id} className="border-b border-border-subtle">
                <td className="py-2">{p.name}</td>
                <td className="py-2">{p.category || "—"}</td>
                <td className="py-2">{p.unit}</td>
                <td className="py-2">
                  {canManage ? (
                    <input
                      key={p.barcode || "empty"}
                      defaultValue={p.barcode || ""}
                      placeholder="Scan or enter"
                      className="w-36 rounded border border-border px-2 py-1 font-mono text-xs"
                      onKeyDown={(e) => {
                        if (e.key === "Enter") {
                          e.preventDefault();
                          void saveBarcode(p.id, e.currentTarget.value);
                        }
                      }}
                      onBlur={(e) => {
                        if (e.currentTarget.value !== (p.barcode || "")) {
                          void saveBarcode(p.id, e.currentTarget.value);
                        }
                      }}
                    />
                  ) : (
                    <span className="font-mono text-xs">{p.barcode || "—"}</span>
                  )}
                </td>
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
                <td className="py-2 text-right">
                  <div className="flex justify-end gap-1">
                    {canManage && (
                      <button
                        type="button"
                        className="text-xs font-semibold text-brand-600"
                        onClick={() => (p.barcode || p.sku ? setLabelProduct(p) : void generateBarcodeFor(p))}
                      >
                        {p.barcode || p.sku ? "Label" : "Generate"}
                      </button>
                    )}
                  </div>
                </td>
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
      <ProductLabelDialog open={labelProduct !== null} product={labelProduct} onClose={() => setLabelProduct(null)} />
    </main>
  );
}