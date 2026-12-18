import { useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useSearchParams } from "react-router-dom";
import { $api, list, toApiError } from "../shared/api/client";
import { ErrorBox } from "../shared/ui/kit";

export function useAction() {
  const qc = useQueryClient();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [ok, setOk] = useState(false);
  async function run<T>(fn: () => Promise<T>): Promise<T | undefined> {
    setBusy(true);
    setError(null);
    setOk(false);
    try {
      const out = await fn();
      setOk(true);
      await qc.invalidateQueries();
      return out;
    } catch (e) {
      setError(toApiError(e));
      return undefined;
    } finally {
      setBusy(false);
    }
  }
  return { run, busy, ok, error, clear: () => setError(null), box: <ErrorBox error={error} /> };
}

export function usePeriod() {
  const periods = $api.useQuery("get", "/periods");
  const [params, setParams] = useSearchParams();
  const items = list(periods.data);
  const chosen = params.get("periode") ?? items[0]?.id ?? "";
  const period = items.find((p) => p.id === chosen) ?? items[0];
  const picker = (
    <label className="flex flex-wrap items-center gap-3">
      <span>Periode bantuan</span>
      <select
        value={chosen}
        onChange={(e) => {
          const next = new URLSearchParams(params);
          next.set("periode", e.target.value);
          next.delete("offset");
          setParams(next, { replace: true });
        }}
      >
        {items.map((p) => (
          <option key={p.id} value={p.id}>{p.name}</option>
        ))}
      </select>
    </label>
  );
  return { period, picker, loading: periods.isLoading };
}

export function Section({ title, children, aside }: { title: string; children: ReactNode; aside?: ReactNode }) {
  return (
    <section className="flex flex-col gap-3 rounded-card border border-line bg-surface px-4 py-3.5">
      <div className="flex flex-wrap items-center gap-3">
        <h2 className="flex-1">{title}</h2>
        {aside}
      </div>
      <div className="flex flex-col gap-3 [&>a]:self-start [&>button]:self-start">{children}</div>
    </section>
  );
}

export function Score({ value }: { value: number | null | undefined }) {
  if (value == null) return <span className="text-muted-foreground">—</span>;
  return (
    <span className="flex items-center gap-2 [&>i]:block [&>i]:h-2 [&>i]:bg-brand [&>i]:rounded">
      <i style={{ width: `${Math.max(2, value * 0.8)}px` }} />
      {value.toFixed(2).replace(".", ",")}
    </span>
  );
}

export function mapsLink(lat: number, lon: number): string {
  return `https://www.google.com/maps?q=${lat},${lon}`;
}
