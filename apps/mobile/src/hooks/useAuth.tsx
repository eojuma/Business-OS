import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { ApiError, type User } from "@business-os/shared";
import { endpoints, setSessionExpiredHandler } from "@/lib/endpoints";
import {
  clearSession,
  loadSession,
  saveSession,
} from "@/lib/secure-storage";

type AuthContextValue = {
  user: User | null;
  loading: boolean;
  sessionExpired: boolean;
  signIn: (email: string, password: string) => Promise<User>;
  signOut: () => Promise<void>;
  resendVerification: (email: string) => Promise<void>;
};

const AuthContext = createContext<AuthContextValue | undefined>(undefined);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [sessionExpired, setSessionExpired] = useState(false);

  useEffect(() => {
    let active = true;
    const unregister = setSessionExpiredHandler(async () => {
      await clearSession();
      if (!active) return;
      setUser(null);
      setSessionExpired(true);
    });

    async function restore() {
      const stored = await loadSession();
      if (!active) return;
      if (!stored.token) {
        setLoading(false);
        return;
      }
      if (stored.user) setUser(stored.user);

      try {
        const fresh = await endpoints.me();
        if (!active) return;
        setUser(fresh);
        await saveSession(stored.token, fresh);
        setSessionExpired(false);
      } catch (error) {
        if (!active) return;
        if (error instanceof ApiError && error.isUnauthorized) {
          await clearSession();
          setUser(null);
          setSessionExpired(true);
        } else if (error instanceof ApiError && error.isNetwork) {
          // Keep the cached user so the app can show offline states.
          if (!stored.user) setUser(null);
        } else {
          await clearSession();
          setUser(null);
        }
      } finally {
        if (active) setLoading(false);
      }
    }

    void restore();
    return () => {
      active = false;
      unregister();
    };
  }, []);

  const signIn = useCallback(async (email: string, password: string) => {
    const result = await endpoints.login({ email, password });
    await saveSession(result.token, result.user);
    setUser(result.user);
    setSessionExpired(false);
    return result.user;
  }, []);

  const signOut = useCallback(async () => {
    await clearSession();
    setUser(null);
    setSessionExpired(false);
  }, []);

  const resendVerification = useCallback(async (email: string) => {
    await endpoints.resendVerification(email);
  }, []);

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      loading,
      sessionExpired,
      signIn,
      signOut,
      resendVerification,
    }),
    [user, loading, sessionExpired, signIn, signOut, resendVerification],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);
  if (!context) throw new Error("useAuth must be used within AuthProvider");
  return context;
}
