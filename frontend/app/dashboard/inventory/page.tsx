"use client";

import { useCallback, useEffect, useState } from "react";
import { ArrowLeftRight, Download, Loader2 } from "lucide-react";
import { api } from "@/lib/api";
import { BarcodeScanInput } from "@/components/barcode-scan-input";
import { useLocations } from "@/hooks/useLocations";
import { usePermissions } from "@/hooks/usePermissions";
import { downloadStockReportPdf } from "@/lib/pdf/service";
import { PERMISSIONS } from "@/lib/permissions";

interface Product {
  id: string;
  name: string;
  unit: string;
}

interface StockLevel {
  product_id: string;
  location_id: string;
  quantity: number;
  low_stock_threshold: number;
}

function errorMessage(error: unknown, fallback: string): string {
  const e = error as { response?: { data?: { error?: string } } };
  return e.response?.data?.error || fallback;
}

export default function InventoryPage() {
  const { can } = usePermissions();
  const canAdjust = can(PERMISSIONS.inventoryAdjust);
  const { locations, selectedId, selected, loading: locationsLoading } = useLocations();
  const [products, setProducts] = useState<Product[]>([]);
  const [levels, setLevels] = useState<Record<string, StockLevel>>({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [pdfBusy, setPdfBusy] = useState(false);
  const [pdfError, setPdfError] = useState("");

  const [productId, setProductId] = useState("");
  const [type, setType] = useState("restock");
  const [direction, setDirection] = useState("in");
  const [quantity, setQuantity] = useState("");
  const [note, setNote] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState("");

  const [transferFrom, setTransferFrom] = useState("");
  const [transferTo, setTransferTo] = useState("");
  const [transferProduct, setTransferProduct] = useState("");
  const [transferQuantity, setTransferQuantity] = useState("");
  const [transferNote, setTransferNote] = useState("");
  const [transferring, setTransferring] = useState(false);
  const [transferMessage, setTransferMessage] = useState("");

  const loadInventory = useCallback(async () => {
    if (!selectedId) {
      setLoading(false);
      return;
    }
    setLoading(true);
    try {
      const [productsRes, levelsRes] = await Promise.all([
        api.get("/products"),
        api.get("/inventory/levels", { params: { location_id: selectedId } }),
      ]);
      setProducts(productsRes.data.data || []);
      const levelMap: Record<string, StockLevel> = {};
      for (const level of (levelsRes.data.data || []) as StockLevel[]) {
        levelMap[level.product_id] = level;
      }
      setLevels(levelMap);
    } catch (err) {
      setError(errorMessage(err, "Failed to load inventory"));
    } finally {
      setLoading(false);
    }
  }, [selectedId]);

  useEffect(() => {
    void loadInventory();
  }, [loadInventory]);

  useEffect(() => {
    if (!transferFrom && selectedId) setTransferFrom(selectedId);
    if (!transferTo) {
      const other = locations.find((location) => location.id !== selectedId);
      if (other) setTransferTo(other.id);
    }
  }, [locations, selectedId, transferFrom, transferTo]);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFormError("");
    setSubmitting(true);
    try {
      const qty = parseInt(quantity, 10);
      if (isNaN(qty) || qty <= 0) {
        setFormError("Enter a valid quantity");
        return;
      }
      if (!productId) {
        setFormError("Select a product");
        return;
      }
      await api.post("/inventory/movements", {
        location_id: selectedId,
        product_id: productId,
        type,
        direction: type === "adjustment" ? direction : "in",
        quantity: qty,
        note,
      });
      setQuantity("");
      setNote("");
      await loadInventory();
    } catch (err) {
      setFormError(errorMessage(err, "Failed to record movement"));
    } finally {
      setSubmitting(false);
    }
  }

  async function submitTransfer(e: React.FormEvent) {
    e.preventDefault();
    setTransferMessage("");
    if (!transferFrom || !transferTo || transferFrom === transferTo) {
      setTransferMessage("Choose two different locations.");
      return;
    }
    const qty = parseInt(transferQuantity, 10);
    if (!transferProduct || isNaN(qty) || qty <= 0) {
      setTransferMessage("Choose a product and quantity.");
      return;
    }
    setTransferring(true);
    try {
      await api.post("/inventory/transfers", {
        from_location_id: transferFrom,
        to_location_id: transferTo,
        note: transferNote,
        items: [{ product_id: transferProduct, quantity: qty }],
      });
      setTransferQuantity("");
      setTransferNote("");
      setTransferMessage("Transfer recorded.");
      await loadInventory();
    } catch (err) {
      setTransferMessage(errorMessage(err, "Failed to transfer stock"));
    } finally {
      setTransferring(false);
    }
  }

  if (locationsLoading) return <main className="p-8 text-sm text-muted">Loading locations...</main>;

  return (
    <main className="min-h-screen p-8">
      <div className="mb-6 flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="eyebrow">Inventory</p>
          <h1 className="mt-1 text-2xl font-semibold">Stock levels</h1>
          <p className="mt-1 text-sm text-muted">{selected?.name || "Select a location"} · movements and transfers are recorded here.</p>
        </div>
        <button
          type="button"
          className="btn-secondary"
          disabled={pdfBusy || products.length === 0}
          onClick={async () => {
            setPdfBusy(true);
            setPdfError("");
            try {
              await downloadStockReportPdf(
                products.map((product) => ({ ...product })),
                Object.values(levels),
                selected?.name || "Selected location",
              );
            } catch (e) {
              setPdfError(errorMessage(e, "Could not generate the stock report PDF"));
            } finally {
              setPdfBusy(false);
            }
          }}
        >
          <Download size={15} /> {pdfBusy ? "Generating…" : "Export stock PDF"}
        </button>
      </div>
      {pdfError && <p className="mb-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{pdfError}</p>}

      {error && <p className="mb-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{error}</p>}

      {canAdjust && (
        <form onSubmit={handleSubmit} className="mb-8 grid max-w-3xl gap-3 rounded-lg border border-border-subtle p-4 sm:grid-cols-2">
          {formError && <p className="text-sm text-danger sm:col-span-2">{formError}</p>}
          <div className="sm:col-span-2">
            <BarcodeScanInput onProduct={(product) => { setProductId(product.id); setFormError(""); }} placeholder="Scan a product to select it" />
          </div>
          <select value={productId} onChange={(e) => setProductId(e.target.value)} className="rounded border border-border px-3 py-2" required>
            <option value="">Select product</option>
            {products.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
          <select value={type} onChange={(e) => setType(e.target.value)} className="rounded border border-border px-3 py-2">
            <option value="restock">Restock (+)</option>
            <option value="adjustment">Adjustment (+/−)</option>
            <option value="return">Return (+)</option>
          </select>
          {type === "adjustment" && (
            <select value={direction} onChange={(e) => setDirection(e.target.value)} className="rounded border border-border px-3 py-2">
              <option value="in">Add stock (+)</option>
              <option value="out">Remove stock (−)</option>
            </select>
          )}
          <input type="text" placeholder="Quantity" value={quantity} onChange={(e) => setQuantity(e.target.value)} className="rounded border border-border px-3 py-2" required />
          <input type="text" placeholder="Note (optional)" value={note} onChange={(e) => setNote(e.target.value)} className="rounded border border-border px-3 py-2" />
          <button type="submit" disabled={submitting} className="rounded bg-brand-600 px-3 py-2 text-white disabled:opacity-50 sm:col-span-2">
            {submitting ? "Recording..." : "Record movement"}
          </button>
        </form>
      )}

      {canAdjust && locations.length > 1 && (
        <form onSubmit={submitTransfer} className="mb-8 max-w-3xl rounded-lg border border-border-subtle p-4">
          <div className="mb-3 flex items-center gap-2 text-sm font-semibold"><ArrowLeftRight size={16} /> Transfer stock</div>
          {transferMessage && <p className={`mb-3 rounded-lg p-2 text-sm ${transferMessage.startsWith("Transfer recorded") ? "bg-primary-soft text-primary" : "bg-danger-soft text-danger"}`}>{transferMessage}</p>}
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="text-xs font-semibold text-muted">From<select className="field mt-1" value={transferFrom} onChange={(e) => setTransferFrom(e.target.value)}>{locations.map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}</select></label>
            <label className="text-xs font-semibold text-muted">To<select className="field mt-1" value={transferTo} onChange={(e) => setTransferTo(e.target.value)}>{locations.map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}</select></label>
            <label className="text-xs font-semibold text-muted">Product<select className="field mt-1" value={transferProduct} onChange={(e) => setTransferProduct(e.target.value)}><option value="">Select product</option>{products.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></label>
            <label className="text-xs font-semibold text-muted">Quantity<input className="field mt-1" type="number" min="1" value={transferQuantity} onChange={(e) => setTransferQuantity(e.target.value)} /></label>
            <label className="text-xs font-semibold text-muted sm:col-span-2">Note<input className="field mt-1" value={transferNote} onChange={(e) => setTransferNote(e.target.value)} placeholder="Optional transfer note" /></label>
          </div>
          <button className="btn-primary mt-3" disabled={transferring}>{transferring && <Loader2 size={15} className="animate-spin" />} Transfer stock</button>
        </form>
      )}

      {loading ? (
        <p>Loading inventory...</p>
      ) : products.length === 0 ? (
        <p className="text-muted">No products yet — add some on the Products page first.</p>
      ) : (
        <table className="w-full max-w-3xl border-collapse text-left">
          <thead>
            <tr className="border-b border-border-subtle text-sm text-muted">
              <th className="py-2">Product</th>
              <th className="py-2 text-right">Quantity</th>
              <th className="py-2 text-right">Status</th>
            </tr>
          </thead>
          <tbody>
            {products.map((p) => {
              const level = levels[p.id];
              const qty = level?.quantity ?? 0;
              const threshold = level?.low_stock_threshold ?? 0;
              const isLow = qty <= threshold;
              return (
                <tr key={p.id} className="border-b border-border-subtle">
                  <td className="py-2">{p.name} <span className="text-subtle">({p.unit})</span></td>
                  <td className="py-2 text-right">{qty}</td>
                  <td className="py-2 text-right">{isLow ? <span className="text-danger">Low stock (≤ {threshold})</span> : <span className="text-subtle">OK</span>}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
    </main>
  );
}
