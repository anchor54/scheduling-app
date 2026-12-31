import { useMutation, useQueryClient } from '@tanstack/react-query';
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react';
import { api, ApiError, setToken, whenSignedOut } from './api';
import { load, save } from './storage';
import type { Me, Session } from './types';

const KEY = 'fermata.session';

type Value = {
  ready: boolean;
  me: Me | null;
  signIn: (s: Session) => void;
  signOut: () => void;
  setMe: (me: Me) => void;
};
const Ctx = createContext<Value | null>(null);

export function SessionProvider({ children }: { children: ReactNode }) {
  const queries = useQueryClient();
  const [ready, setReady] = useState(false);
  const [session, setSession] = useState<Session | null>(null);

  const apply = useCallback((s: Session | null) => {
    setToken(s?.token ?? null);
    setSession(s);
    void save(KEY, s && JSON.stringify(s));
  }, []);
  const signOut = useCallback(() => { apply(null); queries.clear(); }, [apply, queries]);

  useEffect(() => {
    whenSignedOut(signOut);
    void (async () => {
      let kept: Session | null = null;
      try { kept = JSON.parse((await load(KEY)) ?? 'null'); } catch { /* unreadable: sign in again */ }
      if (kept) {
        setToken(kept.token);
        setSession(kept); // open straight away, then refresh
        api.get<Me>('/me').then((me) => apply({ token: kept.token, me })).catch(() => {});
      }
      setReady(true);
    })();
  }, [apply, signOut]);

  // "Today" moves on while the app stays open.
  const token = session?.token;
  useEffect(() => {
    if (!token) return;
    const t = setInterval(() => { api.get<Me>('/me').then((me) => apply({ token, me })).catch(() => {}); }, 10 * 60_000);
    return () => clearInterval(t);
  }, [token, apply]);

  const value = useMemo<Value>(() => ({
    ready, me: session?.me ?? null, signOut,
    signIn: (s) => { queries.clear(); apply(s); },
    setMe: (me) => session && apply({ ...session, me }),
  }), [ready, session, signOut, apply, queries]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useSession() {
  const v = useContext(Ctx);
  if (!v) throw new Error('useSession needs SessionProvider');
  return v;
}

export function useMe(): Me {
  const { me } = useSession();
  if (!me) throw new Error('signed out');
  return me;
}

/** Runs a change on the server, then refreshes everything on screen. */
export function useAction<A, R>(fn: (a: A) => Promise<R>, done?: (r: R, a: A) => void) {
  const queries = useQueryClient();
  const m = useMutation({
    mutationFn: fn,
    onSuccess: (r, a) => { void queries.invalidateQueries(); done?.(r, a); },
    onError: (e) => { if (e instanceof ApiError && e.status === 409) void queries.invalidateQueries(); },
  });
  return { run: m.mutate, busy: m.isPending, error: m.error?.message ?? '', reset: m.reset };
}
