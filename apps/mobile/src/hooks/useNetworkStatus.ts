import { useEffect, useState } from "react";
import NetInfo from "@react-native-community/netinfo";

/** Tracks whether the device has a usable network connection. */
export function useNetworkStatus(): boolean {
  const [offline, setOffline] = useState(false);

  useEffect(() => {
    let active = true;
    const apply = (isConnected: boolean | null, isInternetReachable: boolean | null) => {
      if (!active) return;
      setOffline(isConnected === false || isInternetReachable === false);
    };
    const unsubscribe = NetInfo.addEventListener((state) => {
      apply(state.isConnected, state.isInternetReachable);
    });
    NetInfo.fetch()
      .then((state) => apply(state.isConnected, state.isInternetReachable))
      .catch(() => undefined);
    return () => {
      active = false;
      unsubscribe();
    };
  }, []);

  return offline;
}
