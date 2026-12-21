import { useCallback, useEffect, useRef, useState } from "react";
import { errorMessage, isAbortError, isNetworkError } from "@/lib/errors";

export type ResourceState<T> = {
  data: T | null;
  loading: boolean;
  refreshing: boolean;
  error: string;
  networkError: boolean;
  refresh: () => Promise<void>;
  reload: () => void;
};

/**
 * Small data-loading hook shared by mobile screens. It supports initial
 * loading, pull-to-refresh, abort on unmount, retry and network error flags.
 */
export function useResource<T>(
  loader: (signal?: AbortSignal) => Promise<T>,
  options: { enabled?: boolean } = {},
): ResourceState<T> {
  const enabled = options.enabled ?? true;
  const [data, setData] = useState<T | null>(null);
  const [loading, setLoading] = useState(enabled);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState("");
  const [networkError, setNetworkError] = useState(false);
  const [reloadKey, setReloadKey] = useState(0);
  const sequence = useRef(0);

  const run = useCallback(
    async (mode: "initial" | "refresh", signal?: AbortSignal) => {
      const id = ++sequence.current;
      if (mode === "initial") setLoading(true);
      else setRefreshing(true);
      setError("");
      setNetworkError(false);
      try {
        const result = await loader(signal);
        if (id === sequence.current) setData(result);
      } catch (failure) {
        if (isAbortError(failure) || signal?.aborted) return;
        if (id === sequence.current) {
          setError(errorMessage(failure, "Something went wrong. Please try again."));
          setNetworkError(isNetworkError(failure));
        }
      } finally {
        if (id === sequence.current) {
          setLoading(false);
          setRefreshing(false);
        }
      }
    },
    [loader],
  );

  useEffect(() => {
    if (!enabled) {
      return;
    }
    const controller = new AbortController();
    let cancelled = false;
    // Start on a microtask so the effect body does not set state synchronously.
    Promise.resolve().then(() => {
      if (!cancelled) void run("initial", controller.signal);
    });
    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [enabled, reloadKey, run]);

  const refresh = useCallback(async () => {
    if (!enabled) return;
    await run("refresh");
  }, [enabled, run]);

  const reload = useCallback(() => {
    setReloadKey((value) => value + 1);
  }, []);

  return { data, loading, refreshing, error, networkError, refresh, reload };
}
