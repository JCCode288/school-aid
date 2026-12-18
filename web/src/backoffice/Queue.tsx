import { Link, useSearchParams } from "react-router-dom";
import { btn, chipFilled } from "../theme/classes";
import { $api, list } from "../shared/api/client";
import { Spinner } from "../shared/ui/kit";
import { t } from "../shared/text/id";
import { dateLong } from "../shared/format";
import { useSession } from "../shared/session";
import { Score, usePeriod } from "./common";

const statusOrder = ["VERIFIED", "SURVEY", "SURVEYED", "DECIDING", "REVISION", "SUBMITTED", "APPROVED", "REJECTED"];

export function Queue() {
  const { me } = useSession();
  const { period, picker, loading } = usePeriod();
  const [params, setParams] = useSearchParams();
  const status = params.get("status") ?? "";
  const q = params.get("q") ?? "";
  const sort = params.get("sort") ?? "score";
  const offset = Number(params.get("offset") ?? 0);
  const set = (k: string, v: string) => {
    const next = new URLSearchParams(params);
    if (v) next.set(k, v);
    else next.delete(k);
    if (k !== "offset") next.delete("offset");
    setParams(next, { replace: true });
  };
  const query = $api.useQuery("get", "/queue", { params: { query: { period: period?.id ?? "", status: status || undefined, q: q || undefined, sort, limit: "50", offset: String(offset) } } }, { enabled: !!period });
  const zone = me?.school.time_zone ?? "Asia/Jakarta";
  if (loading) return <Spinner />;
  const rows = list(query.data);
  const counts = query.data?.counts ?? [];
  const items = query.data?.items ?? [];
  void rows;
  return (
    <>
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="flex-1">{t.office.queue}</h1>
        {picker}
      </div>
      <div className="flex flex-wrap gap-2 my-3" role="group" aria-label="Status">
        <button className={chipFilled(status === "")} onClick={() => set("status", "")}>Semua</button>
        {[...counts].sort((a, b) => statusOrder.indexOf(a.status) - statusOrder.indexOf(b.status)).map((c) => (
          <button key={c.status} className={chipFilled(status === c.status)} onClick={() => set("status", c.status)}>
            {t.staffStatus[c.status]} ({c.count})
          </button>
        ))}
      </div>
      <div className="mb-4 flex flex-wrap items-center gap-3">
        <input type="search" aria-label={t.office.search} placeholder={t.office.search} defaultValue={q} onKeyDown={(e) => e.key === "Enter" && set("q", e.currentTarget.value)} className="min-w-0 flex-1 basis-60" />
        <select value={sort} onChange={(e) => set("sort", e.target.value)} aria-label="Urutan">
          <option value="score">{t.office.sortScore}</option>
          <option value="waiting">{t.office.sortWaiting}</option>
        </select>
      </div>
      {query.isLoading ? <Spinner /> : items.length === 0 ? <p className="text-muted-foreground">{t.office.empty}</p> : (
        <div className="overflow-x-auto rounded-card border border-line">
        <table className="min-w-[760px]">
          <thead>
            <tr><th>{t.office.student}</th><th>{t.office.score}</th><th>Status</th><th>{t.office.suggestion}</th><th>{t.office.waiting}</th><th /></tr>
          </thead>
          <tbody>
            {items.map((r) => {
              const days = r.status_since ? Math.max(0, Math.floor((Date.now() - new Date(r.status_since).getTime()) / 86_400_000)) : 0;
              return (
                <tr key={r.application_id}>
                  <td><strong>{r.full_name}</strong><br /><span className="text-muted-foreground">{r.class_name} · {r.student_no}</span></td>
                  <td><Score value={r.final_score} /> {r.is_overridden && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-warn-bg text-warn">disesuaikan</span>}</td>
                  <td>{t.staffStatus[r.status]}{r.round > 1 && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-tint text-brand">putaran {r.round}</span>}</td>
                  <td>{r.final_recommendation ? t.recommendation[r.final_recommendation] : "—"}</td>
                  <td title={r.status_since ? dateLong(r.status_since, zone) : ""}>{t.office.days(days)}</td>
                  <td><Link className={btn("primary", "min-h-9 w-auto px-4 text-base")} to={`/kasus/${r.application_id}`}>{t.office.open}</Link></td>
                </tr>
              );
            })}
          </tbody>
        </table>
        </div>
      )}
      <div className="flex flex-wrap items-center gap-3 justify-end" style={{ marginTop: 12 }}>
        {offset > 0 && <button className={btn("secondary")} onClick={() => set("offset", String(Math.max(0, offset - 50)))}>‹</button>}
        {items.length === 50 && <button className={btn("secondary")} onClick={() => set("offset", String(offset + 50))}>{t.office.more} ›</button>}
      </div>
    </>
  );
}
