"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import dynamic from "next/dynamic";
import { Camera, Loader2, ScanLine } from "lucide-react";
import { lookupProductByCode, type ScannedProduct } from "@/lib/scan";

const CameraScanDialog = dynamic(
  () => import("@/components/camera-scan-dialog").then((mod) => mod.CameraScanDialog),
  { ssr: false },
);

type Props = {
  onProduct: (product: ScannedProduct, code: string) => void | Promise<void>;
  placeholder?: string;
  autoFocus?: boolean;
  disabled?: boolean;
};

function errorMessage(error: unknown, code: string): string {
  const e = error as { response?: { data?: { error?: string }; status?: number } };
  if (e.response?.status === 404) return `No product matches barcode “${code}”.`;
  return e.response?.data?.error || "Could not look up that barcode.";
}

/** Hardware-scanner input with an optional camera scan dialog. */
export function BarcodeScanInput({
  onProduct,
  placeholder = "Scan barcode or QR, then press Enter",
  autoFocus = false,
  disabled = false,
}: Props) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [cameraOpen, setCameraOpen] = useState(false);

  useEffect(() => {
    if (autoFocus) inputRef.current?.focus();
  }, [autoFocus]);

  const submit = useCallback(
    async (raw: string) => {
      const next = raw.trim();
      if (!next || disabled) return;
      setBusy(true);
      setError("");
      try {
        const product = await lookupProductByCode(next);
        await onProduct(product, next);
        setCode("");
        inputRef.current?.focus();
      } catch (e) {
        setError(errorMessage(e, next));
      } finally {
        setBusy(false);
      }
    },
    [disabled, onProduct],
  );

  async function handleCameraCode(raw: string) {
    setCameraOpen(false);
    await submit(raw);
  }

  return (
    <>
      <div>
        <div className="flex gap-2">
          <div className="relative min-w-0 flex-1">
            <ScanLine size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-subtle" />
            <input
              ref={inputRef}
              className="field pl-9"
              value={code}
              disabled={disabled || busy}
              placeholder={placeholder}
              aria-label="Barcode or QR code"
              autoComplete="off"
              enterKeyHint="done"
              onChange={(e) => {
                setCode(e.target.value);
                if (error) setError("");
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void submit(code);
                } else if (e.key === "Escape") {
                  setCode("");
                  setError("");
                }
              }}
            />
          </div>
          <button
            type="button"
            className="btn-secondary px-3"
            disabled={disabled || busy}
            onClick={() => setCameraOpen(true)}
            aria-label="Scan with camera"
            title="Scan with camera"
          >
            {busy ? <Loader2 size={16} className="animate-spin" /> : <Camera size={16} />}
          </button>
        </div>
        {error && <p className="mt-1.5 rounded-lg bg-danger-soft p-2 text-xs text-danger">{error}</p>}
      </div>
      {cameraOpen && (
        <CameraScanDialog open onClose={() => setCameraOpen(false)} onDetected={handleCameraCode} />
      )}
    </>
  );
}
