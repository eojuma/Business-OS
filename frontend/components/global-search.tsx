"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useRouter } from "next/navigation";
import { Loader2, Search, X } from "lucide-react";
import { api } from "@/lib/api";
import {
  searchEntityLabel,
  searchResultHref,
  type SearchResult,
} from "@/lib/search";

const DEBOUNCE_MS = 250;
const MIN_QUERY_LENGTH = 2;

const ENTITY_TONE: Record<SearchResult["type"], string> = {
  product: "bg-primary-soft text-primary-hover",
  customer: "bg-surface-muted text-foreground",
  supplier: "bg-warning-soft text-warning-strong",
  sale: "bg-primary-soft text-primary-hover",
  purchase: "bg-surface-muted text-foreground",
};

type GlobalSearchContextValue = {
  openSearch: () => void;
};

const GlobalSearchContext = createContext<GlobalSearchContextValue | null>(null);

function useGlobalSearch(): GlobalSearchContextValue {
  const context = useContext(GlobalSearchContext);
  if (!context) {
    throw new Error("GlobalSearch components must be used within GlobalSearchProvider");
  }
  return context;
}

/**
 * Owns the command bar state so both the desktop and mobile triggers open the
 * same dialog. Mounted by the app shell only, so it never runs on auth pages.
 */
export function GlobalSearchProvider({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);

  const openSearch = useCallback(() => {
    setOpen(true);
  }, []);

  const closeSearch = useCallback(() => {
    setOpen(false);
  }, []);

  // Ctrl+K / Cmd+K is the platform-standard command palette shortcut. It
  // toggles so pressing it again closes the dialog.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (
        (event.metaKey || event.ctrlKey) &&
        !event.altKey &&
        event.key.toLowerCase() === "k"
      ) {
        event.preventDefault();
        setOpen((current) => !current);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  // The dialog is modal on every viewport, so keep the page behind it still.
  useEffect(() => {
    if (!open) return;
    const previous = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      document.body.style.overflow = previous;
    };
  }, [open]);

  return (
    <GlobalSearchContext.Provider value={{ openSearch }}>
      {children}
      <GlobalSearchDialog open={open} onClose={closeSearch} />
    </GlobalSearchContext.Provider>
  );
}

type TriggerProps = {
  variant?: "sidebar" | "icon";
  className?: string;
};

/** Search trigger used by the desktop sidebar and the mobile header. */
export function GlobalSearchTrigger({
  variant = "sidebar",
  className = "",
}: TriggerProps) {
  const { openSearch } = useGlobalSearch();

  if (variant === "icon") {
    return (
      <button
        type="button"
        aria-label="Open global search"
        onClick={openSearch}
        className={`rounded-lg p-2 text-muted transition hover:bg-hover hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40 ${className}`}
      >
        <Search size={20} aria-hidden />
      </button>
    );
  }

  return (
    <button
      type="button"
      aria-label="Open global search"
      onClick={openSearch}
      className={`mb-4 flex w-full items-center gap-2 rounded-lg border border-border bg-surface-muted px-3 py-2 text-sm text-muted transition hover:border-primary/40 hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40 ${className}`}
    >
      <Search size={16} aria-hidden />
      <span className="flex-1 text-left">Search</span>
      <kbd className="rounded border border-border bg-card px-1.5 py-0.5 text-[10px] font-semibold text-subtle">
        Ctrl K
      </kbd>
    </button>
  );
}

type DialogProps = {
  open: boolean;
  onClose: () => void;
};

