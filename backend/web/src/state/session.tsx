import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";

import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import type { Me } from "../api/types";

/** The shape the session context exposes. */
interface SessionContextValue {
  /** The signed-in caller, null while signed out or still loading. */
  session: Me | null;
  /** Whether the first lookup is still running. */
  loading: boolean;
  /** Re-reads the signed-in caller from the server. */
  refresh: () => Promise<Me | null>;
  /** Signs in with the break-glass credentials. */
  signIn: (username: string, password: string) => Promise<Me>;
  /** Ends the current session. */
  signOut: () => Promise<void>;
}

/** The context holding the signed-in caller. */
const SessionContext = createContext<SessionContextValue | null>(null);

/** Provides the signed-in caller to the whole tree. */
export function SessionProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Me | null>(null);
  const [loading, setLoading] = useState(true);

  const refresh = useCallback(async (): Promise<Me | null> => {
    try {
      const me = await api.me();
      setSession(me);
      return me;
    } catch (error) {
      // A signed-out caller answers 401, which is not an error worth surfacing.
      if (error instanceof ApiError && error.status === 401) {
        setSession(null);
        return null;
      }
      setSession(null);
      return null;
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const signIn = useCallback(async (username: string, password: string) => {
    const me = await api.localLogin(username, password);
    setSession(me);
    return me;
  }, []);

  const signOut = useCallback(async () => {
    try {
      await api.logout();
    } catch (error) {
      // The cookie is dropped by the server even when the call fails, so the
      // local state is cleared either way.
      if (!(error instanceof ApiError)) {
        throw error;
      }
    }
    setSession(null);
  }, []);

  const value = useMemo<SessionContextValue>(
    () => ({ session, loading, refresh, signIn, signOut }),
    [session, loading, refresh, signIn, signOut],
  );

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

/** Returns the signed-in caller and the sign-in helpers. */
export function useSession(): SessionContextValue {
  const context = useContext(SessionContext);
  if (context === null) {
    throw new Error("useSession must be used inside a SessionProvider");
  }
  return context;
}