"use client";

import { useEffect, useState } from "react";
import { MapPin, Power, Star, X } from "lucide-react";
import { api } from "@/lib/api";
import { PageHeader } from "@/components/app-shell";
import { useLocations, type Location } from "@/hooks/useLocations";
import { usePermissions } from "@/hooks/usePermissions";
import { PERMISSIONS } from "@/lib/permissions";

function errorMessage(error: unknown, fallback: string): string {
  const e = error as { response?: { data?: { error?: string } } };
  return e.response?.data?.error || fallback;
}

export default function LocationsPage() {
  const { can } = usePermissions();
  const canRead = can(PERMISSIONS.locationsRead);
  const canManage = can(PERMISSIONS.locationsManage);
  const { locations, refresh } = useLocations();
  const [name, setName] = useState("");
  const [code, setCode] = useState("");
  const [address, setAddress] = useState("");
  const [isDefault, setIsDefault] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    void refresh();
  }, [refresh]);

  async function create(event: React.FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError("");
    try {
      await api.post("/locations", { name, code, address, is_default: isDefault });
      setName("");
      setCode("");
      setAddress("");
      setIsDefault(false);
      await refresh();
    } catch (e) {
      setError(errorMessage(e, "Failed to create location"));
    } finally {
      setSaving(false);
    }
  }

  async function setDefault(location: Location) {
    setError("");
    try {
      await api.patch(`/locations/${location.id}`, { is_default: true, active: true });
      await refresh();
    } catch (e) {
      setError(errorMessage(e, "Failed to set default location"));
    }
  }

  async function deactivate(location: Location) {
    setError("");
    try {
      await api.delete(`/locations/${location.id}`);
      await refresh();
    } catch (e) {
      setError(errorMessage(e, "Failed to disable location"));
    }
  }

  if (!canRead) return <div className="panel p-6 text-sm text-muted">Your role cannot view locations.</div>;

  return (
    <>
      <PageHeader
        eyebrow="Inventory"
        title="Locations"
        description="Manage the shops, stores and warehouses that hold stock."
      />

      {error && <p className="mb-4 flex items-start justify-between gap-3 rounded-lg bg-danger-soft p-3 text-sm text-danger"><span>{error}</span><button type="button" aria-label="Dismiss error" onClick={() => setError("")}><X size={15} /></button></p>}

      {canManage && (
        <form onSubmit={create} className="panel mb-6 grid gap-3 p-5 sm:grid-cols-2 xl:grid-cols-5">
          <input className="field" placeholder="Name (e.g. Main store)" value={name} onChange={(e) => setName(e.target.value)} required />
          <input className="field" placeholder="Code (optional)" value={code} onChange={(e) => setCode(e.target.value)} />
          <input className="field" placeholder="Address (optional)" value={address} onChange={(e) => setAddress(e.target.value)} />
          <label className="flex items-end gap-2 pb-2 text-sm text-muted">
            <input type="checkbox" checked={isDefault} onChange={(e) => setIsDefault(e.target.checked)} />
            Default location
          </label>
          <button className="btn-primary" disabled={saving}>{saving ? "Saving…" : "Add location"}</button>
        </form>
      )}

      <section className="panel overflow-hidden">
        <div className="border-b border-border-subtle p-5">
          <p className="eyebrow">Network</p>
          <h2 className="mt-1 text-lg font-bold">Stock locations</h2>
        </div>
        {locations.length === 0 ? (
          <p className="p-8 text-center text-sm text-muted"><MapPin className="mx-auto mb-2" /> No locations yet.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-surface-muted text-xs uppercase text-muted">
                <tr>
                  <th className="px-5 py-3">Name</th>
                  <th className="px-5 py-3">Code</th>
                  <th className="px-5 py-3">Address</th>
                  <th className="px-5 py-3 text-right">Default</th>
                  <th className="px-5 py-3 text-right">Status</th>
                  <th className="px-5 py-3 text-right">Actions</th>
                </tr>
              </thead>
              <tbody>
                {locations.map((location) => (
                  <tr key={location.id} className="border-t border-border-subtle">
                    <td className="px-5 py-4 font-semibold">{location.name}</td>
                    <td className="px-5 py-4 font-mono text-xs text-muted">{location.code || "—"}</td>
                    <td className="px-5 py-4 text-muted">{location.address || "—"}</td>
                    <td className="px-5 py-4 text-right">{location.is_default ? "Yes" : "—"}</td>
                    <td className="px-5 py-4 text-right">{location.active ? "Active" : "Disabled"}</td>
                    <td className="px-5 py-4">
                      {canManage && location.active && (
                        <div className="flex justify-end gap-2">
                          {!location.is_default && (
                            <button type="button" className="btn-secondary py-1.5 text-xs" onClick={() => setDefault(location)}>
                              <Star size={13} /> Default
                            </button>
                          )}
                          {!location.is_default && (
                            <button type="button" className="btn-secondary py-1.5 text-xs" onClick={() => deactivate(location)}>
                              <Power size={13} /> Disable
                            </button>
                          )}
                        </div>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  );
}
