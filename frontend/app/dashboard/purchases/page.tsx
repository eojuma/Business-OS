"use client";

import { Suspense, useCallback, useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import {
  ClipboardList,
  Loader2,
  PackageCheck,
  Pencil,
  Plus,
  Trash2,
  X,
} from "lucide-react";
import { api } from "@/lib/api";
import { BarcodeScanInput } from "@/components/barcode-scan-input";
import { ExportButton } from "@/components/export-button";
import { PageHeader, formatMoney } from "@/components/app-shell";
import { SearchFilterNotice } from "@/components/search-filter-notice";
import { useLocations } from "@/hooks/useLocations";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";
import { addScannedPurchaseRow, incrementReceiveValue } from "@/lib/scan";
import { computeTaxLine } from "@/lib/tax";

type Product = {
  id: string;
  name: string;
  unit: string;
  cost_price?: number;
  barcode?: string;
  tax_rate_bps: number;
  tax_name?: string;
};
type Supplier = { id: string; name: string; deleted_at?: string | null };
type LineItem = {
  id?: string;
  product_id: string;
  quantity: number;
  unit_cost: number;
  subtotal: number;
  received_qty: number;
  discrepancy_qty?: number;
  net_amount: number;
  tax_amount: number;
  note?: string;
};
type Purchase = {
  id: string;
  po_number: string;
  supplier_id: string;
  location_id: string;
  status: string;
  total_amount: number;
  tax_inclusive: boolean;
  tax_amount: number;
  withholding_rate_bps: number;
  withholding_tax_amount: number;
  amount_paid: number;
  note?: string;
  expected_at?: string | null;
  due_date?: string | null;
  created_at: string;
  received_at?: string | null;
  items: LineItem[];
};
type Meta = { page: number; limit: number; total: number; totalPages: number };
type FormRow = {
  product_id: string;
  quantity: string;
  unit_cost: string;
  note: string;
};

const emptyRow: FormRow = { product_id: "", quantity: "", unit_cost: "", note: "" };

function toCents(value: string): number {
  return Math.round(Number(value || 0) * 100);
}
function fromCents(value: number): string {
  const amount = Number(value || 0) / 100;
  return Number.isInteger(amount) ? String(amount) : amount.toFixed(2);
}
function toDateInput(value?: string | null): string {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value.slice(0, 10);
  // Date-only values are stored at UTC midnight, so keep the calendar date.
  // Legacy local-midnight instants fall back to the viewer's calendar date.
  if (
    date.getUTCHours() === 0 &&
    date.getUTCMinutes() === 0 &&
    date.getUTCSeconds() === 0 &&
    date.getUTCMilliseconds() === 0
  ) {
    return value.slice(0, 10);
  }
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}
function toISO(value: string): string | null {
  return value ? new Date(`${value}T00:00:00`).toISOString() : null;
}
function toCalendarDate(value: string): string | null {
  return value || null;
}
// The date inputs represent the user's local calendar day. Convert them to the
// matching UTC instants so the API range covers the whole local day.
function dayEndISO(value: string): string | null {
  if (!value) return null;
  const end = new Date(`${value}T00:00:00`);
  end.setDate(end.getDate() + 1);
  end.setMilliseconds(-1);
  // Keep the final microsecond: the API filters with created_at <= date_to and
  // the database stores microsecond-precision timestamps.
  return end.toISOString().replace(/\.\d{3}Z$/, ".999999Z");
}
function remaining(item: LineItem): number {
  return Math.max(0, item.quantity - (item.received_qty || 0) - (item.discrepancy_qty || 0));
}
function errMessage(error: unknown, fallback: string): string {
  const e = error as { response?: { data?: { error?: string } } };
  return e.response?.data?.error || fallback;
}

// useDialogFocus moves focus into an open modal, keeps Tab inside it, closes on
// Escape, and restores focus to the opener when the modal unmounts.
function useDialogFocus(open: boolean, onClose: () => void) {
  const dialogRef = useRef<HTMLDivElement>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  useEffect(() => {
    if (!open) return;
    const dialog = dialogRef.current;
    if (!dialog) return;
    const previous = document.activeElement as HTMLElement | null;

    const focusable = () =>
      Array.from(
        dialog.querySelectorAll<HTMLElement>(
          'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
        ),
      ).filter((element) => element.offsetParent !== null);

    const fields = Array.from(
      dialog.querySelectorAll<HTMLElement>("input, select, textarea"),
    ).filter((element) => !element.hasAttribute("disabled"));
    (fields[0] || focusable()[0])?.focus();

    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        event.preventDefault();
        onCloseRef.current();
        return;
      }
      if (event.key !== "Tab") return;
      const elements = focusable();
      if (elements.length === 0) {
        event.preventDefault();
        return;
      }
      const first = elements[0];
      const last = elements[elements.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    }

    dialog.addEventListener("keydown", handleKeyDown);
    return () => {
      dialog.removeEventListener("keydown", handleKeyDown);
      previous?.focus();
    };
  }, [open]);

  return dialogRef;
}

