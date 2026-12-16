"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api } from "@/lib/api";
import { CashFlowChart } from "@/components/cash-flow-chart";
import { ExportButton } from "@/components/export-button";
import { PageHeader, StatCard, formatMoney } from "@/components/app-shell";
import { forecastLabel, type CashFlowForecast } from "@/lib/forecast";
import { bankTransferMessage } from "@/lib/payments";
import { useLocations } from "@/hooks/useLocations";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";
import {
  ArrowDownLeft,
  ArrowUpRight,
  Building2,
  CheckCircle2,
  CircleDollarSign,
  FileSpreadsheet,
  HelpCircle,
  Plus,
  Receipt,
  Smartphone,
  Upload,
  Wallet,
} from "lucide-react";

type Summary = {
  revenue: number;
  cost_of_goods: number;
  gross_profit: number;
  expenses: number;
  net_profit: number;
  purchase_payments: number;
  cash_flow: number;
};

type Expense = {
  id: string;
  category: string;
  description: string;
  amount: number;
  incurred_at: string;
};

type MpesaTx = {
  id: string;
  transaction_type: string;
  checkout_request_id: string;
  mpesa_receipt_number: string;
  phone_number: string;
  amount: number;
  status: string;
  reconciliation_status: string;
  account_reference: string;
  created_at: string;
};

type BankTx = {
  id: string;
  bank_name: string;
  reference: string;
  type: "inflow" | "outflow";
  amount: number;
  description: string;
  transacted_at: string;
  reconciliation_status: string;
};

type ReviewItem = {
  id: string;
  source: "mpesa" | "bank";
  reference: string;
  counterparty: string;
  amount: number;
  type: string;
  description: string;
  transacted_at: string;
  status: string;
  // Gateway status for M-Pesa rows; pending rows cannot be reconciled yet.
  transaction_status: string;
};

type TabType = "overview" | "forecast" | "mpesa" | "bank" | "review";

const TAB_LABELS: Record<TabType, string> = {
  overview: "Overview & Expenses",
  forecast: "Cash Flow Forecast",
  mpesa: "M-Pesa Payments",
  bank: "Bank Transfers",
  review: "Review Queue",
};

/** Convert a decimal-string amount to integer cents without floating-point rounding. */
function parseCents(input: string): number {
  // Reject trailing garbage such as "12abc" instead of silently truncating it.
  const t = input.trim();
  if (!/^\d+(\.\d{1,2})?$/.test(t)) return 0;
  const [intPart, fracPart = ""] = t.split(".");
  const cents = Number(intPart) * 100 + Number((fracPart + "00").slice(0, 2));
  return Number.isSafeInteger(cents) ? cents : 0;
}

