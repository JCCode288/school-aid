import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { $api, fetchClient, onToken, refresh, setToken, toApiError, currentToken, type Schemas } from "./api/client";

export type Me = Schemas["IdentityMe"];

interface SessionValue {
  status: "loading" | "out" | "in";
  me?: Me;
  school: string;
  setSchool: (slug: string) => void;
  can: (right: string) => boolean;
  signIn: (login: string, password: string) => Promise<void>;
  firstSignIn: (login: string, code: string, password: string) => Promise<void>;
  signOut: () => Promise<void>;
  reloadMe: () => void;
}

const Ctx = createContext<SessionValue | null>(null);

const SCHOOL_KEY = "aid.school";

export function SessionProvider({ children }: { children: ReactNode }) {
  const qc = useQueryClient();
  const [token, setTok] = useState<string | null>(currentToken());
  const [booting, setBooting] = useState(true);
  const [school, setSchoolState] = useState(() => localStorage.getItem(SCHOOL_KEY) ?? import.meta.env.VITE_SCHOOL ?? "sma-contoh-1");

  useEffect(() => onToken(setTok), []);
  useEffect(() => {
    refresh().finally(() => setBooting(false));
  }, []);
  useEffect(() => {
    if (!token) qc.clear();
  }, [token, qc]);

  const meQuery = $api.useQuery("get", "/me", {}, { enabled: !!token, retry: false });

  const setSchool = useCallback((slug: string) => {
    localStorage.setItem(SCHOOL_KEY, slug);
    setSchoolState(slug);
  }, []);

  const afterSignIn = useCallback((data: Schemas["IdentitySignedIn"] | undefined) => {
    if (!data) throw toApiError(undefined);
    setToken(data.access_token);
  }, []);

  const signIn = useCallback(
    async (login: string, password: string) => {
      const { data, error, response } = await fetchClient.POST("/auth/login", { body: { school, login, password } });
      if (error) throw toApiError(error, response.status);
      afterSignIn(data);
    },
    [school, afterSignIn],
  );

  const firstSignIn = useCallback(
    async (login: string, code: string, password: string) => {
      const { data, error, response } = await fetchClient.POST("/auth/first-login", { body: { school, login, code, password } });
      if (error) throw toApiError(error, response.status);
      afterSignIn(data);
    },
    [school, afterSignIn],
  );

  const signOut = useCallback(async () => {
    await fetchClient.POST("/auth/logout").catch(() => undefined);
    setToken(null);
    qc.clear();
  }, [qc]);

  const me = meQuery.data;
  const value = useMemo<SessionValue>(
    () => ({
      status: booting ? "loading" : token ? (me ? "in" : meQuery.isError ? "out" : "loading") : "out",
      me,
      school,
      setSchool,
      can: (right) => Boolean(me?.rights?.[right]),
      signIn,
      firstSignIn,
      signOut,
      reloadMe: () => void meQuery.refetch(),
    }),
    [booting, token, me, meQuery, school, setSchool, signIn, firstSignIn, signOut],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useSession(): SessionValue {
  const v = useContext(Ctx);
  if (!v) throw new Error("useSession outside SessionProvider");
  return v;
}

export function useCan(right: string): boolean {
  return useSession().can(right);
}
