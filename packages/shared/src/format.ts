/** Formats integer minor units with the same KSh display as the web app. */
export function formatMoney(cents: number | null | undefined): string {
  const value = Number(cents ?? 0) / 100;
  return `KSh ${value.toLocaleString("en-KE", {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
  })}`;
}

/** Formats a count with grouping. */
export function formatCount(value: number | null | undefined): string {
  return Number(value ?? 0).toLocaleString("en-KE");
}

/** Formats an ISO timestamp for compact mobile list rows. */
export function formatDateTime(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleString("en-KE", {
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  });
}
