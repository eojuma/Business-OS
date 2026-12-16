"use client";

import { Suspense, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api } from "@/lib/api";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";
import { WalletCards } from "lucide-react";
import { CustomerAgingReport } from "@/components/customer-aging-report";
import { ExportButton } from "@/components/export-button";
import { SearchFilterNotice } from "@/components/search-filter-notice";
import { matchesSearch } from "@/lib/search";

interface Customer {
  id: string;
  name: string;
  phone: string;
  balance: number; // cents
  credit_limit: number; // cents
  credit_hold?: boolean;
  reminders_opt_out?: boolean;
}

function formatMoney(cents: number): string {
  return (cents / 100).toFixed(2);
}

/** Customer list with role-gated creation and payment controls. */
export default function CustomersPage() {
  return (
    <Suspense fallback={<p role="status" className="text-muted">Loading customers…</p>}>
      <CustomersContent />
    </Suspense>
  );
}

function CustomersContent() {
  const { can } = usePermissions();
  const searchParams = useSearchParams();
  const searchFilter = (searchParams.get("search") ?? "").trim();
  const canRead = can(PERMISSIONS.customersRead);
  const canManage = can(PERMISSIONS.customersManage);
  const canPay = can(PERMISSIONS.customersPayment);
  const [customers, setCustomers] = useState<Customer[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const [name, setName] = useState("");
  const [phone, setPhone] = useState("");
  const [creditLimitInput, setCreditLimitInput] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [formError, setFormError] = useState("");
  const [paying, setPaying] = useState<string | null>(null);
  const [paymentAmount, setPaymentAmount] = useState("");
  const [tab, setTab] = useState<"customers" | "aging">("customers");
  const [creditHold, setCreditHold] = useState(false);
  const [remindersOptOut, setRemindersOptOut] = useState(false);

  /** Loads the customer list for the signed-in workspace. */
  async function loadCustomers() {
    try {
      const res = await api.get("/customers");
      setCustomers(res.data.data || []);
    } catch (err: any) {
      setError(err.response?.data?.error || "Failed to load customers");
    } finally {
      setLoading(false);
    }
  }

  /** Records a customer payment when the role allows it. */
  async function recordPayment(customerId: string) {
    const amount = Math.round(Number(paymentAmount) * 100);
    if (!amount || amount <= 0) { setFormError("Enter a valid payment amount"); return; }
    try {
      await api.post(`/customers/${customerId}/payments`, { amount });
      setPaying(null); setPaymentAmount(""); await loadCustomers();
    } catch (err: any) { setFormError(err.response?.data?.error || "Failed to record payment"); }
  }

  useEffect(() => {
    loadCustomers();
  }, []);

  /** Creates a customer from the add form. */
  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setFormError("");
    setSubmitting(true);

    try {
      
      const limitCents = creditLimitInput
        ? Math.round(parseFloat(creditLimitInput) * 100)
        : 0;

      await api.post("/customers", {
        name,
        phone,
        credit_limit: limitCents,
        credit_hold: creditHold,
        reminders_opt_out: remindersOptOut,
      });

      setName("");
      setPhone("");
      setCreditLimitInput("");
      setCreditHold(false);
      setRemindersOptOut(false);
      await loadCustomers();
    } catch (err: any) {
      setFormError(err.response?.data?.error || "Failed to add customer");
    } finally {
      setSubmitting(false);
    }
  }

  /** Toggles credit hold or reminder opt-out for a customer. */
  async function toggleFlag(id: string, field: "credit_hold" | "reminders_opt_out", value: boolean) {
    try {
      await api.patch(`/customers/${id}`, { [field]: value });
      await loadCustomers();
    } catch (err: any) {
      setFormError(err.response?.data?.error || "Failed to update customer");
    }
  }

  const visibleCustomers = customers.filter((c) =>
    matchesSearch([c.name, c.phone], searchFilter),
  );

  if (!canRead) {
    return <div className="panel p-6 text-sm text-muted">Your role does not have access to customers.</div>;
  }

  return (
    <main className="min-h-screen p-8">
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-2xl font-semibold">Customers</h1>
        <ExportButton entity="customers" />
      </div>
      <SearchFilterNotice />
      <div className="mb-6 flex gap-2">
        <button type="button" onClick={() => setTab("customers")} className={tab === "customers" ? "btn-primary" : "btn-secondary"}>
          Customers
        </button>
        <button type="button" onClick={() => setTab("aging")} className={tab === "aging" ? "btn-primary" : "btn-secondary"}>
          Aging
        </button>
      </div>

      {tab === "aging" ? (
        <CustomerAgingReport />
      ) : (
      <>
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
          placeholder="Name"
          value={name}
          onChange={(e) => setName(e.target.value)}
          className="rounded border border-border px-3 py-2"
          required
        />
        <input
          type="text"
          placeholder="Phone"
          value={phone}
          onChange={(e) => setPhone(e.target.value)}
          className="rounded border border-border px-3 py-2"
        />
        <input
          type="text"
          placeholder="Credit limit (KSh, e.g. 20000 — leave blank for no credit)"
          value={creditLimitInput}
          onChange={(e) => setCreditLimitInput(e.target.value)}
          className="rounded border border-border px-3 py-2 sm:col-span-2"
        />
        <label className="flex items-center gap-2 text-sm sm:col-span-2">
          <input type="checkbox" checked={creditHold} onChange={(e) => setCreditHold(e.target.checked)} />
          Put on credit hold (blocks new credit sales unless overridden)
        </label>
        <label className="flex items-center gap-2 text-sm sm:col-span-2">
          <input type="checkbox" checked={remindersOptOut} onChange={(e) => setRemindersOptOut(e.target.checked)} />
          Opt out of payment reminders
        </label>
        <button
          type="submit"
          disabled={submitting}
          className="rounded bg-brand-600 px-3 py-2 text-white disabled:opacity-50 sm:col-span-2"
        >
          {submitting ? "Adding..." : "Add customer"}
        </button>
      </form>
      )}

      {loading ? (
        <p>Loading customers...</p>
      ) : error ? (
        <p className="text-danger">{error}</p>
      ) : visibleCustomers.length === 0 ? (
        <p className="text-muted">
          {searchFilter
            ? `No customers match “${searchFilter}”. Try a different name or phone.`
            : "No customers yet — add your first one above."}
        </p>
      ) : (
        <table className="w-full max-w-2xl border-collapse text-left">
          <thead>
            <tr className="border-b border-border-subtle text-sm text-muted">
              <th className="py-2">Name</th>
              <th className="py-2">Phone</th>
              <th className="py-2 text-right">Balance owed</th>
              <th className="py-2 text-right">Credit limit</th>
              {canManage && <th className="py-2 text-center">Controls</th>}
              {canPay && <th className="py-2 text-right">Action</th>}
            </tr>
          </thead>
          <tbody>
            {visibleCustomers.map((c) => (
              <tr key={c.id} className="border-b border-border-subtle">
                <td className="py-2">{c.name}</td>
                <td className="py-2">{c.phone || "—"}</td>
                <td className="py-2 text-right">
                  <span className={c.balance > 0 ? "text-warning-strong" : "text-subtle"}>
                    KSh {formatMoney(c.balance)}
                  </span>
                </td>
                <td className="py-2 text-right text-subtle">
                  KSh {formatMoney(c.credit_limit)}
                </td>
                {canManage && <td className="py-2 text-center">
                  <div className="flex flex-wrap items-center justify-center gap-2 text-xs">
                    <button type="button" className={c.credit_hold ? "btn-primary py-1 px-2" : "btn-secondary py-1 px-2"} onClick={() => toggleFlag(c.id, "credit_hold", !c.credit_hold)}>
                      {c.credit_hold ? "On hold" : "Hold"}
                    </button>
                    <button type="button" className={c.reminders_opt_out ? "btn-primary py-1 px-2" : "btn-secondary py-1 px-2"} onClick={() => toggleFlag(c.id, "reminders_opt_out", !c.reminders_opt_out)}>
                      {c.reminders_opt_out ? "No reminders" : "Reminders"}
                    </button>
                  </div>
                </td>}
                {canPay && <td className="py-2 text-right">
                  {paying === c.id ? <span className="inline-flex gap-2"><input className="field w-28 py-1.5" type="number" min="0.01" step="0.01" placeholder="KSh" value={paymentAmount} onChange={(e) => setPaymentAmount(e.target.value)} /><button className="btn-primary py-1.5" onClick={() => recordPayment(c.id)}>Pay</button></span> : <button className="btn-secondary py-1.5" disabled={c.balance <= 0} onClick={() => setPaying(c.id)}><WalletCards size={15}/> Payment</button>}
                </td>}
              </tr>
            ))}
          </tbody>
        </table>
      )}
      </>
      )}
    </main>
  );
}
