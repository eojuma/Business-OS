"use client";

import { Suspense, useEffect, useMemo, useRef, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api } from "@/lib/api";
import { PageHeader, formatMoney } from "@/components/app-shell";
import { BarcodeScanInput } from "@/components/barcode-scan-input";
import { ExportButton } from "@/components/export-button";
import { QuotationsPanel } from "@/components/quotations-panel";
import { ReturnsPanel } from "@/components/returns-panel";
import { useLocations } from "@/hooks/useLocations";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";
import { addScannedSaleItem } from "@/lib/scan";
import { computeTaxLine, formatTaxRate } from "@/lib/tax";
import {
  buildSaleRequest,
  majorToCents,
  quoteDiscountLines,
  type PriceQuote,
} from "@/lib/pricing";
import { QRCodeSVG } from "qrcode.react";
import { Check, Minus, Plus, Printer, Search, Trash2 } from "lucide-react";

interface Product {
  id: string;
  name: string;
  unit: string;
  price: number; // cents
  tax_name?: string;
  tax_rate_bps: number;
  price_includes_tax: boolean;
}

interface Customer {
  id: string;
  name: string;
  phone?: string;
  email?: string;
}

interface Business {
  name: string;
  phone?: string;
  email?: string;
  address?: string;
  currency?: string;
}

interface LineItem {
  productId: string;
  quantity: number;
}

type SaleType = "cash" | "credit" | "quotation";

interface RecordedSale {
  id: string;
  sale_type: SaleType;
  customer_id?: string;
  total_amount: number;
  tax_amount: number;
  discount: number;
  promo_code?: string;
  rule_discount?: number;
  promo_discount?: number;
  loyalty_discount?: number;
  manual_discount?: number;
  loyalty_points_redeemed?: number;
  loyalty_points_earned?: number;
  created_at: string;
  valid_until?: string;
  line_items?: {
    product_id: string;
    product_name?: string;
    quantity: number;
    unit_price: number;
    subtotal: number;
    discount_amount?: number;
    discount_rule_name?: string;
    net_amount: number;
    tax_amount: number;
    tax_name?: string;
    tax_rate_bps: number;
    tax_inclusive: boolean;
  }[];
  invoice?: { invoice_number: string; due_date: string };
}

const SALE_TYPE_LABEL: Record<SaleType, string> = {
  cash: "Cash sale",
  credit: "Credit sale",
  quotation: "Quotation",
};

/** Sales entry workspace for roles that can record sales. */
export default function SalesPage() {
  return (
    <Suspense fallback={<p role="status" className="text-muted">Loading sales…</p>}>
      <SalesContent />
    </Suspense>
  );
}

