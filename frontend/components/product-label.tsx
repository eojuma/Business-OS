"use client";

import { useEffect, useRef, useState } from "react";
import JsBarcode from "jsbarcode";
import { Printer, X } from "lucide-react";
import { QRCodeSVG } from "qrcode.react";

type LabelProduct = {
  name: string;
  sku?: string;
  barcode?: string;
  price?: number;
};

type Props = {
  open: boolean;
  product: LabelProduct | null;
  onClose: () => void;
};

/** Printable QR/Code128 product label. */
export function ProductLabelDialog({ open, product, onClose }: Props) {
  const svgRef = useRef<SVGSVGElement>(null);
  const [codeError, setCodeError] = useState(false);
  const code = (product?.barcode || product?.sku || "").trim();

  useEffect(() => {
    if (!open || !product || !code || !svgRef.current) return;
    setCodeError(false);
    try {
      JsBarcode(svgRef.current, code, {
        format: "CODE128",
        displayValue: true,
        fontSize: 14,
        height: 60,
        margin: 4,
      });
    } catch {
      setCodeError(true);
    }
  }, [open, product, code]);

  if (!open || !product) return null;

  return (
    <div className="fixed inset-0 z-[60] flex items-center justify-center bg-black/60 p-4" role="dialog" aria-modal="true" aria-label="Product label">
      <div className="panel w-full max-w-md p-5">
        <div className="mb-4 flex items-start justify-between">
          <div>
            <p className="eyebrow">Label</p>
            <h2 className="mt-1 text-lg font-bold">{product.name}</h2>
          </div>
          <button type="button" className="rounded-lg p-2 text-muted hover:bg-hover" aria-label="Close label" onClick={onClose}>
            <X size={18} />
          </button>
        </div>

        <div id="product-label-print" className="rounded-lg border border-border-subtle bg-white p-5 text-center text-gray-900">
          <p className="text-base font-bold">{product.name}</p>
          {product.sku && <p className="mt-1 text-xs text-gray-600">SKU {product.sku}</p>}
          <div className="mt-3 flex justify-center">
            <QRCodeSVG value={code || product.name} size={112} />
          </div>
          {code && !codeError ? (
            <svg ref={svgRef} className="mx-auto mt-3 max-w-full" />
          ) : (
            <p className="mt-3 font-mono text-sm tracking-wider">{code || "No barcode assigned"}</p>
          )}
          {product.price !== undefined && (
            <p className="mt-3 text-lg font-bold">KSh {(product.price / 100).toFixed(2)}</p>
          )}
          <p className="mt-2 font-mono text-xs tracking-wider">{code}</p>
        </div>

        <div className="mt-4 flex justify-end gap-2">
          <button type="button" className="btn-secondary" onClick={onClose}>
            Close
          </button>
          <button type="button" className="btn-primary" disabled={!code} onClick={() => window.print()}>
            <Printer size={15} /> Print label
          </button>
        </div>
      </div>

      <style>{`
        @media print {
          body * { visibility: hidden; }
          #product-label-print, #product-label-print * { visibility: visible; }
          #product-label-print {
            position: absolute;
            left: 0;
            top: 0;
            width: 100%;
            border: none;
            color: #111827 !important;
            background: #ffffff !important;
          }
        }
      `}</style>
    </div>
  );
}