export default function FinancePage() {
  const { can } = usePermissions();
  const { selectedId } = useLocations();
  // Finance (summary and expenses) and payments are separate grants: a cashier
  // holds payments:read/manage without finance:read/manage and must still be
  // able to use the payment tabs.
  const canFinanceView = can(PERMISSIONS.financeRead);
  const canFinanceManage = can(PERMISSIONS.financeManage);
  const canPaymentView = can(PERMISSIONS.paymentRead);
  const canPaymentManage = can(PERMISSIONS.paymentManage);
  const canView = canFinanceView || canPaymentView;

  const [activeTab, setActiveTab] = useState<TabType>("overview");
  const [d, setD] = useState<Summary | null>(null);
  const [expenses, setExpenses] = useState<Expense[]>([]);
  const [mpesaTxs, setMpesaTxs] = useState<MpesaTx[]>([]);
  const [bankTxs, setBankTxs] = useState<BankTx[]>([]);
  const [reviewItems, setReviewItems] = useState<ReviewItem[]>([]);
  const [error, setError] = useState("");
  const [forecast, setForecast] = useState<CashFlowForecast | null>(null);
  const [forecastLoading, setForecastLoading] = useState(false);
  const [forecastError, setForecastError] = useState("");
  const [forecastOpening, setForecastOpening] = useState("0");
  const [forecastOpeningCents, setForecastOpeningCents] = useState(0);
  const [message, setMessage] = useState("");
  // Non-fatal results, such as a statement import that rejected some rows.
  const [warning, setWarning] = useState("");
  // Submission failures are rendered inside the open modal so they are not
  // hidden behind the backdrop.
  const [modalError, setModalError] = useState("");
  // Request counter held in a ref so callbacks always compare against the
  // latest value (state captured in a closure would be stale).
  const requestVersion = useRef(0);
  // The tab that is active right now. Submission callbacks refresh this tab,
  // not the one captured when the request started, so switching tabs mid-flight
  // cannot reload the wrong resource or discard the new tab's load.
  const activeTabRef = useRef<TabType>("overview");
  // Ownership token for modal submissions. Opening another modal or cancelling
  // invalidates the token, so a slow completion cannot close or error a newer
  // modal.
  const submissionToken = useRef(0);

  // Only tabs the role can actually use. The overview tab is finance-gated;
  // the payment tabs are payment-gated.
  const visibleTabs = useMemo<TabType[]>(() => {
    const tabs: TabType[] = [];
    if (canFinanceView) tabs.push("overview", "forecast");
    if (canPaymentView) tabs.push("mpesa", "bank", "review");
    return tabs;
  }, [canFinanceView, canPaymentView]);

  // Selecting an unauthorized tab (for example before the role resolves) must
  // not leave the page on a panel the user cannot load.
  useEffect(() => {
    if (visibleTabs.length === 0 || visibleTabs.includes(activeTab)) return;
    activeTabRef.current = visibleTabs[0];
    setActiveTab(visibleTabs[0]);
  }, [visibleTabs, activeTab]);

  /** Point the reload helper at the new tab before React renders it. */
  function selectTab(tab: TabType) {
    activeTabRef.current = tab;
    setActiveTab(tab);
  }

  /** Move between same-route tabs with the keyboard. */
  function onTabKeyDown(e: React.KeyboardEvent<HTMLDivElement>) {
    const order: TabType[] = visibleTabs.length > 0 ? visibleTabs : ["overview"];
    const idx = order.indexOf(activeTab);
    let next = -1;
    if (e.key === "ArrowRight") next = (idx + 1) % order.length;
    else if (e.key === "ArrowLeft") next = (idx - 1 + order.length) % order.length;
    else if (e.key === "Home") next = 0;
    else if (e.key === "End") next = order.length - 1;
    if (next < 0) return;
    e.preventDefault();
    selectTab(order[next]);
    document.getElementById(`tab-${order[next]}`)?.focus();
  }
  // Reuse one STK idempotency key across retries of the same attempt (same
  // phone and amount) so a retried submit cannot prompt the customer twice.
  const stkKeyRef = useRef<{ signature: string; key: string }>({ signature: "", key: "" });

  // Modals
  const [showExpenseForm, setShowExpenseForm] = useState(false);
  const [category, setCategory] = useState("Operations");
  const [description, setDescription] = useState("");
  const [amount, setAmount] = useState("");

  // M-Pesa STK modal
  const [showSTKModal, setShowSTKModal] = useState(false);
  const [stkPhone, setStkPhone] = useState("");
  const [stkAmount, setStkAmount] = useState("");
  const [stkRef, setStkRef] = useState("");
  // A second STK submit while one is in flight would replace the submission
  // token, so the first success could no longer close the modal or refresh.
  const [stkSubmitting, setStkSubmitting] = useState(false);

  // Bank manual modal
  const [showBankManualModal, setShowBankManualModal] = useState(false);
  const [bankName, setBankName] = useState("");
  const [bankRef, setBankRef] = useState("");
  const [bankType, setBankType] = useState<"inflow" | "outflow">("inflow");
  const [bankAmount, setBankAmount] = useState("");
  const [bankDesc, setBankDesc] = useState("");
  // Empty means "leave it unmatched"; only an explicit expense intent lets the
  // backend auto-book an outflow as an operating expense.
  const [bankIntent, setBankIntent] = useState<"unassigned" | "expense">("unassigned");

  // Bank statement upload modal
  const [showStatementModal, setShowStatementModal] = useState(false);
  const [statementBank, setStatementBank] = useState("");
  const [statementFile, setStatementFile] = useState<File | null>(null);

  // Review reconcile modal
  const [reconcileTarget, setReconcileTarget] = useState<ReviewItem | null>(null);
  const [recType, setRecType] = useState<"invoice" | "customer_credit" | "expense" | "supplier_payment" | "dismiss">("invoice");
  const [recTargetID, setRecTargetID] = useState("");
  const [recExpenseCategory, setRecExpenseCategory] = useState("Operations");
  const [recNote, setRecNote] = useState("");

  /** Loads summary and tab data for whichever tab is active now. */
  const loadData = useCallback(async () => {
    const tab = activeTabRef.current;
    const myVersion = ++requestVersion.current;
    setError("");
    try {
      if (tab === "overview") {
        const [s, e] = await Promise.all([api.get("/finance/summary", { params: selectedId ? { location_id: selectedId } : {} }), api.get("/finance/expenses")]);
        if (myVersion !== requestVersion.current) return;
        setD(s.data.data);
        setExpenses(e.data.data || []);
      } else if (tab === "mpesa") {
        const res = await api.get("/payments/mpesa/transactions");
        if (myVersion !== requestVersion.current) return;
        setMpesaTxs(res.data.data || []);
      } else if (tab === "bank") {
        const res = await api.get("/payments/bank/transactions");
        if (myVersion !== requestVersion.current) return;
        setBankTxs(res.data.data || []);
      } else if (tab === "review") {
        const res = await api.get("/payments/review-queue");
        if (myVersion !== requestVersion.current) return;
        setReviewItems(res.data.data || []);
      }
    } catch (e: any) {
      if (myVersion !== requestVersion.current) return;
      setError(e.response?.data?.error || "Failed to load data");
    }
  }, [selectedId]);

  useEffect(() => {
    if (activeTab !== "forecast" || !canFinanceView) return;
    let active = true;
    setForecastLoading(true);
    setForecastError("");
    const params: Record<string, string | number> = { opening_cash: forecastOpeningCents };
    if (selectedId) params.location_id = selectedId;
    api.get("/finance/cash-flow-forecast", { params })
      .then((res) => { if (active) setForecast(res.data.data); })
      .catch((e) => { if (active) setForecastError(e.response?.data?.error || "Failed to load cash flow forecast"); })
      .finally(() => { if (active) setForecastLoading(false); });
    return () => { active = false; };
  }, [activeTab, canFinanceView, selectedId, forecastOpeningCents]);

  // Point at the active tab, invalidate any in-flight load, and clear stale
  // banners when the tab changes or access is first granted.
  useEffect(() => {
    activeTabRef.current = activeTab;
    requestVersion.current += 1;
    setMessage("");
    setWarning("");
    setError("");
    setModalError("");
    if (canView) void loadData();
  }, [activeTab, canView, loadData]);

  /** Record expense */
  async function submitExpense(e: React.FormEvent) {
    e.preventDefault();
    const token = ++submissionToken.current;
    setModalError("");
    const cents = parseCents(amount);
    if (!cents) {
      setModalError("Enter a valid amount");
      return;
    }
    try {
      await api.post("/finance/expenses", { category, description, amount: cents });
      await loadData();
      if (token !== submissionToken.current) return;
      setAmount("");
      setDescription("");
      setShowExpenseForm(false);
      setMessage(`Expense recorded successfully for ${formatMoney(cents)}.`);
    } catch (e: any) {
      if (token !== submissionToken.current) return;
      setModalError(e.response?.data?.error || "Failed to save expense");
    }
  }

  /** Send M-Pesa STK push */
  async function submitSTK(e: React.FormEvent) {
    e.preventDefault();
    // Ignore a second submit while the first prompt is in flight: replacing the
    // token here would strand the first response.
    if (stkSubmitting) return;
    const token = ++submissionToken.current;
    setModalError("");
    const cents = parseCents(stkAmount);
    if (!cents) {
      setModalError("Enter a valid amount");
      return;
    }
    if (cents % 100 !== 0) {
      setModalError("M-Pesa accepts whole shillings only");
      return;
    }
    setStkSubmitting(true);
    try {
      const reference = stkRef.trim() || "BusinessOS";
      const signature = `${stkPhone}|${cents}|${reference}`;
      if (stkKeyRef.current.signature !== signature) {
        const random =
          typeof crypto !== "undefined" && "randomUUID" in crypto
            ? crypto.randomUUID()
            : `${Date.now()}-${Math.random().toString(36).slice(2)}`;
        stkKeyRef.current = { signature, key: `stk-${random}` };
      }
      await api.post("/payments/mpesa/stk-push", {
        phone_number: stkPhone,
        amount: cents,
        account_reference: reference,
        transaction_desc: "Direct M-Pesa Payment",
        idempotency_key: stkKeyRef.current.key,
      });
      // A new attempt after a successful initiation gets a fresh key.
      stkKeyRef.current = { signature: "", key: "" };
      // Refresh even if the modal was cancelled: the prompt was still sent.
      await loadData();
      if (token !== submissionToken.current) return;
      setShowSTKModal(false);
      setStkPhone("");
      setStkAmount("");
      setStkRef("");
      setMessage(`STK push for ${formatMoney(cents)} initiated! The customer will be prompted on their phone.`);
    } catch (e: any) {
      if (token !== submissionToken.current) return;
      setModalError(e.response?.data?.error || "Failed to initiate STK push");
    } finally {
      setStkSubmitting(false);
    }
  }

  /** Record manual bank transfer */
  async function submitBankManual(e: React.FormEvent) {
    e.preventDefault();
    const token = ++submissionToken.current;
    setModalError("");
    const cents = parseCents(bankAmount);
    if (!cents) {
      setModalError("Enter a valid amount");
      return;
    }
    try {
      const res = await api.post("/payments/bank/manual", {
        bank_name: bankName,
        reference: bankRef,
        type: bankType,
        amount: cents,
        description: bankDesc,
        settlement_intent: bankType === "outflow" ? bankIntent : "",
      });
      const tx = res.data.data as BankTx;
      // The transfer is saved even if the modal was cancelled, so refresh the
      // active tab regardless of the submission token.
      await loadData();
      if (token !== submissionToken.current) return;
      setShowBankManualModal(false);
      setBankRef("");
      setBankAmount("");
      setBankDesc("");
      setBankIntent("unassigned");
      setMessage(bankTransferMessage(tx.amount, tx.reconciliation_status));
    } catch (e: any) {
      if (token !== submissionToken.current) return;
      setModalError(e.response?.data?.error || "Failed to record bank transfer");
    }
  }

  /** Upload bank statement CSV */
  async function submitStatement(e: React.FormEvent) {
    e.preventDefault();
    const token = ++submissionToken.current;
    setModalError("");
    setWarning("");
    if (!statementFile) return;
    const formData = new FormData();
    formData.append("statement", statementFile);
    formData.append("bank_name", statementBank);

    try {
      const res = await api.post("/payments/bank/statement", formData, {
        headers: { "Content-Type": "multipart/form-data" },
      });
      const r = res.data.data;
      const rejected = Number(r.invalid_rows) || 0;
      const total = Number(r.total_rows) || 0;
      // Rows were inserted even if the modal was cancelled, so refresh before
      // the token check.
      await loadData();
      if (token !== submissionToken.current) return;
      setShowStatementModal(false);
      setStatementFile(null);
      setMessage(
        `Statement imported: ${r.imported} of ${total} row(s) added (${r.reconciled} auto-reconciled, ${r.unmatched} unmatched), ${r.skipped_duplicates} duplicate(s) skipped, ${rejected} rejected.`,
      );
      setWarning(
        rejected > 0
          ? `${rejected} row(s) were rejected. Correct them and upload the statement again.`
          : "",
      );
    } catch (e: any) {
      if (token !== submissionToken.current) return;
      setModalError(e.response?.data?.error || "Failed to import bank statement");
    }
  }

  /** Reconcile Review Item */
  async function submitReconcile(e: React.FormEvent) {
    e.preventDefault();
    const token = ++submissionToken.current;
    setModalError("");
    if (!reconcileTarget) return;
    if (
      reconcileTarget.type === "outflow" &&
      (recType === "invoice" || recType === "customer_credit")
    ) {
      setModalError("An outflow cannot be reconciled against an invoice or customer balance.");
      return;
    }
    if (
      reconcileTarget.type !== "outflow" &&
      (recType === "expense" || recType === "supplier_payment")
    ) {
      setModalError(recType === "supplier_payment"
        ? "An inflow cannot be reconciled as a supplier payment."
        : "An inflow cannot be booked as an operating expense.");
      return;
    }

    try {
      await api.post(`/payments/review-queue/${reconcileTarget.id}/reconcile`, {
        source: reconcileTarget.source,
        target_type: recType,
        target_id: recTargetID,
        expense_category: recExpenseCategory,
        note: recNote,
      });
      const label = recType === "invoice" ? "invoice settlement" :
                    recType === "customer_credit" ? "customer credit" :
                    recType === "expense" ? "operating expense" :
                    recType === "supplier_payment" ? "supplier payment" :
                    "manual resolution";
      // The settlement is committed even if the modal was cancelled.
      await loadData();
      if (token !== submissionToken.current) return;
      setReconcileTarget(null);
      setMessage(`Transaction successfully reconciled as ${label}.`);
    } catch (e: any) {
      if (token !== submissionToken.current) return;
      setModalError(e.response?.data?.error || "Failed to reconcile transaction");
    }
  }

  if (!canView) {
    return <div className="panel p-6 text-sm text-muted">Your role does not have access to finance or payments.</div>;
  }

  const x = d || {
    revenue: 0,
    cost_of_goods: 0,
    gross_profit: 0,
    expenses: 0,
    net_profit: 0,
    purchase_payments: 0,
    cash_flow: 0,
  };

  return (
    <>
      <PageHeader
        eyebrow="Money & Reconciliation"
        title="Finance & Payments"
        description="M-Pesa STK, C2B/B2C, bank statement reconciliation and operating expenses."
        action={
          activeTab === "overview" ? (
            <div className="flex flex-wrap gap-2">
              {canFinanceView && <ExportButton entity="expenses" label="Export expenses CSV" />}
              {canFinanceManage && (
                <button className="btn-primary" onClick={() => { submissionToken.current += 1; setModalError(""); setShowExpenseForm(true); }}>
                  <Plus size={16} /> Record expense
                </button>
              )}
            </div>
          ) : (activeTab === "mpesa" || activeTab === "bank") && canPaymentManage ? (
            <div className="flex flex-wrap gap-2">
              {activeTab === "mpesa" && canPaymentManage && (
                <button className="btn-primary" onClick={() => { submissionToken.current += 1; setModalError(""); setShowSTKModal(true); }}>
                  <Smartphone size={16} /> Initiate STK Push
                </button>
              )}
              {activeTab === "bank" && canPaymentManage && (
                <>
                  <button className="btn-secondary" onClick={() => { submissionToken.current += 1; setModalError(""); setShowStatementModal(true); }}>
                    <Upload size={16} /> Import Statement
                  </button>
                  <button className="btn-primary" onClick={() => { submissionToken.current += 1; setModalError(""); setShowBankManualModal(true); }}>
                    <Building2 size={16} /> Record Bank Transfer
                  </button>
                </>
              )}
            </div>
          ) : undefined
        }
      />

      {error && <p className="mb-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{error}</p>}
      {warning && (
        <p className="mb-4 rounded-lg bg-warning-soft p-3 text-sm text-warning-strong">{warning}</p>
      )}
      {message && <p className="mb-4 rounded-lg bg-primary-soft p-3 text-sm text-primary">{message}</p>}

      {/* Tabs */}
      <div
        role="tablist"
        aria-label="Finance sections"
        onKeyDown={onTabKeyDown}
        className="mb-6 flex border-b border-border-subtle"
      >
        {visibleTabs.map((tab) => (
          <button
            key={tab}
            onClick={() => selectTab(tab)}
            role="tab"
            id={`tab-${tab}`}
            aria-selected={activeTab === tab}
            aria-controls={`panel-${tab}`}
            tabIndex={activeTab === tab ? 0 : -1}
            className={`border-b-2 px-4 py-2.5 text-sm font-semibold transition-colors ${
              activeTab === tab
                ? "border-primary text-foreground"
                : "border-transparent text-muted hover:text-foreground"
            }`}
          >
            {TAB_LABELS[tab]}
          </button>
        ))}
      </div>

      {/* OVERVIEW & EXPENSES TAB */}
      {activeTab === "overview" && (
        <div role="tabpanel" id="panel-overview" aria-labelledby="tab-overview">
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard label="Revenue" value={formatMoney(x.revenue)} icon={ArrowUpRight} />
            <StatCard
              label="Net profit"
              value={formatMoney(x.net_profit)}
              note={`Gross ${formatMoney(x.gross_profit)}`}
              icon={CircleDollarSign}
            />
            <StatCard label="Operating expenses" value={formatMoney(x.expenses)} icon={Receipt} tone="amber" />
            <StatCard
              label="Cash flow"
              value={formatMoney(x.cash_flow)}
              note={`${formatMoney(x.purchase_payments)} paid to suppliers`}
              icon={Wallet}
              tone={x.cash_flow < 0 ? "amber" : "green"}
            />
          </div>

          {canFinanceManage && showExpenseForm && (
            <form
              onSubmit={submitExpense}
              onChange={() => setModalError("")}
              className="panel mt-6 grid gap-3 p-5 sm:grid-cols-3"
            >
              <select className="field" value={category} onChange={(e) => setCategory(e.target.value)}>
                <option>Operations</option>
                <option>Rent</option>
                <option>Utilities</option>
                <option>Transport</option>
                <option>Payroll</option>
                <option>Other</option>
              </select>
              <input
                className="field"
                placeholder="Description"
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
              <input
                className="field"
                type="number"
                min="0.01"
                step="0.01"
                placeholder="Amount (KSh)"
                value={amount}
                onChange={(e) => setAmount(e.target.value)}
                required
              />
              {modalError && (
                <p className="rounded-lg bg-danger-soft p-3 text-sm text-danger sm:col-span-3">
                  {modalError}
                </p>
              )}
              <div className="flex flex-wrap gap-2 sm:col-span-3">
                <button className="btn-primary">Save expense</button>
                <button
                  type="button"
                  className="btn-secondary"
                  onClick={() => {
                    submissionToken.current += 1;
                    setShowExpenseForm(false);
                    setModalError("");
                  }}
                >
                  Cancel
                </button>
              </div>
            </form>
          )}

          <section className="panel mt-6 overflow-hidden">
            <div className="border-b border-border-subtle p-5">
              <p className="eyebrow">Expense ledger</p>
              <h2 className="mt-1 text-lg font-bold">Recent expenses</h2>
            </div>
            {expenses.length === 0 ? (
              <p className="p-8 text-sm text-muted">No expenses recorded in this period.</p>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-left text-sm">
                  <thead className="bg-surface-muted text-xs uppercase text-muted">
                    <tr>
                      <th className="px-5 py-3">Date</th>
                      <th className="px-5 py-3">Category</th>
                      <th className="px-5 py-3">Description</th>
                      <th className="px-5 py-3 text-right">Amount</th>
                    </tr>
                  </thead>
                  <tbody>
                    {expenses.map((e) => (
                      <tr key={e.id} className="border-t border-border-subtle">
                        <td className="px-5 py-4 text-muted">
                          {new Date(e.incurred_at).toLocaleDateString("en-KE")}
                        </td>
                        <td className="px-5 py-4 font-semibold">{e.category}</td>
                        <td className="px-5 py-4 text-muted">{e.description || "—"}</td>
                        <td className="px-5 py-4 text-right font-semibold text-warning-strong">
                          -{formatMoney(e.amount)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </div>
      )}

      {/* M-PESA PAYMENTS TAB */}
      {activeTab === "mpesa" && (
        <section
          role="tabpanel"
          id="panel-mpesa"
          aria-labelledby="tab-mpesa"
          className="panel overflow-hidden"
        >
          <div className="flex items-center justify-between border-b border-border-subtle p-5">
            <div>
              <p className="eyebrow">Mobile Money</p>
              <h2 className="mt-1 text-lg font-bold">M-Pesa Transactions</h2>
            </div>
            <button className="btn-secondary py-1 text-xs" onClick={() => void loadData()}>
              Refresh
            </button>
          </div>
          {mpesaTxs.length === 0 ? (
            <p className="p-8 text-sm text-muted">No M-Pesa transactions found.</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="bg-surface-muted text-xs uppercase text-muted">
                  <tr>
                    <th className="px-5 py-3">Date</th>
                    <th className="px-5 py-3">Type</th>
                    <th className="px-5 py-3">Receipt / Ref</th>
                    <th className="px-5 py-3">Phone</th>
                    <th className="px-5 py-3 text-right">Amount</th>
                    <th className="px-5 py-3">Gateway Status</th>
                    <th className="px-5 py-3">Reconciliation</th>
                  </tr>
                </thead>
                <tbody>
                  {mpesaTxs.map((m) => (
                    <tr key={m.id} className="border-t border-border-subtle">
                      <td className="px-5 py-4 text-muted">
                        {new Date(m.created_at).toLocaleString("en-KE")}
                      </td>
                      <td className="px-5 py-4 font-semibold uppercase">{m.transaction_type}</td>
                      <td className="px-5 py-4 font-mono text-xs">
                        {m.mpesa_receipt_number || m.checkout_request_id || "—"}
                      </td>
                      <td className="px-5 py-4 text-muted">{m.phone_number}</td>
                      <td className="px-5 py-4 text-right font-semibold">
                        {formatMoney(m.amount)}
                      </td>
                      <td className="px-5 py-4">
                        <span
                          className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                            m.status === "completed"
                              ? "bg-success-soft text-success"
                              : m.status === "pending"
                              ? "bg-warning-soft text-warning-strong"
                              : "bg-danger-soft text-danger"
                          }`}
                        >
                          {m.status}
                        </span>
                      </td>
                      <td className="px-5 py-4">
                        <span
                          className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                            m.reconciliation_status === "reconciled"
                              ? "bg-primary-soft text-primary"
                              : m.reconciliation_status === "unmatched"
                              ? "bg-warning-soft text-warning-strong"
                              : "bg-surface-muted text-muted"
                          }`}
                        >
                          {m.reconciliation_status}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}

      {/* BANK TRANSFERS TAB */}
      {activeTab === "bank" && (
        <section
          role="tabpanel"
          id="panel-bank"
          aria-labelledby="tab-bank"
          className="panel overflow-hidden"
        >
          <div className="border-b border-border-subtle p-5">
            <p className="eyebrow">Bank Accounts</p>
            <h2 className="mt-1 text-lg font-bold">Bank Statement & Transfers</h2>
          </div>
          {bankTxs.length === 0 ? (
            <p className="p-8 text-sm text-muted">No bank transactions recorded or imported.</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="bg-surface-muted text-xs uppercase text-muted">
                  <tr>
                    <th className="px-5 py-3">Date</th>
                    <th className="px-5 py-3">Bank</th>
                    <th className="px-5 py-3">Reference</th>
                    <th className="px-5 py-3">Type</th>
                    <th className="px-5 py-3">Description</th>
                    <th className="px-5 py-3 text-right">Amount</th>
                    <th className="px-5 py-3">Reconciliation</th>
                  </tr>
                </thead>
                <tbody>
                  {bankTxs.map((b) => (
                    <tr key={b.id} className="border-t border-border-subtle">
                      <td className="px-5 py-4 text-muted">
                        {new Date(b.transacted_at).toLocaleDateString("en-KE")}
                      </td>
                      <td className="px-5 py-4 font-semibold">{b.bank_name || "—"}</td>
                      <td className="px-5 py-4 font-mono text-xs">{b.reference}</td>
                      <td className="px-5 py-4">
                        <span
                          className={`inline-flex items-center gap-1 text-xs font-semibold ${
                            b.type === "inflow" ? "text-success" : "text-warning-strong"
                          }`}
                        >
                          {b.type === "inflow" ? <ArrowDownLeft size={14} /> : <ArrowUpRight size={14} />}
                          {b.type}
                        </span>
                      </td>
                      <td className="px-5 py-4 text-muted">{b.description || "—"}</td>
                      <td className="px-5 py-4 text-right font-semibold">
                        {b.type === "outflow" ? `-${formatMoney(b.amount)}` : formatMoney(b.amount)}
                      </td>
                      <td className="px-5 py-4">
                        <span
                          className={`rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                            b.reconciliation_status === "reconciled"
                              ? "bg-primary-soft text-primary"
                              : b.reconciliation_status === "unmatched"
                              ? "bg-warning-soft text-warning-strong"
                              : "bg-surface-muted text-muted"
                          }`}
                        >
                          {b.reconciliation_status}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}

      {/* REVIEW QUEUE TAB */}
      {activeTab === "review" && (
        <section
          role="tabpanel"
          id="panel-review"
          aria-labelledby="tab-review"
          className="panel overflow-hidden"
        >
          <div className="border-b border-border-subtle p-5">
            <p className="eyebrow">Matching Queue</p>
            <h2 className="mt-1 text-lg font-bold">Unmatched Transactions</h2>
            <p className="mt-1 text-sm text-muted">
              Transactions received via M-Pesa or Bank that could not be automatically linked to an invoice or customer.
            </p>
          </div>
          {reviewItems.length === 0 ? (
            <p className="p-8 text-sm text-muted">Review queue is empty! All transactions are reconciled.</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="bg-surface-muted text-xs uppercase text-muted">
                  <tr>
                    <th className="px-5 py-3">Source</th>
                    <th className="px-5 py-3">Reference</th>
                    <th className="px-5 py-3">Party / Bank</th>
                    <th className="px-5 py-3">Description</th>
                    <th className="px-5 py-3 text-right">Amount</th>
                    <th className="px-5 py-3 text-right">Action</th>
                  </tr>
                </thead>
                <tbody>
                  {reviewItems.map((item) => (
                    <tr key={item.id} className="border-t border-border-subtle">
                      <td className="px-5 py-4 font-semibold uppercase">{item.source}</td>
                      <td className="px-5 py-4 font-mono text-xs">{item.reference}</td>
                      <td className="px-5 py-4">{item.counterparty || "—"}</td>
                      <td className="px-5 py-4 text-muted">{item.description || "—"}</td>
                      <td className="px-5 py-4 text-right font-semibold">{formatMoney(item.amount)}</td>
                      <td className="px-5 py-4 text-right">
                        {canPaymentManage &&
                          (item.transaction_status === "pending" ? (
                            <span className="text-xs text-muted">Awaiting result</span>
                          ) : (
                            <button
                              className="btn-secondary py-1 text-xs"
                              onClick={() => {
                                submissionToken.current += 1;
                                setModalError("");
                                setReconcileTarget(item);
                                setRecType(item.type === "outflow" ? "expense" : "invoice");
                                setRecTargetID("");
                                setRecNote(`Reconciled ${item.source} ref: ${item.reference}`);
                              }}
                            >
                              Reconcile
                            </button>
                          ))}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}

      {/* MODAL: M-Pesa STK Push */}
      {showSTKModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <form
            onSubmit={submitSTK}
            onChange={() => setModalError("")}
            className="panel w-full max-w-md p-6"
          >
            <h3 className="text-lg font-bold">Initiate M-Pesa STK Push</h3>
            <p className="mt-1 text-xs text-muted">
              Sends an instant payment prompt to the customer&apos;s phone.
            </p>
            <div className="mt-4 space-y-3">
              <div>
                <label className="block text-xs font-semibold text-muted">Customer Phone</label>
                <input
                  className="field mt-1"
                  placeholder="0712345678 or 254712345678"
                  value={stkPhone}
                  onChange={(e) => setStkPhone(e.target.value)}
                  required
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-muted">Amount (KSh)</label>
                <input
                  className="field mt-1"
                  type="number"
                  min="1"
                  step="1"
                  placeholder="100"
                  value={stkAmount}
                  onChange={(e) => setStkAmount(e.target.value)}
                  required
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-muted">Account Reference / Invoice #</label>
                <input
                  className="field mt-1"
                  placeholder="e.g. INV-2026-0001"
                  value={stkRef}
                  onChange={(e) => setStkRef(e.target.value)}
                />
              </div>
            </div>
            {modalError && (
              <p className="mt-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{modalError}</p>
            )}
            <div className="mt-6 flex justify-end gap-2">
              <button
                type="button"
                className="btn-secondary"
                onClick={() => {
                  submissionToken.current += 1;
                  setShowSTKModal(false);
                  setModalError("");
                }}
              >
                Cancel
              </button>
              <button className="btn-primary" disabled={stkSubmitting}>
                {stkSubmitting ? "Sending…" : "Send Prompt"}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* MODAL: Manual Bank Transfer */}
      {showBankManualModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <form
            onSubmit={submitBankManual}
            onChange={() => setModalError("")}
            className="panel w-full max-w-md p-6"
          >
            <h3 className="text-lg font-bold">Record Bank Transfer</h3>
            <div className="mt-4 space-y-3">
              <div>
                <label className="block text-xs font-semibold text-muted">Bank Name</label>
                <input
                  className="field mt-1"
                  placeholder="e.g. Equity Bank, KCB, Standard Chartered"
                  value={bankName}
                  onChange={(e) => setBankName(e.target.value)}
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-muted">Reference Number</label>
                <input
                  className="field mt-1"
                  placeholder="Unique bank transfer reference"
                  value={bankRef}
                  onChange={(e) => setBankRef(e.target.value)}
                  required
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-muted">Type</label>
                <select
                  className="field mt-1"
                  value={bankType}
                  onChange={(e) => setBankType(e.target.value as "inflow" | "outflow")}
                >
                  <option value="inflow">Inflow (Money Received / Invoice Settlement)</option>
                  <option value="outflow">Outflow (Expense / Supplier Payment)</option>
                </select>
              </div>
              {bankType === "outflow" && (
                <div>
                  <label className="block text-xs font-semibold text-muted">Settlement</label>
                  <select
                    className="field mt-1"
                    value={bankIntent}
                    onChange={(e) => setBankIntent(e.target.value as "unassigned" | "expense")}
                  >
                    <option value="unassigned">Leave unmatched for review</option>
                    <option value="expense">Operating expense</option>
                  </select>
                  <p className="mt-1 text-xs text-subtle">
                    Only an explicit expense is booked automatically; otherwise the transfer waits in
                    the review queue for supplier or expense allocation.
                  </p>
                </div>
              )}
              <div>
                <label className="block text-xs font-semibold text-muted">Amount (KSh)</label>
                <input
                  className="field mt-1"
                  type="number"
                  min="0.01"
                  step="0.01"
                  placeholder="100.00"
                  value={bankAmount}
                  onChange={(e) => setBankAmount(e.target.value)}
                  required
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-muted">Description</label>
                <input
                  className="field mt-1"
                  placeholder="e.g. Payment for INV-2026-0042"
                  value={bankDesc}
                  onChange={(e) => setBankDesc(e.target.value)}
                />
              </div>
            </div>
            {modalError && (
              <p className="mt-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{modalError}</p>
            )}
            <div className="mt-6 flex justify-end gap-2">
              <button
                type="button"
                className="btn-secondary"
                onClick={() => {
                  submissionToken.current += 1;
                  setShowBankManualModal(false);
                  setModalError("");
                }}
              >
                Cancel
              </button>
              <button className="btn-primary">Save Transfer</button>
            </div>
          </form>
        </div>
      )}

      {/* MODAL: Bank Statement CSV Upload */}
      {showStatementModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <form
            onSubmit={submitStatement}
            onChange={() => setModalError("")}
            className="panel w-full max-w-md p-6"
          >
            <h3 className="text-lg font-bold">Import Bank Statement (CSV)</h3>
            <p className="mt-1 text-xs text-muted">
              Upload standard bank statement CSV with Date, Reference, Description, and Amount columns.
            </p>
            <div className="mt-4 space-y-3">
              <div>
                <label className="block text-xs font-semibold text-muted">Bank Name</label>
                <input
                  className="field mt-1"
                  placeholder="e.g. Absa Bank"
                  value={statementBank}
                  onChange={(e) => setStatementBank(e.target.value)}
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-muted">Select CSV File</label>
                <input
                  type="file"
                  accept=".csv"
                  className="field mt-1"
                  onChange={(e) => setStatementFile(e.target.files?.[0] || null)}
                  required
                />
              </div>
            </div>
            {modalError && (
              <p className="mt-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{modalError}</p>
            )}
            <div className="mt-6 flex justify-end gap-2">
              <button
                type="button"
                className="btn-secondary"
                onClick={() => {
                  submissionToken.current += 1;
                  setShowStatementModal(false);
                  setModalError("");
                }}
              >
                Cancel
              </button>
              <button className="btn-primary" disabled={!statementFile}>
                Upload & Reconcile
              </button>
            </div>
          </form>
        </div>
      )}

      {/* MODAL: Reconcile Review Item */}
      {reconcileTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4">
          <form
            onSubmit={submitReconcile}
            onChange={() => setModalError("")}
            className="panel w-full max-w-md p-6"
          >
            <h3 className="text-lg font-bold">Reconcile Transaction</h3>
            <p className="mt-1 text-xs text-muted">
              Source: <span className="font-semibold uppercase">{reconcileTarget.source}</span> | Ref:{" "}
              <span className="font-mono">{reconcileTarget.reference}</span> | Amount:{" "}
              <span className="font-semibold text-primary">{formatMoney(reconcileTarget.amount)}</span>
            </p>
            <div className="mt-4 space-y-3">
              <div>
                <label className="block text-xs font-semibold text-muted">Reconcile As</label>
                <select
                  className="field mt-1"
                  value={recType}
                  onChange={(e) => {
                    setRecType(e.target.value as typeof recType);
                    setRecTargetID("");
                  }}
                >
                  {reconcileTarget.type !== "outflow" && (
                    <>
                      <option value="invoice">Invoice Settlement</option>
                      <option value="customer_credit">Customer Credit / Balance</option>
                    </>
                  )}
                  {reconcileTarget.type === "outflow" && (
                    <>
                      <option value="expense">Operating Expense</option>
                      <option value="supplier_payment">Supplier Payment</option>
                    </>
                  )}
                  <option value="dismiss">Dismiss / Manual Resolution</option>
                </select>
                <p className="mt-1 text-xs text-subtle">
                  {reconcileTarget.type === "outflow"
                    ? "Money left the business, so this can be booked as an expense or a supplier payment."
                    : "Money arrived, so this can settle an invoice or customer balance."}
                </p>
              </div>

              {recType === "invoice" && (
                <div>
                  <label className="block text-xs font-semibold text-muted">Invoice ID</label>
                  <input
                    className="field mt-1 font-mono"
                    placeholder="Invoice UUID (e.g. from invoices page)"
                    value={recTargetID}
                    onChange={(e) => setRecTargetID(e.target.value)}
                    required
                  />
                </div>
              )}

              {recType === "customer_credit" && (
                <div>
                  <label className="block text-xs font-semibold text-muted">Customer ID</label>
                  <input
                    className="field mt-1 font-mono"
                    placeholder="Customer UUID"
                    value={recTargetID}
                    onChange={(e) => setRecTargetID(e.target.value)}
                    required
                  />
                </div>
              )}

              {recType === "expense" && (
                <div>
                  <label className="block text-xs font-semibold text-muted">Expense Category</label>
                  <select
                    className="field mt-1"
                    value={recExpenseCategory}
                    onChange={(e) => setRecExpenseCategory(e.target.value)}
                  >
                    <option>Operations</option>
                    <option>Rent</option>
                    <option>Utilities</option>
                    <option>Transport</option>
                    <option>Payroll</option>
                    <option>Other</option>
                  </select>
                </div>
              )}

              {recType === "supplier_payment" && (
                <div>
                  <label className="block text-xs font-semibold text-muted">Supplier ID</label>
                  <input
                    className="field mt-1 font-mono"
                    placeholder="Supplier UUID"
                    value={recTargetID}
                    onChange={(e) => setRecTargetID(e.target.value)}
                    required
                  />
                </div>
              )}

              <div>
                <label className="block text-xs font-semibold text-muted">Note</label>
                <input
                  className="field mt-1"
                  value={recNote}
                  onChange={(e) => setRecNote(e.target.value)}
                />
              </div>
            </div>
            {modalError && (
              <p className="mt-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{modalError}</p>
            )}
            <div className="mt-6 flex justify-end gap-2">
              <button
                type="button"
                className="btn-secondary"
                onClick={() => {
                  submissionToken.current += 1;
                  setReconcileTarget(null);
                  setModalError("");
                }}
              >
                Cancel
              </button>
              <button className="btn-primary">Apply Reconciliation</button>
            </div>
          </form>
        </div>
      )}
      {activeTab === "forecast" && (
        <div role="tabpanel" id="panel-forecast" aria-labelledby="tab-forecast">
          <div className="mb-4 flex flex-wrap items-end justify-between gap-3">
            <div>
              <h2 className="text-lg font-semibold">Cash flow forecast</h2>
              <p className="mt-1 text-sm text-muted">Known receivables, payables and historical recurring costs for the next 90 days.</p>
            </div>
            <div className="flex items-end gap-2">
              <label className="text-xs font-semibold text-muted">Opening cash (KSh)
                <input className="field mt-1 w-36" type="number" min="0" step="0.01" value={forecastOpening} onChange={(e) => setForecastOpening(e.target.value)} onBlur={() => setForecastOpeningCents(parseCents(forecastOpening || "0"))} />
              </label>
              <button type="button" className="btn-secondary" onClick={() => setForecastOpeningCents(parseCents(forecastOpening || "0"))}>Refresh</button>
            </div>
          </div>
          {forecastError && <p className="mb-4 rounded-lg bg-danger-soft p-3 text-sm text-danger">{forecastError}</p>}
          {forecastLoading ? (
            <p className="text-sm text-muted">Building forecast…</p>
          ) : !forecast ? (
            <p className="text-sm text-muted">No forecast data available.</p>
          ) : (
            <>
              <div className="mb-4 grid gap-3 sm:grid-cols-3">
                {forecast.summaries.map((summary) => (
                  <div key={summary.days} className="rounded-lg border border-border-subtle p-4">
                    <p className="text-xs uppercase tracking-wide text-muted">{summary.days} days</p>
                    <p className={`mt-1 text-xl font-semibold ${summary.closing_cash < 0 ? "text-danger" : ""}`}>{formatMoney(summary.closing_cash)}</p>
                    <p className="mt-1 text-xs text-muted">In {formatMoney(summary.inflow)} · Out {formatMoney(summary.outflow)} · Net {formatMoney(summary.net)}</p>
                  </div>
                ))}
              </div>
              <CashFlowChart series={forecast.series} />
              <div className="mt-6 grid gap-6 xl:grid-cols-2">
                <section className="panel p-5">
                  <p className="eyebrow">Receivables</p>
                  <h3 className="mt-1 font-bold">Expected inflows</h3>
                  <div className="mt-3 space-y-2 text-sm">
                    {forecast.receivables.length === 0 ? <p className="text-muted">No open invoices.</p> : forecast.receivables.slice(0, 12).map((row) => (
                      <div key={row.ID} className="flex items-center justify-between gap-3 border-t border-border-subtle py-2">
                        <div><p className="font-semibold">{row.Reference}</p><p className="text-xs text-muted">{row.Counterparty}{row.Overdue ? " · overdue" : ""}</p></div>
                        <span className="font-semibold">{formatMoney(row.Amount)}</span>
                      </div>
                    ))}
                  </div>
                </section>
                <section className="panel p-5">
                  <p className="eyebrow">Payables</p>
                  <h3 className="mt-1 font-bold">Expected outflows</h3>
                  <div className="mt-3 space-y-2 text-sm">
                    {forecast.payables.length === 0 ? <p className="text-muted">No due-dated payables.</p> : forecast.payables.slice(0, 12).map((row) => (
                      <div key={row.ID} className="flex items-center justify-between gap-3 border-t border-border-subtle py-2">
                        <div><p className="font-semibold">{row.Reference}</p><p className="text-xs text-muted">{row.Counterparty}{row.Overdue ? " · overdue" : ""}</p></div>
                        <span className="font-semibold">{formatMoney(row.Amount)}</span>
                      </div>
                    ))}
                  </div>
                </section>
              </div>
              <section className="panel mt-6 p-5">
                <p className="eyebrow">Assumptions</p>
                <div className="mt-2 flex items-center gap-2 text-sm font-semibold"><span className={`rounded-full px-2.5 py-1 text-xs ${forecast.confidence === "high" ? "bg-primary-soft text-primary" : forecast.confidence === "medium" ? "bg-warning-soft text-warning-strong" : "bg-danger-soft text-danger"}`}>{forecastLabel(forecast.confidence)}</span></div>
                <ul className="mt-3 list-disc space-y-1 pl-5 text-sm text-muted">
                  {forecast.assumptions.map((assumption) => <li key={assumption}>{assumption}</li>)}
                  {forecast.confidence_notes.map((note) => <li key={note}>{note}</li>)}
                </ul>
                {forecast.recurring_costs.length > 0 && (
                  <div className="mt-4 grid gap-2 sm:grid-cols-2">
                    {forecast.recurring_costs.map((row) => (
                      <div key={row.category} className="flex justify-between rounded-lg bg-surface-muted p-3 text-sm"><span>{row.category}</span><span className="font-semibold">{formatMoney(row.monthly_amount)}/mo</span></div>
                    ))}
                  </div>
                )}
              </section>
            </>
          )}
        </div>
      )}

    </>
  );
}
