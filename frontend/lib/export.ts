import axios from "axios";
import { api } from "@/lib/api";
import { saveBlob } from "@/lib/download";

export type ExportEntity =
  | "products"
  | "sales"
  | "purchases"
  | "customers"
  | "suppliers"
  | "expenses";

export type ExportParams = Record<string, string | number | boolean | null | undefined>;

/** Extracts the filename from a Content-Disposition header, with a dated fallback. */
export function exportFilename(
  contentDisposition: string | undefined,
  entity: ExportEntity,
  today = new Date(),
): string {
  const header = contentDisposition || "";
  const quoted = /filename="([^"]+)"/i.exec(header);
  if (quoted?.[1]) return quoted[1];
  const bare = /filename=([^;]+)/i.exec(header);
  if (bare?.[1]) return bare[1].trim();
  return `${entity}-${today.toISOString().slice(0, 10)}.csv`;
}

function compactParams(params: ExportParams): Record<string, string | number | boolean> {
  const result: Record<string, string | number | boolean> = {};
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === "") continue;
    result[key] = value;
  }
  return result;
}

async function blobErrorMessage(blob: Blob): Promise<string> {
  try {
    const data = JSON.parse(await blob.text()) as { error?: unknown };
    if (typeof data.error === "string") return data.error;
  } catch {
    // Non-JSON error body: fall back to the generic message below.
  }
  return "";
}

/** Downloads a CSV export with the bearer token and saves it to disk. */
export async function downloadCsvExport(entity: ExportEntity, params: ExportParams = {}): Promise<void> {
  try {
    const response = await api.get(`/exports/${entity}`, {
      params: compactParams(params),
      responseType: "blob",
    });
    const header = response.headers["content-disposition"] as string | undefined;
    saveBlob(response.data as Blob, exportFilename(header, entity));
  } catch (error) {
    if (axios.isAxiosError(error) && error.response?.data instanceof Blob) {
      const message = await blobErrorMessage(error.response.data);
      throw new Error(message || "Export failed");
    }
    throw error;
  }
}
