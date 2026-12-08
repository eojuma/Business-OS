"use client";

import { useEffect, useRef, useState } from "react";
import { BrowserMultiFormatReader } from "@zxing/browser";
import { Camera, X } from "lucide-react";

type Props = {
  open: boolean;
  onClose: () => void;
  onDetected: (code: string) => void;
};

/** Camera-based QR/1D barcode scanner using the device camera. */
export function CameraScanDialog({ open, onClose, onDetected }: Props) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const onDetectedRef = useRef(onDetected);
  const [error, setError] = useState("");

  useEffect(() => {
    onDetectedRef.current = onDetected;
  }, [onDetected]);

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    let controls: { stop: () => void } | null = null;
    setError("");

    async function start() {
      if (!videoRef.current) return;
      try {
        const reader = new BrowserMultiFormatReader();
        controls = await reader.decodeFromVideoDevice(undefined, videoRef.current, (result) => {
          if (!result || cancelled) return;
          cancelled = true;
          controls?.stop();
          onDetectedRef.current(result.getText());
        });
        if (cancelled) controls?.stop();
      } catch {
        if (!cancelled) {
          setError("Camera unavailable. Allow camera access or use a hardware scanner.");
        }
      }
    }

    void start();
    return () => {
      cancelled = true;
      controls?.stop();
    };
  }, [open]);

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/60 p-4" role="dialog" aria-modal="true" aria-label="Scan barcode with camera">
      <div className="panel w-full max-w-lg overflow-hidden">
        <div className="flex items-center justify-between border-b border-border-subtle p-4">
          <div className="flex items-center gap-2">
            <Camera size={18} className="text-primary" />
            <p className="font-semibold">Scan barcode or QR</p>
          </div>
          <button type="button" aria-label="Close camera scanner" className="rounded-lg p-2 text-muted hover:bg-hover" onClick={onClose}>
            <X size={18} />
          </button>
        </div>
        <div className="bg-black">
          <video ref={videoRef} className="mx-auto aspect-video w-full object-cover" muted playsInline />
        </div>
        <div className="space-y-2 p-4 text-sm">
          {error ? (
            <p className="rounded-lg bg-danger-soft p-3 text-danger">{error}</p>
          ) : (
            <p className="text-muted">Point the camera at a barcode or QR code. The scanner closes when it finds a code.</p>
          )}
        </div>
      </div>
    </div>
  );
}