function SalesContent() {
  const { can } = usePermissions();
  const { selectedId, selected } = useLocations();
  const searchParams = useSearchParams();
  const tabParam = searchParams.get("tab");
  const searchParam = (searchParams.get("search") ?? "").trim();
  const canCreate = can(PERMISSIONS.salesCreate);
  const canRead = can(PERMISSIONS.salesRead);
  const [tab, setTab] = useState<"sale" | "quotations" | "returns">(() => {
    if (tabParam === "quotations" || tabParam === "returns") return tabParam;
    return can(PERMISSIONS.salesCreate) ? "sale" : "quotations";
  });
  const [products, setProducts] = useState<Product[]>([]);
  const [customers, setCustomers] = useState<Customer[]>([]);
  const [business, setBusiness] = useState<Business | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [query, setQuery] = useState("");
  const [items, setItems] = useState<LineItem[]>([]);
  const [saleType, setSaleType] = useState<SaleType>("cash");
  const [customerId, setCustomerId] = useState("");
  const [dueDate, setDueDate] = useState("");
  const [overrideCredit, setOverrideCredit] = useState(false);
  const [walkInName, setWalkInName] = useState("");
  const [walkInPhone, setWalkInPhone] = useState("");
  const [walkInEmail, setWalkInEmail] = useState("");
  const [note, setNote] = useState("");
  const [manualDiscount, setManualDiscount] = useState("");
  const [promoCode, setPromoCode] = useState("");
  const [loyaltyPoints, setLoyaltyPoints] = useState("");
  const [quote, setQuote] = useState<PriceQuote | null>(null);
  const [quoteLoading, setQuoteLoading] = useState(false);
  const [quoteError, setQuoteError] = useState("");
  const previewSeq = useRef(0);
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState("");
  const [receipt, setReceipt] = useState<RecordedSale | null>(null);
  const [receiptCustomer, setReceiptCustomer] = useState<Customer | null>(null);

  useEffect(() => {
    if (!canCreate) {
      setLoading(false);
      return;
    }
    async function load() {
      try {
        const [productsRes, customersRes, businessRes] = await Promise.all([
          api.get("/products"),
          api.get("/customers"),
          api.get("/business"),
        ]);
        setProducts(productsRes.data.data || []);
        setCustomers(customersRes.data.data || []);
        setBusiness(businessRes.data.data || null);
      } catch (err: any) {
        setError(err.response?.data?.error || "Failed to load sales page");
      } finally {
        setLoading(false);
      }
    }
    load();
  }, [canCreate]);

  const filteredProducts = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return products.slice(0, 8);
    return products.filter((p) => p.name.toLowerCase().includes(q)).slice(0, 8);
  }, [products, query]);

  const productById = useMemo(() => {
    const map: Record<string, Product> = {};
    products.forEach((p) => (map[p.id] = p));
    return map;
  }, [products]);

  const selectedCustomer = customers.find((c) => c.id === customerId) || null;

  /** Adds a product to the sale or increments its quantity. */
  function addProduct(productId: string) {
    setItems((prev) => {
      const existing = prev.find((i) => i.productId === productId);
      if (existing) {
        return prev.map((i) => (i.productId === productId ? { ...i, quantity: i.quantity + 1 } : i));
      }
      return [...prev, { productId, quantity: 1 }];
    });
    setQuery("");
  }

  /** Updates a line quantity, removing the line at zero. */
  function setQuantity(productId: string, quantity: number) {
    if (quantity <= 0) {
      setItems((prev) => prev.filter((i) => i.productId !== productId));
      return;
    }
    setItems((prev) => prev.map((i) => (i.productId === productId ? { ...i, quantity } : i)));
  }

  /** Removes a product from the current sale. */
  function removeItem(productId: string) {
    setItems((prev) => prev.filter((i) => i.productId !== productId));
  }

  const estimatedTotal = items.reduce((sum, item) => {
    const product = productById[item.productId];
    if (!product) return sum;
    return sum + computeTaxLine(product.price, item.quantity, product.tax_rate_bps || 0, product.price_includes_tax).gross;
  }, 0);

  const manualDiscountCents = useMemo(() => {
    if (manualDiscount.trim() === "") return 0;
    return majorToCents(manualDiscount);
  }, [manualDiscount]);

  const loyaltyPointsValue = useMemo(() => {
    if (loyaltyPoints.trim() === "") return 0;
    const value = Number(loyaltyPoints);
    if (!Number.isInteger(value) || value < 0) return null;
    return value;
  }, [loyaltyPoints]);

  const canUsePromotions = saleType !== "quotation";
  const quoteBlocked = Boolean(quote && quote.messages.length > 0);
  const loyaltyDisabled = !canUsePromotions || !customerId;

  /** Re-prices the cart through the backend engine as the form changes. */
  useEffect(() => {
    const seq = ++previewSeq.current;
    if (!canCreate || items.length === 0) {
      setQuote(null);
      setQuoteError("");
      setQuoteLoading(false);
      return;
    }
    if (manualDiscountCents === null) {
      setQuote(null);
      setQuoteError("Enter a valid manual discount amount.");
      setQuoteLoading(false);
      return;
    }
    if (loyaltyPointsValue === null) {
      setQuote(null);
      setQuoteError("Loyalty points must be a whole number of 0 or more.");
      setQuoteLoading(false);
      return;
    }

    setQuote(null);
    setQuoteError("");
    setQuoteLoading(true);
    const timer = setTimeout(async () => {
      try {
        const payload = buildSaleRequest({
          saleType,
          locationId: selectedId || undefined,
          note,
          items,
          customerId: customerId || undefined,
          walkIn: customerId
            ? null
            : { name: walkInName, phone: walkInPhone, email: walkInEmail },
          manualDiscountCents: manualDiscountCents ?? 0,
          promoCode,
          loyaltyPoints: loyaltyPointsValue ?? 0,
        });
        const res = await api.post("/sales/preview", payload);
        if (seq === previewSeq.current) {
          setQuote(res.data.data as PriceQuote);
          setQuoteError("");
        }
      } catch (err: any) {
        if (seq === previewSeq.current) {
          setQuote(null);
          setQuoteError(err.response?.data?.error || "Could not calculate totals");
        }
      } finally {
        if (seq === previewSeq.current) setQuoteLoading(false);
      }
    }, 250);
    return () => clearTimeout(timer);
  }, [
    canCreate,
    items,
    saleType,
    selectedId,
    note,
    customerId,
    walkInName,
    walkInPhone,
    walkInEmail,
    manualDiscountCents,
    promoCode,
    loyaltyPointsValue,
  ]);

  /** Submits the sale, credit sale, or quotation. */
  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFormError("");

    if (items.length === 0) {
      setFormError("Add at least one product");
      return;
    }
    if (saleType === "credit" && !customerId) {
      setFormError("A credit sale needs a customer");
      return;
    }
    if (manualDiscountCents === null) {
      setFormError("Enter a valid manual discount amount");
      return;
    }
    if (loyaltyPointsValue === null) {
      setFormError("Loyalty points must be a whole number of 0 or more");
      return;
    }

    setSubmitting(true);
    try {
      const payload = buildSaleRequest({
        saleType,
        locationId: selectedId || undefined,
        note,
        items,
        customerId: customerId || undefined,
        walkIn: customerId
          ? null
          : { name: walkInName, phone: walkInPhone, email: walkInEmail },
        dueDate:
          saleType === "credit" && dueDate
            ? new Date(`${dueDate}T23:59:59.999`).toISOString()
            : undefined,
        overrideCredit: saleType === "credit" && overrideCredit,
        manualDiscountCents,
        promoCode,
        loyaltyPoints: loyaltyPointsValue,
      });

      const res = await api.post("/sales", payload);
      const saved = res.data.data as RecordedSale;
      if (selectedCustomer) {
        setReceiptCustomer(selectedCustomer);
      } else if (walkInName.trim() || walkInPhone.trim()) {
        setReceiptCustomer({ id: saved.customer_id || "", name: walkInName.trim(), phone: walkInPhone.trim(), email: walkInEmail.trim() });
      } else {
        setReceiptCustomer(null);
      }
      setReceipt(saved);
      setItems([]);
      setCustomerId("");
      setDueDate("");
      setOverrideCredit(false);
      setWalkInName("");
      setWalkInPhone("");
      setWalkInEmail("");
      setNote("");
      setManualDiscount("");
      setPromoCode("");
      setLoyaltyPoints("");
      setQuote(null);
      setQuoteError("");
    } catch (err: any) {
      setFormError(err.response?.data?.error || "Failed to record sale");
    } finally {
      setSubmitting(false);
    }
  }

  if (!canCreate && !canRead) return <div className="panel p-6 text-sm text-muted">Your role does not have access to sales.</div>;
  if (loading && canCreate) return <main className="p-8">Loading...</main>;
  if (error) return <main className="p-8 text-danger">{error}</main>;

  if (receipt) {
    return <ReceiptView receipt={receipt} business={business} customer={receiptCustomer} products={productById} onNew={() => setReceipt(null)} />;
  }

  const tabs = (
    <div className="mb-5 flex flex-wrap items-center justify-between gap-2">
      <div className="flex gap-2">
        {canCreate && (
          <button type="button" onClick={() => setTab("sale")} className={tab === "sale" ? "btn-primary" : "btn-secondary"}>
            Record sale
          </button>
        )}
        <button type="button" onClick={() => setTab("quotations")} className={tab === "quotations" ? "btn-primary" : "btn-secondary"}>
          Quotations
        </button>
        <button type="button" onClick={() => setTab("returns")} className={tab === "returns" ? "btn-primary" : "btn-secondary"}>
          Returns
        </button>
      </div>
      {canRead && <ExportButton entity="sales" label="Export sales CSV" />}
    </div>
  );

  if (tab === "quotations") {
    return (
      <>
        <PageHeader
          eyebrow="Operations"
          title="Quotations"
          description="Issue quotes, track their validity, and convert accepted ones into invoices."
        />
        {tabs}
        <QuotationsPanel initialSearch={searchParam} />
      </>
    );
  }

  if (tab === "returns") {
    return (
      <>
        <PageHeader
          eyebrow="Operations"
          title="Returns"
          description="Return sold items, restock them, and record the refund."
        />
        {tabs}
        <ReturnsPanel />
      </>
    );
  }

  return (
    <>
      <PageHeader
        eyebrow="Operations"
        title="Record a sale"
        description="Search products, choose how the sale is settled, and issue a receipt."
      />
      {tabs}

      <form onSubmit={handleSubmit} className="grid gap-6 xl:grid-cols-[1.4fr_.6fr]">
        <section className="panel space-y-5 p-5">
          {formError && <p className="rounded-lg bg-danger-soft p-3 text-sm text-danger">{formError}</p>}

          <div>
            <label className="mb-1.5 block text-sm font-semibold">Scan a product</label>
            <BarcodeScanInput
              onProduct={(product) => setItems((prev) => addScannedSaleItem(prev, product.id))}
            />
          </div>

          <div>
            <label className="mb-1.5 block text-sm font-semibold">Find a product</label>
            <div className="relative">
              <Search size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-subtle" />
              <input
                className="field pl-9"
                placeholder="Search by product name"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
            </div>
            {query && (
              <div className="mt-2 max-h-64 overflow-y-auto rounded-lg border border-border bg-card">
                {filteredProducts.length === 0 ? (
                  <p className="p-3 text-sm text-muted">No products match “{query}”.</p>
                ) : (
                  filteredProducts.map((p) => (
                    <button
                      key={p.id}
                      type="button"
                      onClick={() => addProduct(p.id)}
                      className="flex w-full items-center justify-between border-b border-border-subtle px-3 py-2.5 text-left text-sm last:border-0 hover:bg-hover"
                    >
                      <span className="font-medium">{p.name}</span>
                      <span className="text-muted">
                        {formatMoney(p.price)}/{p.unit}
                      </span>
                    </button>
                  ))
                )}
              </div>
            )}
          </div>

          <div>
            <p className="eyebrow mb-2">Line items</p>
            {items.length === 0 ? (
              <p className="rounded-lg border border-dashed border-border p-6 text-center text-sm text-muted">
                No products added yet. Search above to add one.
              </p>
            ) : (
              <div className="space-y-2">
                {items.map((item) => {
                  const product = productById[item.productId];
                  if (!product) return null;
                  return (
                    <div key={item.productId} className="flex items-center gap-3 rounded-lg border border-border-subtle p-3">
                      <div className="min-w-0 flex-1">
                        <p className="truncate text-sm font-semibold">{product.name}</p>
                        <p className="text-xs text-muted">
                          {formatMoney(product.price)}/{product.unit}
                          {product.tax_rate_bps > 0 && ` · ${product.tax_name || "VAT"} ${formatTaxRate(product.tax_rate_bps)}`}
                        </p>
                      </div>
                      <div className="flex items-center gap-1">
                        <button type="button" className="rounded-md border border-border p-1.5 text-muted hover:bg-hover" onClick={() => setQuantity(item.productId, item.quantity - 1)} aria-label="Decrease">
                          <Minus size={14} />
                        </button>
                        <input
                          type="number"
                          min={1}
                          value={item.quantity}
                          onChange={(e) => setQuantity(item.productId, parseInt(e.target.value, 10) || 0)}
                          className="w-16 rounded-md border border-border px-2 py-1.5 text-center text-sm"
                        />
                        <button type="button" className="rounded-md border border-border p-1.5 text-muted hover:bg-hover" onClick={() => setQuantity(item.productId, item.quantity + 1)} aria-label="Increase">
                          <Plus size={14} />
                        </button>
                      </div>
                      <p className="w-24 text-right text-sm font-semibold">
                        {formatMoney(computeTaxLine(product.price, item.quantity, product.tax_rate_bps || 0, product.price_includes_tax).gross)}
                      </p>
                      <button type="button" onClick={() => removeItem(item.productId)} className="rounded-md p-1.5 text-danger hover:bg-danger-soft" aria-label="Remove">
                        <Trash2 size={15} />
                      </button>
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          <div>
            <label className="mb-1.5 block text-sm font-semibold">Note (optional)</label>
            <input className="field" placeholder="e.g. Delivery to site on Friday" value={note} onChange={(e) => setNote(e.target.value)} />
          </div>
        </section>

        <aside className="panel h-fit space-y-5 p-5">
          <div>
            <p className="eyebrow mb-2">Sale type</p>
            <div className="grid grid-cols-3 gap-2">
              {(["cash", "credit", "quotation"] as SaleType[]).map((t) => (
                <button
                  key={t}
                  type="button"
                  onClick={() => setSaleType(t)}
                  className={`rounded-lg border px-2 py-2.5 text-xs font-semibold capitalize transition ${
                    saleType === t ? "border-primary bg-primary-soft text-primary-hover" : "border-border text-muted hover:bg-hover"
                  }`}
                >
                  {t}
                </button>
              ))}
            </div>
            <p className="mt-2 text-xs text-subtle">
              {saleType === "cash" && "Cash sale — stock is reduced, nothing goes on account."}
              {saleType === "credit" && "Credit sale — stock is reduced and the balance is added to the customer's account."}
              {saleType === "quotation" && "Quotation — a priced document only. Stock and accounts are not affected."}
            </p>
          </div>

          <div>
            <label className="mb-1.5 block text-sm font-semibold">
              Customer {saleType === "credit" ? <span className="text-danger">(required)</span> : <span className="font-normal text-subtle">(optional)</span>}
            </label>
            <select className="field" value={customerId} onChange={(e) => setCustomerId(e.target.value)}>
              <option value="">Walk-in customer</option>
              {customers.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
            {selectedCustomer && (
              <div className="mt-2 rounded-lg bg-background p-3 text-xs text-muted">
                <p className="font-semibold text-foreground">{selectedCustomer.name}</p>
                {selectedCustomer.phone && <p className="mt-0.5">{selectedCustomer.phone}</p>}
                {selectedCustomer.email && <p className="mt-0.5">{selectedCustomer.email}</p>}
              </div>
            )}

            {!customerId && saleType !== "credit" && (
              <div className="mt-3 space-y-2 rounded-lg border border-dashed border-border p-3">
                <p className="text-xs font-semibold text-muted">Walk-in customer details</p>
                <p className="text-[11px] text-subtle">Optional — saved to your customer list so you can reach them later.</p>
                <input className="field" placeholder="Full name" value={walkInName} onChange={(e) => setWalkInName(e.target.value)} />
                <input className="field" placeholder="Phone number" value={walkInPhone} onChange={(e) => setWalkInPhone(e.target.value)} />
                <input className="field" type="email" placeholder="Email (optional)" value={walkInEmail} onChange={(e) => setWalkInEmail(e.target.value)} />
              </div>
            )}
            {saleType === "credit" && (
              <label className="mt-3 block text-xs font-semibold text-muted">
                Invoice due date <span className="font-normal text-subtle">(defaults to 30 days)</span>
                <input
                  type="date"
                  className="field mt-1.5"
                  value={dueDate}
                  onChange={(e) => setDueDate(e.target.value)}
                />
              </label>
            )}
            {saleType === "credit" && (
              <label className="mt-3 flex items-start gap-2 text-xs">
                <input type="checkbox" className="mt-0.5" checked={overrideCredit} onChange={(e) => setOverrideCredit(e.target.checked)} />
                <span>
                  Override credit limit / hold
                  <span className="block text-subtle">Use only when explicitly approved for this customer.</span>
                </span>
              </label>
            )}
          </div>

          <div className="space-y-3 border-t border-border-subtle pt-4">
            <p className="eyebrow">Discounts &amp; loyalty</p>
            <label className="block text-xs font-semibold text-muted">
              Manual discount (KSh)
              <input
                className="field mt-1"
                type="number"
                min="0"
                step="0.01"
                placeholder="0.00"
                aria-label="Manual discount"
                value={manualDiscount}
                onChange={(e) => setManualDiscount(e.target.value)}
              />
              {manualDiscountCents === null && (
                <span className="mt-1 block text-xs text-danger">Enter a valid discount amount.</span>
              )}
            </label>
            <label className="block text-xs font-semibold text-muted">
              Promo code
              <input
                className="field mt-1 uppercase"
                placeholder={canUsePromotions ? "Optional" : "Not available on quotations"}
                aria-label="Promo code"
                value={promoCode}
                onChange={(e) => setPromoCode(e.target.value.toUpperCase())}
                disabled={!canUsePromotions}
              />
              {!canUsePromotions && (
                <span className="mt-1 block text-xs text-subtle">
                  Promo codes apply to completed cash and credit sales only.
                </span>
              )}
            </label>
            <label className="block text-xs font-semibold text-muted">
              Loyalty points to redeem
              <input
                className="field mt-1"
                type="number"
                min="0"
                step="1"
                placeholder={customerId ? "0" : "Select a customer"}
                aria-label="Loyalty points"
                value={loyaltyPoints}
                onChange={(e) => setLoyaltyPoints(e.target.value)}
                disabled={loyaltyDisabled}
              />
              {!canUsePromotions ? (
                <span className="mt-1 block text-xs text-subtle">
                  Loyalty points can only be redeemed on completed sales.
                </span>
              ) : !customerId ? (
                <span className="mt-1 block text-xs text-subtle">
                  Select a customer to view and redeem points.
                </span>
              ) : quote ? (
                <span className="mt-1 block text-xs text-subtle">
                  {quote.loyalty_enabled
                    ? `Available: ${quote.loyalty_available_points} pts · minimum ${quote.loyalty_min_redeem_points} pts · 1 pt = ${formatMoney(quote.loyalty_point_value_cents)}`
                    : "Loyalty programme is not enabled."}
                </span>
              ) : null}
              {loyaltyPointsValue === null && (
                <span className="mt-1 block text-xs text-danger">
                  Enter a whole number of points.
                </span>
              )}
            </label>
          </div>

          <div className="border-t border-border-subtle pt-4">
            <div className="flex items-center justify-between text-sm">
              <span className="text-muted">Location · {selected?.name || "Default"}</span>
            </div>
            <div className="mt-3 flex items-center justify-between text-sm">
              <span className="text-muted">Subtotal</span>
              <span>{formatMoney(quote ? quote.subtotal : estimatedTotal)}</span>
            </div>
            {quote && quoteDiscountLines(quote).map((row) => (
              <div key={row.label} className="mt-1 flex items-center justify-between text-sm">
                <span className="text-muted">{row.label}</span>
                <span>-{formatMoney(row.amount)}</span>
              </div>
            ))}
            {quote && (quote.tax_amount || 0) > 0 && (
              <div className="mt-1 flex items-center justify-between text-xs text-muted">
                <span>VAT included</span>
                <span>{formatMoney(quote.tax_amount)}</span>
              </div>
            )}
            <div className="mt-2 flex items-center justify-between text-sm">
              <span className="text-muted">{quote ? "Total" : "Estimated total"}</span>
              <span className="text-xl font-bold">{formatMoney(quote ? quote.total : estimatedTotal)}</span>
            </div>
            {quote && quote.loyalty_points_earned > 0 && (
              <p className="mt-1 text-xs text-subtle">
                Earns {quote.loyalty_points_earned} loyalty point{quote.loyalty_points_earned === 1 ? "" : "s"}.
              </p>
            )}
            {quote && quote.messages.length > 0 && (
              <ul className="mt-2 space-y-1 rounded-lg bg-danger-soft p-2 text-xs text-danger">
                {quote.messages.map((message) => (
                  <li key={message}>{message}</li>
                ))}
              </ul>
            )}
            {quoteError && (
              <p className="mt-2 rounded-lg bg-danger-soft p-2 text-xs text-danger">{quoteError}</p>
            )}
            {quoteLoading && <p className="mt-2 text-xs text-muted">Calculating totals…</p>}
            {!quote && !quoteLoading && (
              <p className="mt-1 text-xs text-subtle">Final total is confirmed when you save.</p>
            )}
          </div>

          <button type="submit" disabled={submitting || quoteLoading || quoteBlocked} className="btn-primary w-full py-3">
            {submitting ? "Recording..." : saleType === "quotation" ? "Create quotation" : "Complete sale"}
          </button>
        </aside>
      </form>
    </>
  );
}

/** Printable receipt shown after a sale is recorded. */
function ReceiptView({
  receipt,
  business,
  customer,
  products,
  onNew,
}: {
  receipt: RecordedSale;
  business: Business | null;
  customer: Customer | null;
  products: Record<string, Product>;
  onNew: () => void;
}) {
  const type = (receipt.sale_type || "cash") as SaleType;
  const shortId = receipt.id.slice(0, 8).toUpperCase();
  const created = new Date(receipt.created_at);
  const ruleDiscount = receipt.rule_discount || 0;
  const promoDiscount = receipt.promo_discount || 0;
  const loyaltyDiscount = receipt.loyalty_discount || 0;
  const manualDiscount = receipt.manual_discount || 0;
  const otherDiscount = Math.max(
    0,
    (receipt.discount || 0) - ruleDiscount - promoDiscount - loyaltyDiscount - manualDiscount,
  );

  const qrValue = [
    `Business OS ${SALE_TYPE_LABEL[type]}`,
    business?.name ? `Business: ${business.name}` : "",
    `Ref: ${shortId}`,
    customer?.name ? `Customer: ${customer.name}` : "Customer: Walk-in",
    `Total: ${formatMoney(receipt.total_amount)}`,
    created.toLocaleString(),
  ]
    .filter(Boolean)
    .join("\n");

  return (
    <>
      <style>{`
        @media print {
          body * { visibility: hidden; }
          #receipt-print, #receipt-print * {
            visibility: visible;
            /* Browsers print on white paper and omit backgrounds, so force a
               print-safe palette instead of inheriting the dark theme. */
            color: #111827 !important;
            background: #ffffff !important;
            border-color: #9ca3af !important;
          }
          #receipt-print { position: absolute; left: 0; top: 0; width: 100%; box-shadow: none; border: none; }
          .no-print { display: none !important; }
        }
      `}</style>

      <div className="no-print mb-6 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2 text-primary">
          <Check size={18} />
          <p className="font-semibold">{SALE_TYPE_LABEL[type]} recorded</p>
        </div>
        <div className="flex gap-2">
          <button className="btn-secondary" onClick={onNew}>
            <Plus size={15} /> New sale
          </button>
          <button className="btn-primary" onClick={() => window.print()}>
            <Printer size={15} /> Print / Save as PDF
          </button>
        </div>
      </div>

      <div id="receipt-print" className="panel mx-auto max-w-xl p-8">
        <div className="flex items-start justify-between border-b border-border-subtle pb-4">
          <div>
            <p className="text-xl font-bold tracking-tight">{business?.name || "Business OS"}</p>
            {business?.address && <p className="mt-1 text-xs text-muted">{business.address}</p>}
            {business?.phone && <p className="text-xs text-muted">{business.phone}</p>}
            {business?.email && <p className="text-xs text-muted">{business.email}</p>}
          </div>
          <div className="text-right">
            <p className="text-sm font-bold uppercase tracking-wide text-primary">{SALE_TYPE_LABEL[type]}</p>
            <p className="mt-1 text-xs text-muted">Ref {shortId}</p>
            {receipt.invoice && <p className="text-xs text-muted">{receipt.invoice.invoice_number}</p>}
            <p className="text-xs text-muted">{created.toLocaleString()}</p>
          </div>
        </div>

        <div className="border-b border-border-subtle py-4">
          <p className="eyebrow mb-1">Billed to</p>
          {customer ? (
            <>
              <p className="text-sm font-semibold">{customer.name}</p>
              {customer.phone && <p className="text-xs text-muted">{customer.phone}</p>}
              {customer.email && <p className="text-xs text-muted">{customer.email}</p>}
            </>
          ) : (
            <p className="text-sm text-muted">Walk-in customer</p>
          )}
        </div>

        <table className="w-full py-4 text-sm">
          <thead>
            <tr className="text-left text-xs uppercase text-muted">
              <th className="py-2">Item</th>
              <th className="py-2 text-right">Qty</th>
              <th className="py-2 text-right">Unit</th>
              <th className="py-2 text-right">Amount</th>
            </tr>
          </thead>
          <tbody>
            {(receipt.line_items || []).map((li, idx) => {
              const product = products[li.product_id];
              return (
                <tr key={idx} className="border-t border-border-subtle">
                  <td className="py-2">
                    {product?.name || li.product_name || "Item"}
                    {(li.discount_amount || 0) > 0 && (
                      <span className="block text-[10px] text-muted">
                        {li.discount_rule_name || "Volume discount"} −{formatMoney(li.discount_amount || 0)}
                      </span>
                    )}
                  </td>
                  <td className="py-2 text-right">{li.quantity}</td>
                  <td className="py-2 text-right">{formatMoney(li.unit_price)}</td>
                  <td className="py-2 text-right">{formatMoney(li.subtotal)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>

        <div className="mt-4 flex items-center justify-between border-t border-border-subtle pt-4">
          <div>
            <div className="flex h-24 w-24 items-center justify-center rounded-lg border border-border-subtle p-1">
              <QRCodeSVG value={qrValue} size={88} />
            </div>
            <p className="mt-1 text-[10px] text-subtle">Scan to verify</p>
          </div>
          <div className="min-w-48 text-right">
            <div className="mb-2 space-y-1 text-xs text-muted">
              <p className="flex justify-between gap-6">
                <span>Subtotal</span>
                <span>{formatMoney((receipt.total_amount || 0) + (receipt.discount || 0))}</span>
              </p>
              {(receipt.tax_amount || 0) > 0 && (
                <p className="flex justify-between gap-6">
                  <span>VAT included</span>
                  <span>{formatMoney(receipt.tax_amount)}</span>
                </p>
              )}
              {ruleDiscount > 0 && (
                <p className="flex justify-between gap-6">
                  <span>Volume discounts</span>
                  <span>-{formatMoney(ruleDiscount)}</span>
                </p>
              )}
              {promoDiscount > 0 && (
                <p className="flex justify-between gap-6">
                  <span>{receipt.promo_code ? `Promo ${receipt.promo_code}` : "Promo code"}</span>
                  <span>-{formatMoney(promoDiscount)}</span>
                </p>
              )}
              {loyaltyDiscount > 0 && (
                <p className="flex justify-between gap-6">
                  <span>
                    Loyalty points
                    {(receipt.loyalty_points_redeemed || 0) > 0
                      ? ` (${receipt.loyalty_points_redeemed} pts)`
                      : ""}
                  </span>
                  <span>-{formatMoney(loyaltyDiscount)}</span>
                </p>
              )}
              {manualDiscount > 0 && (
                <p className="flex justify-between gap-6">
                  <span>Manual discount</span>
                  <span>-{formatMoney(manualDiscount)}</span>
                </p>
              )}
              {otherDiscount > 0 && (
                <p className="flex justify-between gap-6">
                  <span>Discount</span>
                  <span>-{formatMoney(otherDiscount)}</span>
                </p>
              )}
            </div>
            <p className="text-xs uppercase text-muted">Total</p>
            <p className="text-2xl font-bold">{formatMoney(receipt.total_amount)}</p>
            {(receipt.loyalty_points_earned || 0) > 0 && (
              <p className="mt-1 text-xs text-subtle">
                Earned {receipt.loyalty_points_earned} loyalty point{receipt.loyalty_points_earned === 1 ? "" : "s"}
              </p>
            )}
            {type === "quotation" && (
              <p className="mt-1 text-xs text-subtle">
                {receipt.valid_until
                  ? `Valid until ${new Date(receipt.valid_until).toLocaleDateString("en-KE", { year: "numeric", month: "short", day: "numeric" })}`
                  : "Quotation valid for 14 days"}
              </p>
            )}
            {type === "credit" && <p className="mt-1 text-xs text-subtle">Charged to customer account</p>}
            {receipt.invoice && <p className="mt-1 text-xs text-subtle">Invoice {receipt.invoice.invoice_number}</p>}
          </div>
        </div>

        <p className="mt-6 border-t border-border-subtle pt-4 text-center text-xs text-subtle">
          Thank you for your business.
        </p>
      </div>
    </>
  );
}
