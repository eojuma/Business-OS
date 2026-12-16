"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { X } from "lucide-react";

type SearchFilterNoticeProps = {
  /** Query string parameter that holds the deep-link filter. */
  param?: string;
  /** Label shown before the filter value. */
  label?: string;
};

/**
 * Banner shown when a global search result deep-links into a filtered list.
 * Clearing removes only this parameter so other filters survive.
 */
export function SearchFilterNotice({
  param = "search",
  label = "Search",
}: SearchFilterNoticeProps) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const value = (searchParams.get(param) ?? "").trim();

  if (!value) return null;

  function clear() {
    const next = new URLSearchParams(searchParams.toString());
    next.delete(param);
    const query = next.toString();
    router.replace(query ? `${pathname}?${query}` : pathname);
  }

  return (
    <div
      role="status"
      className="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-border-subtle bg-surface-muted px-3 py-2 text-sm"
    >
      <span className="text-muted">
        {label}: <strong className="text-foreground">{value}</strong>
      </span>
      <button
        type="button"
        onClick={clear}
        className="inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40"
      >
        <X size={13} aria-hidden /> Clear
      </button>
    </div>
  );
}
