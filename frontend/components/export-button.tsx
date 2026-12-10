"use client";

import { useState } from "react";
import { Download, Loader2 } from "lucide-react";
import { downloadCsvExport, type ExportEntity, type ExportParams } from "@/lib/export";

type ExportButtonProps = {
  entity: ExportEntity;
  params?: ExportParams;
  label?: string;
  className?: string;
  disabled?: boolean;
};

/** Downloads a CSV export for the current page and filters. */
export function ExportButton({
  entity,
  params,
  label = "Export CSV",
  className = "btn-secondary",
  disabled = false,
}: ExportButtonProps) {
  const [exporting, setExporting] = useState(false);
  const [error, setError] = useState("");

  async function handleExport() {
    setExporting(true);
    setError("");
    try {
      await downloadCsvExport(entity, params);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Export failed");
    } finally {
      setExporting(false);
    }
  }

  return (
    <span className="inline-flex items-center gap-2">
      <button
        type="button"
        className={className}
        onClick={handleExport}
        disabled={disabled || exporting}
        title={error || undefined}
      >
        {exporting ? <Loader2 size={16} className="animate-spin" /> : <Download size={16} />}
        {exporting ? "Exporting..." : label}
      </button>
      {error && (
        <span className="text-xs text-danger" role="alert">
          {error}
        </span>
      )}
    </span>
  );
}