function GlobalSearchDialog({ open, onClose }: DialogProps) {
  const router = useRouter();
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<SearchResult[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [activeIndex, setActiveIndex] = useState(-1);

  const dialogRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const requestSequence = useRef(0);

  const trimmed = query.trim();
  const hasQuery = trimmed.length >= MIN_QUERY_LENGTH;

  /** Clears transient state so reopening never shows a stale result list. */
  const reset = useCallback(() => {
    requestSequence.current += 1;
    setQuery("");
    setResults([]);
    setLoading(false);
    setError("");
    setActiveIndex(-1);
  }, []);

  const close = useCallback(() => {
    reset();
    onClose();
  }, [onClose, reset]);

  // Focus the input on open, trap Tab inside the dialog, and return focus to
  // whichever trigger opened it. Escape is handled here so it works from every
  // focusable element inside the dialog.
  useEffect(() => {
    if (!open) {
      requestSequence.current += 1;
      return;
    }
    const dialog = dialogRef.current;
    const previous = document.activeElement as HTMLElement | null;
    const frame = window.requestAnimationFrame(() => inputRef.current?.focus());

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        close();
        return;
      }
      if (event.key !== "Tab" || !dialog) return;
      const focusable = Array.from(
        dialog.querySelectorAll<HTMLElement>(
          'input:not([disabled]):not([tabindex="-1"]), button:not([disabled]):not([tabindex="-1"])',
        ),
      ).filter((element) => element.offsetParent !== null);
      if (focusable.length === 0) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    };

    dialog?.addEventListener("keydown", onKeyDown);
    return () => {
      window.cancelAnimationFrame(frame);
      dialog?.removeEventListener("keydown", onKeyDown);
      previous?.focus?.();
    };
  }, [close, open]);

  // Requests are debounced and sequence-checked so a slow response for an old
  // query can never overwrite the current result list.
  useEffect(() => {
    if (!open) return;
    if (!hasQuery) {
      requestSequence.current += 1;
      setResults([]);
      setLoading(false);
      setError("");
      setActiveIndex(-1);
      return;
    }

    const sequence = ++requestSequence.current;
    setLoading(true);
    setError("");
    const timer = window.setTimeout(() => {
      api
        .get("/search", { params: { q: trimmed } })
        .then((response) => {
          if (sequence !== requestSequence.current) return;
          const rows = response.data?.data?.results;
          const next: SearchResult[] = Array.isArray(rows) ? rows : [];
          setResults(next);
          setActiveIndex(next.length > 0 ? 0 : -1);
        })
        .catch(() => {
          if (sequence !== requestSequence.current) return;
          setResults([]);
          setActiveIndex(-1);
          setError("Search failed. Try again.");
        })
        .finally(() => {
          if (sequence === requestSequence.current) setLoading(false);
        });
    }, DEBOUNCE_MS);

    return () => window.clearTimeout(timer);
  }, [hasQuery, open, trimmed]);

  function navigate(result: SearchResult) {
    const href = searchResultHref(result);
    close();
    router.push(href);
  }

  function onInputKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (event.key === "ArrowDown") {
      if (results.length === 0) return;
      event.preventDefault();
      setActiveIndex((current) => (current + 1) % results.length);
      return;
    }
    if (event.key === "ArrowUp") {
      if (results.length === 0) return;
      event.preventDefault();
      setActiveIndex((current) => (current - 1 + results.length) % results.length);
      return;
    }
    if (event.key === "Enter") {
      const result = results[activeIndex];
      if (!result) return;
      event.preventDefault();
      navigate(result);
    }
  }

  if (!open) return null;

  const activeId =
    activeIndex >= 0 ? `global-search-option-${activeIndex}` : undefined;

  return (
    <div
      className="fixed inset-0 z-[70] flex items-start justify-center bg-black/40 p-4 pt-[8vh] backdrop-blur-sm sm:pt-[12vh]"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) close();
      }}
    >
      <div
        ref={dialogRef}
        role="dialog"
        aria-modal="true"
        aria-label="Global search"
        className="flex max-h-[80vh] w-full max-w-2xl flex-col overflow-hidden rounded-xl border border-border bg-card shadow-2xl"
      >
        <div className="flex items-center gap-3 border-b border-border-subtle px-4">
          <Search size={18} className="shrink-0 text-subtle" aria-hidden />
          <input
            ref={inputRef}
            role="combobox"
            aria-expanded={results.length > 0}
            aria-controls="global-search-results"
            aria-activedescendant={activeId}
            aria-autocomplete="list"
            className="min-w-0 flex-1 bg-transparent py-4 text-sm text-foreground outline-none placeholder:text-subtle"
            placeholder="Search products, customers, suppliers, sales and purchases…"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={onInputKeyDown}
            autoComplete="off"
            spellCheck={false}
          />
          {loading && (
            <Loader2 size={16} className="shrink-0 animate-spin text-subtle" aria-label="Searching" />
          )}
          <button
            type="button"
            aria-label="Close global search"
            onClick={close}
            className="rounded p-1.5 text-muted transition hover:bg-hover hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary/40"
          >
            <X size={17} />
          </button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-2">
          {!hasQuery ? (
            <p className="px-3 py-8 text-center text-sm text-muted">
              Type at least {MIN_QUERY_LENGTH} characters to search your workspace.
            </p>
          ) : error ? (
            <p role="alert" className="px-3 py-8 text-center text-sm text-danger">
              {error}
            </p>
          ) : !loading && results.length === 0 ? (
            <p className="px-3 py-8 text-center text-sm text-muted">
              No matches for &ldquo;{trimmed}&rdquo;.
            </p>
          ) : (
            <ul
              id="global-search-results"
              role="listbox"
              aria-label="Search results"
              className="space-y-1"
            >
              {results.map((result, index) => (
                <li key={`${result.type}-${result.id}`}>
                  <button
                    type="button"
                    role="option"
                    aria-selected={index === activeIndex}
                    id={`global-search-option-${index}`}
                    tabIndex={-1}
                    onMouseDown={(event) => event.preventDefault()}
                    onMouseEnter={() => setActiveIndex(index)}
                    onClick={() => navigate(result)}
                    className={`flex w-full items-start gap-3 rounded-lg px-3 py-2.5 text-left transition ${
                      index === activeIndex ? "bg-hover" : "hover:bg-hover"
                    }`}
                  >
                    <span
                      className={`mt-0.5 shrink-0 rounded px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide ${ENTITY_TONE[result.type]}`}
                    >
                      {searchEntityLabel(result.type)}
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-semibold text-foreground">
                        {result.title}
                      </span>
                      {result.subtitle && (
                        <span className="block truncate text-xs text-muted">
                          {result.subtitle}
                        </span>
                      )}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="flex items-center justify-between border-t border-border-subtle bg-surface-muted px-4 py-2 text-[11px] text-subtle">
          <span>↑ ↓ navigate · Enter open · Esc close</span>
          <span>Global search</span>
        </div>
      </div>
    </div>
  );
}
