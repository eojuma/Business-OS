"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { api } from "@/lib/api";

export type Location = {
  id: string;
  name: string;
  code?: string;
  address?: string;
  active: boolean;
  is_default: boolean;
};

type LocationsContextValue = {
  locations: Location[];
  selectedId: string;
  selected: Location | null;
  loading: boolean;
  setSelectedId: (id: string) => void;
  refresh: () => Promise<void>;
};

const LocationsContext = createContext<LocationsContextValue | undefined>(undefined);
const STORAGE_KEY = "selected-location";

/** Loads active locations and keeps the selected location stable per browser. */
export function LocationsProvider({ children }: { children: ReactNode }) {
  const [locations, setLocations] = useState<Location[]>([]);
  const [selectedId, setSelectedIdState] = useState("");
  const [loading, setLoading] = useState(true);

  const refresh = useCallback(async () => {
    try {
      const res = await api.get("/locations");
      const rows: Location[] = res.data.data || [];
      setLocations(rows);
      setSelectedIdState((current) => {
        const stored = typeof window !== "undefined" ? localStorage.getItem(STORAGE_KEY) : null;
        const candidate = current || stored || "";
        if (rows.some((row) => row.id === candidate)) return candidate;
        return rows.find((row) => row.is_default)?.id || rows[0]?.id || "";
      });
    } catch {
      setLocations([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const setSelectedId = useCallback((id: string) => {
    setSelectedIdState(id);
    try {
      localStorage.setItem(STORAGE_KEY, id);
    } catch {
      // Storage may be unavailable; selection still works for this session.
    }
  }, []);

  const selected = useMemo(
    () => locations.find((location) => location.id === selectedId) || null,
    [locations, selectedId],
  );

  return (
    <LocationsContext.Provider value={{ locations, selectedId, selected, loading, setSelectedId, refresh }}>
      {children}
    </LocationsContext.Provider>
  );
}

export function useLocations() {
  const ctx = useContext(LocationsContext);
  if (!ctx) throw new Error("useLocations must be used within LocationsProvider");
  return ctx;
}
