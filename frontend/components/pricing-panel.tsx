"use client";

import { useEffect, useState } from "react";
import { Plus, Power, RotateCcw } from "lucide-react";
import { api } from "@/lib/api";
import {
  centsToMajor,
  discountInputToStored,
  formatDiscountValue,
  majorToCents,
  normalizePromoCode,
  validatePromoCode,
  type DiscountScope,
  type DiscountRule,
  type DiscountType,
  type LoyaltySettings,
  type PromoCode,
} from "@/lib/pricing";

type ProductOption = { id: string; name: string };
type PanelTab = "rules" | "promos" | "loyalty";

function errorMessage(error: unknown, fallback: string): string {
  const e = error as { response?: { data?: { error?: string } } };
  return e.response?.data?.error || fallback;
}

function toIso(value: string): string {
  return new Date(value).toISOString();
}

function formatDateTime(iso?: string): string {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString();
}

/** Finance-gated discount, promo code and loyalty configuration. */
export function PricingPanel() {
  const [tab, setTab] = useState<PanelTab>("rules");
  const [rules, setRules] = useState<DiscountRule[]>([]);
  const [promos, setPromos] = useState<PromoCode[]>([]);
  const [products, setProducts] = useState<ProductOption[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  // Volume rule form
  const [ruleName, setRuleName] = useState("");
  const [ruleScope, setRuleScope] = useState<DiscountScope>("all");
  const [ruleProductId, setRuleProductId] = useState("");
  const [ruleCategory, setRuleCategory] = useState("");
  const [ruleMinQty, setRuleMinQty] = useState("1");
  const [ruleType, setRuleType] = useState<DiscountType>("percent");
  const [ruleValue, setRuleValue] = useState("10");
  const [rulePriority, setRulePriority] = useState("0");

  // Promo form
  const [promoCode, setPromoCode] = useState("");
  const [promoDescription, setPromoDescription] = useState("");
  const [promoType, setPromoType] = useState<DiscountType>("percent");
  const [promoValue, setPromoValue] = useState("10");
  const [promoMinSubtotal, setPromoMinSubtotal] = useState("0");
  const [promoStartsAt, setPromoStartsAt] = useState("");
  const [promoEndsAt, setPromoEndsAt] = useState("");
  const [promoMaxUses, setPromoMaxUses] = useState("0");

  // Loyalty form
  const [loyaltyEnabled, setLoyaltyEnabled] = useState(false);
  const [earnPoints, setEarnPoints] = useState("1");
  const [pointValue, setPointValue] = useState("1.00");
  const [minRedeem, setMinRedeem] = useState("100");
  const [maxRedeem, setMaxRedeem] = useState("50");
  const [loyaltyLoaded, setLoyaltyLoaded] = useState(false);

  async function load() {
    try {
      const [rulesRes, promosRes, settingsRes, productsRes] = await Promise.all([
        api.get("/discount-rules"),
        api.get("/promo-codes"),
        api.get("/loyalty/settings"),
        api.get("/products"),
      ]);
      setRules(rulesRes.data.data || []);
      setPromos(promosRes.data.data || []);
      setProducts(productsRes.data.data || []);
      const settings = settingsRes.data.data as LoyaltySettings | undefined;
      if (settings) {
        setLoyaltyEnabled(Boolean(settings.enabled));
        setEarnPoints(String(settings.earn_points_per_100 ?? 1));
        setPointValue(centsToMajor(settings.point_value_cents ?? 100));
        setMinRedeem(String(settings.min_redeem_points ?? 100));
        setMaxRedeem(String(settings.max_redeem_percent ?? 50));
        setLoyaltyLoaded(true);
      }
      setError("");
    } catch (e) {
      setError(errorMessage(e, "Failed to load pricing configuration"));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void load();
  }, []);

  async function createRule(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    const minQuantity = Number(ruleMinQty);
    const priority = Number(rulePriority);
    const value = discountInputToStored(ruleType, ruleValue);
    if (!ruleName.trim()) {
      setError("Rule name is required");
      return;
    }
    if (!Number.isInteger(minQuantity) || minQuantity < 1) {
      setError("Minimum quantity must be a whole number of at least 1");
      return;
    }
    if (!Number.isInteger(priority)) {
      setError("Priority must be a whole number");
      return;
    }
    if (ruleScope === "product" && !ruleProductId) {
      setError("Choose a product for a product rule");
      return;
    }
    if (ruleScope === "category" && !ruleCategory.trim()) {
      setError("Enter a category for a category rule");
      return;
    }
    if (value === null || value <= 0) {
      setError(ruleType === "percent" ? "Enter a percentage between 0 and 100" : "Enter a positive amount");
      return;
    }
    setSaving(true);
    try {
      await api.post("/discount-rules", {
        name: ruleName.trim(),
        scope: ruleScope,
        product_id: ruleScope === "product" ? ruleProductId : undefined,
        category: ruleScope === "category" ? ruleCategory.trim() : "",
        min_quantity: minQuantity,
        discount_type: ruleType,
        value,
        priority,
      });
      setRuleName("");
      setRuleCategory("");
      setRuleProductId("");
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to create discount rule"));
    } finally {
      setSaving(false);
    }
  }

  async function setRuleActive(rule: DiscountRule, active: boolean) {
    setError("");
    try {
      if (active) {
        await api.patch(`/discount-rules/${rule.id}`, { active: true });
      } else {
        await api.delete(`/discount-rules/${rule.id}`);
      }
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to update discount rule"));
    }
  }

  async function createPromo(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    const codeError = validatePromoCode(promoCode);
    if (codeError) {
      setError(codeError);
      return;
    }
    const value = discountInputToStored(promoType, promoValue);
    if (value === null || value <= 0) {
      setError(promoType === "percent" ? "Enter a percentage between 0 and 100" : "Enter a positive amount");
      return;
    }
    const minSubtotal = majorToCents(promoMinSubtotal || "0");
    if (minSubtotal === null) {
      setError("Enter a valid minimum subtotal");
      return;
    }
    const maxUses = Number(promoMaxUses || "0");
    if (!Number.isInteger(maxUses) || maxUses < 0) {
      setError("Max uses must be 0 (unlimited) or a positive whole number");
      return;
    }
    if (promoStartsAt && promoEndsAt && new Date(promoEndsAt) <= new Date(promoStartsAt)) {
      setError("End date must be after the start date");
      return;
    }
    setSaving(true);
    try {
      await api.post("/promo-codes", {
        code: normalizePromoCode(promoCode),
        description: promoDescription.trim(),
        discount_type: promoType,
        value,
        min_subtotal: minSubtotal,
        starts_at: promoStartsAt ? toIso(promoStartsAt) : undefined,
        ends_at: promoEndsAt ? toIso(promoEndsAt) : undefined,
        max_uses: maxUses,
      });
      setPromoCode("");
      setPromoDescription("");
      setPromoMinSubtotal("0");
      setPromoStartsAt("");
      setPromoEndsAt("");
      setPromoMaxUses("0");
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to create promo code"));
    } finally {
      setSaving(false);
    }
  }

  async function setPromoActive(promo: PromoCode, active: boolean) {
    setError("");
    try {
      if (active) {
        await api.patch(`/promo-codes/${promo.id}`, { active: true });
      } else {
        await api.delete(`/promo-codes/${promo.id}`);
      }
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to update promo code"));
    }
  }

  async function saveLoyalty(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    const earn = Number(earnPoints);
    const minPoints = Number(minRedeem);
    const maxPercent = Number(maxRedeem);
    const pointValueCents = majorToCents(pointValue);
    if (!Number.isInteger(earn) || earn < 0) {
      setError("Earn rate must be a whole number of 0 or more");
      return;
    }
    if (pointValueCents === null || pointValueCents <= 0) {
      setError("Point value must be a positive amount");
      return;
    }
    if (!Number.isInteger(minPoints) || minPoints < 0) {
      setError("Minimum redeem points must be a whole number of 0 or more");
      return;
    }
    if (!Number.isInteger(maxPercent) || maxPercent < 0 || maxPercent > 100) {
      setError("Maximum redeem percent must be a whole number between 0 and 100");
      return;
    }
    setSaving(true);
    try {
      await api.patch("/loyalty/settings", {
        enabled: loyaltyEnabled,
        earn_points_per_100: earn,
        point_value_cents: pointValueCents,
        min_redeem_points: minPoints,
        max_redeem_percent: maxPercent,
      });
      await load();
    } catch (e) {
      setError(errorMessage(e, "Failed to save loyalty settings"));
    } finally {
      setSaving(false);
    }
  }

  const productName = (id?: string) => products.find((product) => product.id === id)?.name || id || "—";

  return (
    <section className="mb-6">
      <div className="panel p-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <p className="eyebrow">Finance</p>
            <h2 className="mt-1 text-lg font-bold">Discounts &amp; loyalty</h2>
            <p className="mt-1 text-sm text-muted">
              Configure volume rules, promo codes and customer loyalty points.
            </p>
          </div>
          <div className="flex gap-2">
            {(["rules", "promos", "loyalty"] as PanelTab[]).map((value) => (
              <button
                key={value}
                type="button"
                className={tab === value ? "btn-primary py-1.5 text-xs" : "btn-secondary py-1.5 text-xs"}
                onClick={() => setTab(value)}
              >
                {value === "rules" ? "Volume rules" : value === "promos" ? "Promo codes" : "Loyalty"}
              </button>
            ))}
          </div>
        </div>

        {error && <p className="mt-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{error}</p>}

        {loading ? (
          <p className="mt-5 text-sm text-muted">Loading pricing configuration…</p>
        ) : tab === "rules" ? (
          <div className="mt-5 space-y-5">
            <form onSubmit={createRule} className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
              <input
                className="field"
                placeholder="Rule name (e.g. Cement bulk 10+)"
                aria-label="Rule name"
                value={ruleName}
                onChange={(e) => setRuleName(e.target.value)}
                required
              />
              <select
                className="field"
                aria-label="Rule scope"
                value={ruleScope}
                onChange={(e) => setRuleScope(e.target.value as DiscountScope)}
              >
                <option value="all">All products</option>
                <option value="category">Category</option>
                <option value="product">Product</option>
              </select>
              {ruleScope === "product" ? (
                <select
                  className="field"
                  aria-label="Rule product"
                  value={ruleProductId}
                  onChange={(e) => setRuleProductId(e.target.value)}
                >
                  <option value="">Choose product</option>
                  {products.map((product) => (
                    <option key={product.id} value={product.id}>
                      {product.name}
                    </option>
                  ))}
                </select>
              ) : ruleScope === "category" ? (
                <input
                  className="field"
                  placeholder="Category"
                  aria-label="Rule category"
                  value={ruleCategory}
                  onChange={(e) => setRuleCategory(e.target.value)}
                />
              ) : (
                <input className="field" aria-label="Rule target" value="Entire catalogue" disabled />
              )}
              <label className="text-xs font-semibold text-muted">
                Min qty
                <input
                  className="field mt-1"
                  type="number"
                  min="1"
                  step="1"
                  aria-label="Minimum quantity"
                  value={ruleMinQty}
                  onChange={(e) => setRuleMinQty(e.target.value)}
                  required
                />
              </label>
              <label className="text-xs font-semibold text-muted">
                Discount type
                <select
                  className="field mt-1"
                  aria-label="Rule discount type"
                  value={ruleType}
                  onChange={(e) => {
                    const next = e.target.value as DiscountType;
                    setRuleType(next);
                    setRuleValue(next === "percent" ? "10" : "5.00");
                  }}
                >
                  <option value="percent">Percent</option>
                  <option value="fixed">Fixed amount</option>
                </select>
              </label>
              <label className="text-xs font-semibold text-muted">
                {ruleType === "percent" ? "Percent off" : "Amount off (KSh)"}
                <input
                  className="field mt-1"
                  type="number"
                  min="0"
                  step={ruleType === "percent" ? "0.01" : "0.01"}
                  max={ruleType === "percent" ? "100" : undefined}
                  aria-label="Rule value"
                  value={ruleValue}
                  onChange={(e) => setRuleValue(e.target.value)}
                  required
                />
              </label>
              <label className="text-xs font-semibold text-muted">
                Priority
                <input
                  className="field mt-1"
                  type="number"
                  step="1"
                  aria-label="Rule priority"
                  value={rulePriority}
                  onChange={(e) => setRulePriority(e.target.value)}
                />
              </label>
              <div className="flex items-end sm:col-span-2 xl:col-span-1">
                <button className="btn-primary w-full" disabled={saving}>
                  <Plus size={15} /> {saving ? "Saving…" : "Add rule"}
                </button>
              </div>
            </form>

            {rules.length === 0 ? (
              <p className="text-sm text-muted">No volume discount rules configured yet.</p>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-sm">
                  <thead className="text-xs uppercase text-muted">
                    <tr>
                      <th className="py-2">Name</th>
                      <th className="py-2">Applies to</th>
                      <th className="py-2 text-right">Min qty</th>
                      <th className="py-2 text-right">Discount</th>
                      <th className="py-2 text-right">Priority</th>
                      <th className="py-2 text-right">Status</th>
                      <th className="py-2 text-right">Action</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rules.map((rule) => (
                      <tr key={rule.id} className="border-t border-border-subtle">
                        <td className="py-3 font-semibold">{rule.name}</td>
                        <td className="py-3 capitalize text-muted">
                          {rule.scope === "product"
                            ? `Product · ${productName(rule.product_id)}`
                            : rule.scope === "category"
                              ? `Category · ${rule.category}`
                              : "All products"}
                        </td>
                        <td className="py-3 text-right">{rule.min_quantity}</td>
                        <td className="py-3 text-right">{formatDiscountValue(rule.discount_type, rule.value)}</td>
                        <td className="py-3 text-right">{rule.priority}</td>
                        <td className="py-3 text-right">{rule.active ? "Active" : "Disabled"}</td>
                        <td className="py-3 text-right">
                          <button
                            type="button"
                            className="btn-secondary py-1.5 text-xs"
                            onClick={() => setRuleActive(rule, !rule.active)}
                          >
                            {rule.active ? <Power size={13} /> : <RotateCcw size={13} />}
                            {rule.active ? "Disable" : "Enable"}
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        ) : tab === "promos" ? (
          <div className="mt-5 space-y-5">
            <form onSubmit={createPromo} className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
              <input
                className="field uppercase"
                placeholder="Code (e.g. SAVE10)"
                aria-label="Promo code"
                value={promoCode}
                onChange={(e) => setPromoCode(e.target.value)}
                required
              />
              <input
                className="field"
                placeholder="Description (optional)"
                aria-label="Promo description"
                value={promoDescription}
                onChange={(e) => setPromoDescription(e.target.value)}
              />
              <label className="text-xs font-semibold text-muted">
                Discount type
                <select
                  className="field mt-1"
                  aria-label="Promo discount type"
                  value={promoType}
                  onChange={(e) => {
                    const next = e.target.value as DiscountType;
                    setPromoType(next);
                    setPromoValue(next === "percent" ? "10" : "5.00");
                  }}
                >
                  <option value="percent">Percent</option>
                  <option value="fixed">Fixed amount</option>
                </select>
              </label>
              <label className="text-xs font-semibold text-muted">
                {promoType === "percent" ? "Percent off" : "Amount off (KSh)"}
                <input
                  className="field mt-1"
                  type="number"
                  min="0"
                  step="0.01"
                  max={promoType === "percent" ? "100" : undefined}
                  aria-label="Promo value"
                  value={promoValue}
                  onChange={(e) => setPromoValue(e.target.value)}
                  required
                />
              </label>
              <label className="text-xs font-semibold text-muted">
                Minimum subtotal (KSh)
                <input
                  className="field mt-1"
                  type="number"
                  min="0"
                  step="0.01"
                  aria-label="Promo minimum subtotal"
                  value={promoMinSubtotal}
                  onChange={(e) => setPromoMinSubtotal(e.target.value)}
                />
              </label>
              <label className="text-xs font-semibold text-muted">
                Starts at
                <input
                  className="field mt-1"
                  type="datetime-local"
                  aria-label="Promo starts at"
                  value={promoStartsAt}
                  onChange={(e) => setPromoStartsAt(e.target.value)}
                />
              </label>
              <label className="text-xs font-semibold text-muted">
                Ends at
                <input
                  className="field mt-1"
                  type="datetime-local"
                  aria-label="Promo ends at"
                  value={promoEndsAt}
                  onChange={(e) => setPromoEndsAt(e.target.value)}
                />
              </label>
              <label className="text-xs font-semibold text-muted">
                Max uses (0 = unlimited)
                <input
                  className="field mt-1"
                  type="number"
                  min="0"
                  step="1"
                  aria-label="Promo max uses"
                  value={promoMaxUses}
                  onChange={(e) => setPromoMaxUses(e.target.value)}
                />
              </label>
              <div className="flex items-end sm:col-span-2 xl:col-span-1">
                <button className="btn-primary w-full" disabled={saving}>
                  <Plus size={15} /> {saving ? "Saving…" : "Add promo code"}
                </button>
              </div>
            </form>

            {promos.length === 0 ? (
              <p className="text-sm text-muted">No promo codes configured yet.</p>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-sm">
                  <thead className="text-xs uppercase text-muted">
                    <tr>
                      <th className="py-2">Code</th>
                      <th className="py-2">Description</th>
                      <th className="py-2 text-right">Discount</th>
                      <th className="py-2 text-right">Min subtotal</th>
                      <th className="py-2">Window</th>
                      <th className="py-2 text-right">Uses</th>
                      <th className="py-2 text-right">Status</th>
                      <th className="py-2 text-right">Action</th>
                    </tr>
                  </thead>
                  <tbody>
                    {promos.map((promo) => (
                      <tr key={promo.id} className="border-t border-border-subtle">
                        <td className="py-3 font-mono font-semibold">{promo.code}</td>
                        <td className="max-w-48 py-3 text-muted">{promo.description || "—"}</td>
                        <td className="py-3 text-right">{formatDiscountValue(promo.discount_type, promo.value)}</td>
                        <td className="py-3 text-right">
                          {promo.min_subtotal > 0 ? formatDiscountValue("fixed", promo.min_subtotal) : "—"}
                        </td>
                        <td className="py-3 text-xs text-muted">
                          {promo.starts_at || promo.ends_at
                            ? `${formatDateTime(promo.starts_at)} → ${formatDateTime(promo.ends_at)}`
                            : "Always"}
                        </td>
                        <td className="py-3 text-right">
                          {promo.used_count}/{promo.max_uses > 0 ? promo.max_uses : "∞"}
                        </td>
                        <td className="py-3 text-right">{promo.active ? "Active" : "Disabled"}</td>
                        <td className="py-3 text-right">
                          <button
                            type="button"
                            className="btn-secondary py-1.5 text-xs"
                            onClick={() => setPromoActive(promo, !promo.active)}
                          >
                            {promo.active ? <Power size={13} /> : <RotateCcw size={13} />}
                            {promo.active ? "Disable" : "Enable"}
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        ) : (
          <form onSubmit={saveLoyalty} className="mt-5 space-y-4">
            <label className="flex items-start gap-2 text-sm">
              <input
                type="checkbox"
                className="mt-0.5"
                checked={loyaltyEnabled}
                onChange={(e) => setLoyaltyEnabled(e.target.checked)}
              />
              <span>
                Enable loyalty programme
                <span className="block text-xs text-subtle">
                  Points accrue on completed cash and credit sales to selected customers.
                </span>
              </span>
            </label>
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
              <label className="text-xs font-semibold text-muted">
                Points earned per KSh 100 spent
                <input
                  className="field mt-1"
                  type="number"
                  min="0"
                  step="1"
                  aria-label="Points earned per 100"
                  value={earnPoints}
                  onChange={(e) => setEarnPoints(e.target.value)}
                  disabled={!loyaltyLoaded}
                  required
                />
              </label>
              <label className="text-xs font-semibold text-muted">
                Value of 1 point (KSh)
                <input
                  className="field mt-1"
                  type="number"
                  min="0.01"
                  step="0.01"
                  aria-label="Point value"
                  value={pointValue}
                  onChange={(e) => setPointValue(e.target.value)}
                  disabled={!loyaltyLoaded}
                  required
                />
              </label>
              <label className="text-xs font-semibold text-muted">
                Minimum points to redeem
                <input
                  className="field mt-1"
                  type="number"
                  min="0"
                  step="1"
                  aria-label="Minimum redeem points"
                  value={minRedeem}
                  onChange={(e) => setMinRedeem(e.target.value)}
                  disabled={!loyaltyLoaded}
                  required
                />
              </label>
              <label className="text-xs font-semibold text-muted">
                Max redeem % of subtotal
                <input
                  className="field mt-1"
                  type="number"
                  min="0"
                  max="100"
                  step="1"
                  aria-label="Maximum redeem percent"
                  value={maxRedeem}
                  onChange={(e) => setMaxRedeem(e.target.value)}
                  disabled={!loyaltyLoaded}
                  required
                />
              </label>
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <button className="btn-primary" disabled={saving || !loyaltyLoaded}>
                {saving ? "Saving…" : "Save loyalty settings"}
              </button>
              <p className="text-xs text-muted">
                1 point = {formatDiscountValue("fixed", (majorToCents(pointValue || "0") ?? 0))} · Earn{" "}
                {earnPoints || "0"} points per KSh 100 · Redeem up to {maxRedeem || "0"}% of subtotal
              </p>
            </div>
            <p className="text-xs text-subtle">
              Redemption is capped by the remaining total after volume rules and promo codes.
              Points are not reversed automatically when a sale is returned.
            </p>
          </form>
        )}
      </div>
    </section>
  );
}