/** Purchase orders with role-gated create, receive, and delete actions. */
export default function PurchasesPage() {
  return (
    <Suspense fallback={<p role="status" className="text-muted">Loading purchases…</p>}>
      <PurchasesContent />
    </Suspense>
  );
}

function PurchasesContent() {
  const { can } = usePermissions();
  const { selectedId } = useLocations();
  const searchParams = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const initialPONumber = (searchParams.get("po_number") ?? "").trim();
  const canView = can(PERMISSIONS.purchasesRead);
  const canCreate = can(PERMISSIONS.purchasesCreate);
  const canReceive = can(PERMISSIONS.purchasesReceive);
  const canDelete = can(PERMISSIONS.purchasesDelete);
  const [products, setProducts] = useState<Product[]>([]);
  const [suppliers, setSuppliers] = useState<Supplier[]>([]);
  const [purchases, setPurchases] = useState<Purchase[]>([]);
  const [meta, setMeta] = useState<Meta | null>(null);

  // Filters & pagination
  const [statusFilter, setStatusFilter] = useState("");
  const [supplierFilter, setSupplierFilter] = useState("");
  const [dateFrom, setDateFrom] = useState("");
  const [dateTo, setDateTo] = useState("");
  const [poNumber, setPoNumber] = useState(initialPONumber);
  const [page, setPage] = useState(1);
  const [limit, setLimit] = useState(20);

  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [dialogError, setDialogError] = useState("");

  // Create / edit form state
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Purchase | null>(null);
  const [formSupplier, setFormSupplier] = useState("");
  const [formPaid, setFormPaid] = useState("");
  const [formNote, setFormNote] = useState("");
  const [formExpected, setFormExpected] = useState("");
  const [formTaxInclusive, setFormTaxInclusive] = useState(false);
  const [formRows, setFormRows] = useState<FormRow[]>([{ ...emptyRow }]);
  const [saving, setSaving] = useState(false);

  // Partial receive state
  const [receiving, setReceiving] = useState<Purchase | null>(null);
  const [receiveValues, setReceiveValues] = useState<Record<number, string>>({});
  const [rejectedValues, setRejectedValues] = useState<Record<number, string>>({});
  const [receivingBusy, setReceivingBusy] = useState(false);

  const formDialogRef = useDialogFocus(formOpen, () => setFormOpen(false));
  const receiveDialogRef = useDialogFocus(receiving !== null, () => setReceiving(null));

  // dialogSession invalidates completions from a dialog that has since been
  // closed or replaced, so a stale response cannot close the new dialog.
  const dialogSession = useRef(0);
  const latestRequest = useRef(0);
  /** Loads the filtered, paginated purchase list. */
  const loadPurchases = useCallback(async () => {
    const requestId = ++latestRequest.current;
    setLoading(true);
    setError("");
    try {
      const params: Record<string, string | number> = { page, limit };
      if (selectedId) params.location_id = selectedId;
      if (statusFilter) params.status = statusFilter;
      if (supplierFilter) params.supplier_id = supplierFilter;
      if (poNumber) params.po_number = poNumber;
      if (dateFrom) {
        const from = toISO(dateFrom);
        if (from) params.date_from = from;
      }
      if (dateTo) {
        const to = dayEndISO(dateTo);
        if (to) params.date_to = to;
      }
      const res = await api.get("/purchases", { params });
      if (requestId !== latestRequest.current) return;
      const payload = res.data?.data;
      const rows: Purchase[] = Array.isArray(payload) ? payload : payload?.data || [];
      setPurchases(rows);
      setMeta(Array.isArray(payload) ? res.data?.meta || null : payload?.meta || null);
    } catch (e) {
      if (requestId !== latestRequest.current) return;
      setPurchases([]);
      setMeta(null);
      setError(errMessage(e, "Failed to load purchases"));
    } finally {
      if (requestId === latestRequest.current) setLoading(false);
    }
  }, [page, limit, statusFilter, supplierFilter, poNumber, dateFrom, dateTo, selectedId]);

  useEffect(() => {
    void loadPurchases();
  }, [loadPurchases]);

  // Deep links from global search carry the PO number in the URL, so follow
  // navigation changes while the PO field above stays editable.
  useEffect(() => {
    setPoNumber((searchParams.get("po_number") ?? "").trim());
  }, [searchParams]);

  useEffect(() => {
    let active = true;
    (async () => {
      try {
        const [p, s] = await Promise.all([
          api.get("/products"),
          // Include archived suppliers so their purchases can still be filtered
          // and labelled; the form picker below restricts to active suppliers.
          api.get("/suppliers", { params: { include_archived: true } }),
        ]);
        if (!active) return;
        setProducts(p.data.data || []);
        setSuppliers(s.data.data || []);
      } catch (e) {
        if (active) setError(errMessage(e, "Failed to load products and suppliers"));
      }
    })();
    return () => {
      active = false;
    };
  }, []);

  const formTotals = formRows.reduce(
    (totals, row) => {
      const product = products.find((p) => p.id === row.product_id);
      const line = computeTaxLine(
        toCents(row.unit_cost),
        Number(row.quantity || 0),
        product?.tax_rate_bps || 0,
        formTaxInclusive,
      );
      return { gross: totals.gross + line.gross, tax: totals.tax + line.tax };
    },
    { gross: 0, tax: 0 },
  );

  function resetFilters() {
    setStatusFilter("");
    setSupplierFilter("");
    setDateFrom("");
    setDateTo("");
    setPoNumber("");
    setPage(1);
    if (searchParams.get("po_number")) {
      const next = new URLSearchParams(searchParams.toString());
      next.delete("po_number");
      const qs = next.toString();
      router.replace(qs ? `${pathname}?${qs}` : pathname);
    }
  }

  /** Opens the create dialog with a clean form. */
  function openCreate() {
    dialogSession.current += 1;
    setSaving(false);
    setDialogError("");
    setEditing(null);
    setFormSupplier("");
    setFormPaid("");
    setFormNote("");
    setFormExpected("");
    setFormTaxInclusive(false);
    setFormRows([{ ...emptyRow }]);
    setFormOpen(true);
  }

  /** Opens the edit dialog for an editable draft purchase. */
  function openEdit(purchase: Purchase) {
    dialogSession.current += 1;
    setSaving(false);
    setDialogError("");
    setEditing(purchase);
    setFormSupplier(purchase.supplier_id);
    setFormPaid(fromCents(purchase.amount_paid));
    setFormNote(purchase.note || "");
    setFormExpected(toDateInput(purchase.expected_at));
    setFormTaxInclusive(Boolean(purchase.tax_inclusive));
    setFormRows(
      purchase.items.map((item) => ({
        product_id: item.product_id,
        quantity: String(item.quantity),
        unit_cost: fromCents(item.unit_cost),
        note: item.note || "",
      })),
    );
    setFormOpen(true);
  }

  function updateRow(index: number, key: keyof FormRow, value: string) {
    setFormRows((rows) => rows.map((row, i) => (i === index ? { ...row, [key]: value } : row)));
  }

  function removeRow(index: number) {
    setFormRows((rows) => (rows.length === 1 ? rows : rows.filter((_, i) => i !== index)));
  }

  /** Creates or updates a purchase order. */
  async function submitForm(event: React.FormEvent) {
    event.preventDefault();
    const session = dialogSession.current;
    setSaving(true);
    setError("");
    setDialogError("");
    const body = {
      supplier_id: formSupplier,
      location_id: editing?.location_id || selectedId || undefined,
      amount_paid: toCents(formPaid),
      note: formNote,
      expected_at: toCalendarDate(formExpected),
      tax_inclusive: formTaxInclusive,
      items: formRows.map((row) => ({
        product_id: row.product_id,
        quantity: Number(row.quantity || 0),
        unit_cost: toCents(row.unit_cost),
        note: row.note,
      })),
    };
    try {
      if (editing) {
        await api.patch(`/purchases/${editing.id}`, body);
      } else {
        await api.post("/purchases", body);
      }
      if (dialogSession.current !== session) return;
      setFormOpen(false);
      if (!editing && page !== 1) {
        // New purchases are newest-first, so show page one where the row lands.
        setPage(1);
      } else {
        await loadPurchases();
      }
    } catch (e) {
      if (dialogSession.current !== session) return;
      setDialogError(errMessage(e, editing ? "Failed to update purchase" : "Failed to create purchase"));
    } finally {
      if (dialogSession.current === session) setSaving(false);
    }
  }

  /** Opens the partial-receive dialog for a purchase. */
  function openReceive(purchase: Purchase) {
    dialogSession.current += 1;
    setReceivingBusy(false);
    setDialogError("");
    const values: Record<number, string> = {};
    purchase.items.forEach((item, index) => {
      values[index] = String(remaining(item));
    });
    setReceiveValues(values);
    setRejectedValues({});
    setReceiving(purchase);
  }

  /** Records received quantities against a purchase. */
  async function submitReceive(event: React.FormEvent) {
    event.preventDefault();
    if (!receiving) return;
    const session = dialogSession.current;
    const entries = receiving.items
      .map((item, index) => ({
        item,
        received: Math.max(0, Math.trunc(Number(receiveValues[index] || 0))),
        rejected: Math.max(0, Math.trunc(Number(rejectedValues[index] || 0))),
      }))
      .filter((entry) => entry.received > 0 || entry.rejected > 0);
    const overCommitted = entries.find((entry) => entry.received + entry.rejected > remaining(entry.item));
    if (overCommitted) {
      setDialogError(
        `Received plus rejected units cannot exceed the remaining ${remaining(overCommitted.item)} for this line`,
      );
      return;
    }
    const items = entries.map(({ item, received, rejected }) => ({
      item_id: item.id,
      product_id: item.product_id,
      received_qty: received,
      discrepancy_qty: rejected,
    }));
    if (items.length === 0) {
      setDialogError("Enter at least one received or rejected quantity");
      return;
    }
    setReceivingBusy(true);
    setError("");
    setDialogError("");
    try {
      await api.post(`/purchases/${receiving.id}/receive`, { items });
      if (dialogSession.current !== session) return;
      setReceiving(null);
      await loadPurchases();
    } catch (e) {
      if (dialogSession.current !== session) return;
      setDialogError(errMessage(e, "Failed to receive purchase"));
    } finally {
      if (dialogSession.current === session) setReceivingBusy(false);
    }
  }

  /** Deletes a draft purchase when the role allows it. */
  async function removePurchase(purchase: Purchase) {
    if (!window.confirm(`Delete ${purchase.po_number}? This cannot be undone.`)) return;
    setError("");
    try {
      await api.delete(`/purchases/${purchase.id}`);
      if (purchases.length === 1 && page > 1) {
        // The page is now empty; stepping back triggers the page-change effect
        // to reload the previous page.
        setPage(page - 1);
      } else {
        await loadPurchases();
      }
    } catch (e) {
      setError(errMessage(e, "Failed to delete purchase"));
    }
  }

  /** Drafts with no received stock are the only editable purchases. */
  function canEdit(purchase: Purchase): boolean {
    return purchase.status === "draft" && purchase.items.every((item) => (item.received_qty || 0) === 0);
  }

  /** Renders the purchase status badge. */
  function statusBadge(purchase: Purchase) {
    if (purchase.status === "received") {
      return <span className="rounded-full bg-primary-soft px-2 py-0.5 text-xs font-bold uppercase text-primary">Received</span>;
    }
    const partiallyReceived = purchase.items.some((item) => (item.received_qty || 0) > 0);
    if (partiallyReceived) {
      return <span className="rounded-full bg-warning-soft px-2 py-0.5 text-xs font-bold uppercase text-warning-strong">Partial</span>;
    }
    return <span className="rounded-full bg-surface-muted px-2 py-0.5 text-xs font-bold uppercase text-muted">Draft</span>;
  }

  /** Summarises how much of a purchase has arrived. */
  function receivedProgress(purchase: Purchase): string {
    const ordered = purchase.items.reduce((sum, item) => sum + item.quantity, 0);
    const arrived = purchase.items.reduce((sum, item) => sum + (item.received_qty || 0), 0);
    return `${arrived} of ${ordered} received`;
  }

  const showPagination = meta && meta.total > 0;
  const rangeStart = meta && meta.total > 0 ? (meta.page - 1) * meta.limit + 1 : 0;
  const rangeEnd = meta ? Math.min(meta.page * meta.limit, meta.total) : 0;

  if (!canView) {
    return <div className="panel p-6 text-sm text-muted">Your role does not have access to purchases.</div>;
  }

  return (
    <>
      <PageHeader
        eyebrow="Procurement"
        title="Purchases"
        description="Create purchase orders, edit drafts, and receive goods in as many shipments as the supplier sends."
        action={
          <div className="flex flex-wrap gap-2">
            <ExportButton
              entity="purchases"
              params={{
                status: statusFilter,
                supplier_id: supplierFilter,
                location_id: selectedId,
                date_from: dateFrom,
                date_to: dateTo,
              }}
            />
            {canCreate && (
              <button className="btn-primary" onClick={openCreate}>
                <Plus size={16} /> New purchase
              </button>
            )}
          </div>
        }
      />

      <SearchFilterNotice param="po_number" label="PO number" />

      {error && !formOpen && !receiving && (
        <p className="mb-4 flex items-start justify-between gap-3 rounded-lg bg-danger-soft p-3 text-sm text-danger">
          <span>{error}</span>
          <button type="button" aria-label="Dismiss error" onClick={() => setError("")}>
            <X size={15} />
          </button>
        </p>
      )}

      {/* Filters */}
      <div className="panel mb-5 grid gap-3 p-4 sm:grid-cols-2 lg:grid-cols-4 xl:grid-cols-7">
        <label className="text-xs font-semibold uppercase tracking-wide text-muted">
          Status
          <select
            className="field mt-1.5"
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(e.target.value);
              setPage(1);
            }}
          >
            <option value="">All</option>
            <option value="draft">Draft</option>
            <option value="received">Received</option>
          </select>
        </label>
        <label className="text-xs font-semibold uppercase tracking-wide text-muted">
          Supplier
          <select
            className="field mt-1.5"
            value={supplierFilter}
            onChange={(e) => {
              setSupplierFilter(e.target.value);
              setPage(1);
            }}
          >
            <option value="">All suppliers</option>
            {suppliers.map((supplier) => (
              <option key={supplier.id} value={supplier.id}>
                {supplier.name}
                {supplier.deleted_at ? " (archived)" : ""}
              </option>
            ))}
          </select>
        </label>
        <label className="text-xs font-semibold uppercase tracking-wide text-muted">
          PO number
          <input
            type="search"
            className="field mt-1.5"
            placeholder="e.g. PO-2026-0042"
            value={poNumber}
            onChange={(e) => {
              setPoNumber(e.target.value);
              setPage(1);
            }}
          />
        </label>
        <label className="text-xs font-semibold uppercase tracking-wide text-muted">
          From
          <input
            type="date"
            className="field mt-1.5"
            value={dateFrom}
            onChange={(e) => {
              setDateFrom(e.target.value);
              setPage(1);
            }}
          />
        </label>
        <label className="text-xs font-semibold uppercase tracking-wide text-muted">
          To
          <input
            type="date"
            className="field mt-1.5"
            value={dateTo}
            onChange={(e) => {
              setDateTo(e.target.value);
              setPage(1);
            }}
          />
        </label>
        <label className="text-xs font-semibold uppercase tracking-wide text-muted">
          Page size
          <select
            className="field mt-1.5"
            value={limit}
            onChange={(e) => {
              setLimit(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={10}>10</option>
            <option value={20}>20</option>
            <option value={50}>50</option>
            <option value={100}>100</option>
          </select>
        </label>
        <div className="flex items-end">
          <button type="button" className="btn-secondary w-full" onClick={resetFilters}>
            Reset filters
          </button>
        </div>
      </div>

      {/* Table */}
      <div className="panel overflow-hidden">
        {loading ? (
          <div className="flex items-center justify-center gap-2 p-10 text-sm text-muted">
            <Loader2 size={18} className="animate-spin" /> Loading purchases…
          </div>
        ) : purchases.length === 0 ? (
          <div className="p-10 text-center">
            <ClipboardList className="mx-auto text-subtle" />
            <p className="mt-3 font-semibold">No purchases match these filters</p>
            <p className="mt-1 text-sm text-muted">Try widening the date range or clearing the filters.</p>
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-surface-muted text-xs uppercase text-muted">
                <tr>
                  <th className="px-5 py-3">PO number</th>
                  <th className="px-5 py-3">Created</th>
                  <th className="px-5 py-3">Supplier</th>
                  <th className="px-5 py-3">Expected</th>
                  <th className="px-5 py-3">Items</th>
                  <th className="px-5 py-3 text-right">Total</th>
                  <th className="px-5 py-3 text-right">Status</th>
                  <th className="px-5 py-3 text-right">Actions</th>
                </tr>
              </thead>
              <tbody>
                {purchases.map((purchase) => (
                  <tr key={purchase.id} className="border-t border-border-subtle align-top">
                    <td className="px-5 py-4 font-mono text-xs font-semibold">{purchase.po_number}</td>
                    <td className="px-5 py-4 text-muted">
                      {new Date(purchase.created_at).toLocaleDateString("en-KE")}
                    </td>
                    <td className="px-5 py-4 font-semibold">
                      {suppliers.find((s) => s.id === purchase.supplier_id)?.name || "Supplier"}
                    </td>
                    <td className="px-5 py-4 text-muted">
                      {purchase.expected_at
                        ? purchase.expected_at.slice(0, 10)
                        : "—"}
                    </td>
                    <td className="px-5 py-4 text-muted">
                      {purchase.items?.length || 0} line{purchase.items?.length === 1 ? "" : "s"}
                    </td>
                    <td className="px-5 py-4 text-right">
                      <span className="font-semibold">{formatMoney(purchase.total_amount)}</span>
                      {purchase.tax_amount > 0 && (
                        <span className="block text-[11px] text-subtle">VAT {formatMoney(purchase.tax_amount)}</span>
                      )}
                      {purchase.withholding_tax_amount > 0 && (
                        <span className="block text-[11px] text-subtle">WHT {formatMoney(purchase.withholding_tax_amount)}</span>
                      )}
                    </td>
                    <td className="px-5 py-4 text-right">
                      <div className="flex flex-col items-end gap-1">
                        {statusBadge(purchase)}
                        {purchase.status !== "received" && (
                          <span className="text-[11px] text-subtle">{receivedProgress(purchase)}</span>
                        )}
                      </div>
                    </td>
                    <td className="px-5 py-4">
                      <div className="flex flex-wrap items-center justify-end gap-2">
                        {canCreate && canEdit(purchase) && (
                          <button
                            type="button"
                            className="btn-secondary py-1.5"
                            onClick={() => openEdit(purchase)}
                          >
                            <Pencil size={14} /> Edit
                          </button>
                        )}
                        {canReceive &&
                          purchase.status !== "received" &&
                          purchase.items.some((item) => remaining(item) > 0) && (
                            <button
                              type="button"
                              className="btn-secondary py-1.5"
                              onClick={() => openReceive(purchase)}
                            >
                              <PackageCheck size={14} /> Receive
                            </button>
                          )}
                        {canDelete && canEdit(purchase) && (
                          <button
                            type="button"
                            aria-label={`Delete ${purchase.po_number}`}
                            className="rounded-lg p-2 text-danger transition hover:bg-danger-soft"
                            onClick={() => removePurchase(purchase)}
                          >
                            <Trash2 size={15} />
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Pagination */}
      {showPagination && meta && (
        <div className="mt-4 flex flex-col gap-3 text-sm text-muted sm:flex-row sm:items-center sm:justify-between">
          <p>
            Showing {rangeStart}–{rangeEnd} of {meta.total} purchase{meta.total === 1 ? "" : "s"}
          </p>
          <div className="flex items-center gap-2">
            <button
              type="button"
              className="btn-secondary py-1.5"
              disabled={meta.page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              Previous
            </button>
            <span className="px-1">
              Page {meta.page} of {Math.max(1, meta.totalPages)}
            </span>
            <button
              type="button"
              className="btn-secondary py-1.5"
              disabled={meta.page >= meta.totalPages}
              onClick={() => setPage((p) => p + 1)}
            >
              Next
            </button>
          </div>
        </div>
      )}

      {/* Create / edit modal */}
      {formOpen && (
        <div
          ref={formDialogRef}
          className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/40 p-4 sm:items-center"
          role="dialog"
          aria-modal="true"
          aria-label={editing ? `Edit ${editing.po_number}` : "New purchase"}
        >
          <form onSubmit={submitForm} className="panel my-6 w-full max-w-3xl space-y-4 p-5">
            <div className="flex items-start justify-between">
              <div>
                <p className="eyebrow mb-1">{editing ? "Edit draft" : "New purchase"}</p>
                <h2 className="text-xl font-bold">{editing ? editing.po_number : "Create a purchase order"}</h2>
              </div>
              <button type="button" aria-label="Close" onClick={() => setFormOpen(false)} className="rounded-lg p-2 text-muted hover:bg-hover">
                <X size={18} />
              </button>
            </div>

            {dialogError && (
              <p role="alert" className="rounded-lg bg-danger-soft p-3 text-sm text-danger">
                {dialogError}
              </p>
            )}

            <div className="grid gap-3 sm:grid-cols-2">
              <label className="text-sm font-semibold">
                Supplier
                <select className="field mt-1.5" value={formSupplier} onChange={(e) => setFormSupplier(e.target.value)} required>
                  <option value="">Select supplier</option>
                  {suppliers
                    .filter((supplier) => !supplier.deleted_at)
                    .map((supplier) => (
                      <option key={supplier.id} value={supplier.id}>
                        {supplier.name}
                      </option>
                    ))}
                </select>
              </label>
              <label className="text-sm font-semibold">
                Expected delivery
                <input type="date" className="field mt-1.5" value={formExpected} onChange={(e) => setFormExpected(e.target.value)} />
              </label>
              <label className="text-sm font-semibold">
                Amount paid (KSh)
                <input type="number" min="0" step="0.01" className="field mt-1.5" placeholder="0.00" value={formPaid} onChange={(e) => setFormPaid(e.target.value)} />
              </label>
              <label className="text-sm font-semibold">
                Note
                <input className="field mt-1.5" placeholder="Optional note" value={formNote} onChange={(e) => setFormNote(e.target.value)} />
              </label>
            </div>

            <div className="space-y-2">
              <p className="text-sm font-semibold">Line items</p>
              <BarcodeScanInput
                onProduct={(product) => {
                  setDialogError("");
                  setFormRows((rows) => addScannedPurchaseRow(rows, product));
                }}
                placeholder="Scan a product to add a purchase line"
              />
              {formRows.map((row, index) => (
                <div key={index} className="grid gap-2 sm:grid-cols-[1fr_90px_120px_1fr_auto]">
                  <select className="field" value={row.product_id} onChange={(e) => updateRow(index, "product_id", e.target.value)} required>
                    <option value="">Select product</option>
                    {products.map((product) => (
                      <option key={product.id} value={product.id}>
                        {product.name} / {product.unit}
                      </option>
                    ))}
                  </select>
                  <input className="field" type="number" min="1" placeholder="Qty" value={row.quantity} onChange={(e) => updateRow(index, "quantity", e.target.value)} required />
                  <input className="field" type="number" min="0" step="0.01" placeholder="Cost / unit" value={row.unit_cost} onChange={(e) => updateRow(index, "unit_cost", e.target.value)} required />
                  <input className="field" placeholder="Line note" value={row.note} onChange={(e) => updateRow(index, "note", e.target.value)} />
                  <button type="button" aria-label="Remove line" className="rounded-lg p-2 text-danger hover:bg-danger-soft" onClick={() => removeRow(index)}>
                    <Trash2 size={15} />
                  </button>
                </div>
              ))}
              <button type="button" className="btn-secondary" onClick={() => setFormRows([...formRows, { ...emptyRow }])}>
                <Plus size={15} /> Add line
              </button>
              <label className="mt-2 flex items-center gap-2 text-sm text-muted">
                <input
                  type="checkbox"
                  checked={formTaxInclusive}
                  onChange={(e) => setFormTaxInclusive(e.target.checked)}
                />
                Entered unit costs already include tax
              </label>
            </div>

            <div className="flex flex-col gap-3 border-t border-border-subtle pt-4 sm:flex-row sm:items-center sm:justify-between">
              <p className="text-sm text-muted">
                Purchase total <strong className="ml-2 text-foreground">{formatMoney(formTotals.gross)}</strong>
                {formTotals.tax > 0 && (
                  <span className="ml-2 text-xs text-subtle">(VAT {formatMoney(formTotals.tax)})</span>
                )}
              </p>
              <div className="flex gap-2">
                <button type="button" className="btn-secondary" onClick={() => setFormOpen(false)}>
                  Cancel
                </button>
                <button className="btn-primary" disabled={saving}>
                  {saving && <Loader2 size={15} className="animate-spin" />}
                  {editing ? "Save changes" : "Save purchase"}
                </button>
              </div>
            </div>
          </form>
        </div>
      )}

      {/* Partial receive modal */}
      {receiving && (
        <div
          ref={receiveDialogRef}
          className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/40 p-4 sm:items-center"
          role="dialog"
          aria-modal="true"
          aria-label={`Receive ${receiving.po_number}`}
        >
          <form onSubmit={submitReceive} className="panel my-6 w-full max-w-2xl space-y-4 p-5">
            <div className="flex items-start justify-between">
              <div>
                <p className="eyebrow mb-1">Receive goods</p>
                <h2 className="text-xl font-bold">{receiving.po_number}</h2>
                <p className="mt-1 text-sm text-muted">
                  Enter the good quantity that arrived and any rejected or damaged units. Rejected units close
                  the line but do not enter stock and are not charged to the supplier.
                </p>
              </div>
              <button type="button" aria-label="Close" onClick={() => setReceiving(null)} className="rounded-lg p-2 text-muted hover:bg-hover">
                <X size={18} />
              </button>
            </div>

            {dialogError && (
              <p role="alert" className="rounded-lg bg-danger-soft p-3 text-sm text-danger">
                {dialogError}
              </p>
            )}

            <div className="space-y-2">
              <BarcodeScanInput
                autoFocus
                onProduct={(product) => {
                  const next = incrementReceiveValue(receiveValues, receiving.items, product.id);
                  if (!next) {
                    setDialogError(`${product.name} is not on this purchase order or is already fully received.`);
                    return;
                  }
                  setDialogError("");
                  setReceiveValues(next.values);
                }}
                placeholder="Scan received product to add one unit"
              />
              {receiving.items.map((item, index) => {
                const product = products.find((p) => p.id === item.product_id);
                const outstanding = remaining(item);
                return (
                  <div key={item.id || index} className="grid gap-3 rounded-lg border border-border-subtle p-3 sm:grid-cols-[1fr_auto_auto_auto]">
                    <div>
                      <p className="font-semibold">{product?.name || "Product"}</p>
                      <p className="text-xs text-muted">
                        Ordered {item.quantity} · received {item.received_qty || 0} · rejected{" "}
                        {item.discrepancy_qty || 0} · remaining {outstanding}
                      </p>
                    </div>
                    <div className="flex items-center gap-2">
                      <label className="text-xs font-semibold text-muted" htmlFor={`receive-${index}`}>
                        Receive
                      </label>
                      <input
                        id={`receive-${index}`}
                        className="field w-20"
                        type="number"
                        min="0"
                        max={outstanding}
                        step="1"
                        disabled={outstanding === 0}
                        value={receiveValues[index] ?? ""}
                        onChange={(e) => setReceiveValues((values) => ({ ...values, [index]: e.target.value }))}
                      />
                    </div>
                    <div className="flex items-center gap-2">
                      <label className="text-xs font-semibold text-muted" htmlFor={`rejected-${index}`}>
                        Rejected
                      </label>
                      <input
                        id={`rejected-${index}`}
                        className="field w-20"
                        type="number"
                        min="0"
                        max={outstanding}
                        step="1"
                        disabled={outstanding === 0}
                        value={rejectedValues[index] ?? ""}
                        onChange={(e) => setRejectedValues((values) => ({ ...values, [index]: e.target.value }))}
                      />
                    </div>
                    <div className="flex items-center justify-end">
                      {outstanding === 0 ? (
                        <span className="text-xs font-bold uppercase text-primary">Complete</span>
                      ) : (
                        <span className="text-xs font-bold uppercase text-warning-strong">Pending</span>
                      )}
                    </div>
                  </div>
                );
              })}
            </div>

            <div className="flex flex-col gap-3 border-t border-border-subtle pt-4 sm:flex-row sm:items-center sm:justify-between">
              <p className="text-xs text-muted">
                The purchase is marked received when every line is fully received or rejected.
              </p>
              <div className="flex gap-2">
                <button type="button" className="btn-secondary" onClick={() => setReceiving(null)}>
                  Cancel
                </button>
                <button className="btn-primary" disabled={receivingBusy}>
                  {receivingBusy && <Loader2 size={15} className="animate-spin" />}
                  Receive shipment
                </button>
              </div>
            </div>
          </form>
        </div>
      )}
    </>
  );
}
