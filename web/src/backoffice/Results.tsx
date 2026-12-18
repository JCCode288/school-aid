import { useState } from "react";
import { Link } from "react-router-dom";
import { $api, download, list, toApiError } from "../shared/api/client";
import { Checkbox } from "@/components/ui/checkbox";
import { Button, ErrorBox, Field, Spinner } from "../shared/ui/kit";
import { dateLong } from "../shared/format";
import { useSession } from "../shared/session";
import { errorText, t } from "../shared/text/id";
import { Score, Section, usePeriod, useAction } from "./common";

export function Results() {
  const { me, can } = useSession();
  const zone = me?.school.time_zone ?? "Asia/Jakarta";
  const { period, picker, loading } = usePeriod();
  const id = period?.id ?? "";
  const numbers = $api.useQuery("get", "/periods/{id}/numbers", { params: { path: { id } } }, { enabled: !!id });
  const proposals = $api.useQuery("get", "/periods/{id}/proposals", { params: { path: { id } } }, { enabled: !!id && can("RESULT_PROPOSE") });
  const results = $api.useQuery("get", "/periods/{id}/results", { params: { path: { id } } }, { enabled: !!id });
  const many = $api.useMutation("post", "/periods/{id}/proposals");
  const act = useAction();
  const [picked, setPicked] = useState<Record<string, "APPROVED" | "REJECTED">>({});
  const [reason, setReason] = useState("");
  const [ticked, setTicked] = useState<Set<string>>(new Set());
  const [error, setError] = useState<unknown>(null);
  const [outcome, setOutcome] = useState<{ application_id: string; code?: string }[]>([]);
  if (loading) return <Spinner />;
  const n = numbers.data;
  const q = proposals.data?.quota;
  const chosen = Object.entries(picked);
  const wantApprove = chosen.filter(([, r]) => r === "APPROVED").length;
  const wantReject = chosen.length - wantApprove;
  const candidates = proposals.data?.candidates ?? [];
  const allTicked = candidates.length > 0 && candidates.every((c) => ticked.has(c.application_id));
  const overBy = q ? q.approved + q.proposed_approve + wantApprove - q.quota : 0;
  const toggleTick = (id: string) => setTicked((s) => { const n = new Set(s); if (n.has(id)) n.delete(id); else n.add(id); return n; });
  const markTicked = (result: "APPROVED" | "REJECTED") => {
    setPicked((p) => ({ ...p, ...Object.fromEntries([...ticked].map((id) => [id, result])) }));
    setTicked(new Set());
  };

  return (
    <>
      <div className="flex flex-wrap items-center gap-3"><h1 className="flex-1">{t.office.results}</h1>{picker}</div>
      {n && (
        <div className="flex flex-wrap items-center gap-3" role="list" aria-label="Angka periode">
          {[
            ["Pengajuan", n.applications], ["Menunggu", n.waiting], ["Diterima", n.given], ["Tidak diterima", n.rejected], ["Skor disesuaikan", n.overridden],
            ["Salah sasaran (dari kunjungan)", `${n.given_wrongly} dari ${n.given_visited}`], ["Terlewat (kunjungan acak)", `${n.missed} dari ${n.random_visited}`],
          ].map(([label, value]) => (
            <div key={String(label)} className="border border-line rounded-card px-4 py-3.5 bg-surface" role="listitem" style={{ minWidth: 150 }}><small className="text-muted-foreground">{label}</small><br /><strong style={{ fontSize: 22 }}>{value}</strong></div>
          ))}
        </div>
      )}
      {can("RESULT_PROPOSE") && proposals.data && (
        <Section title="Usulan hasil" aside={q && <span>Kuota terpakai: <strong>{q.approved + q.proposed_approve} dari {q.quota}</strong></span>}>
          {(proposals.data.over_quota || overBy > 0) && <p className="mt-1 text-sm font-bold">{overBy > 0 ? t.bulk.overQuota(overBy) : "Usulan diterima melebihi kuota. Periksa sebelum mengirim."}</p>}
          <Field label="Alasan untuk semua yang dipilih" htmlFor="why"><input id="why" value={reason} onChange={(e) => setReason(e.target.value)} /></Field>
          {ticked.size > 0 && (
            <div className="sticky top-2 z-10 flex flex-wrap items-center gap-3 rounded-card border border-line bg-tint px-3 py-2.5 shadow-sm" role="group" aria-label="Aksi untuk yang dipilih">
              <strong className="flex-1">{t.bulk.selected(ticked.size)}</strong>
              <Button variant="secondary" onClick={() => setTicked(new Set())}>{t.bulk.clear}</Button>
              <Button variant="danger" onClick={() => markTicked("REJECTED")}>{t.bulk.reject}</Button>
              <Button onClick={() => markTicked("APPROVED")}>{t.bulk.approve}</Button>
            </div>
          )}
          <div className="overflow-x-auto"><table>
            <thead><tr><th className="w-10"><Checkbox aria-label={t.bulk.selectAll} checked={allTicked} onCheckedChange={(on) => setTicked(on === true ? new Set(candidates.map((c) => c.application_id)) : new Set())} /></th><th>Siswa</th><th>Skor</th><th>Saran</th><th>Kunjungan</th><th>Usulkan</th></tr></thead>
            <tbody>
              {(proposals.data.candidates ?? []).map((c) => (
                <tr key={c.application_id} className={ticked.has(c.application_id) ? "bg-tint" : undefined}>
                  <td><Checkbox aria-label={`Pilih ${c.full_name}`} checked={ticked.has(c.application_id)} onCheckedChange={() => toggleTick(c.application_id)} /></td>
                  <td><Link to={`/kasus/${c.application_id}`}>{c.full_name}</Link><br /><span className="text-muted-foreground">{c.class_name}</span></td>
                  <td><Score value={c.final_score} /></td>
                  <td>{c.final_recommendation ? t.recommendation[c.final_recommendation] : "—"}</td>
                  <td>{c.visited_at ? "Sudah" : "Belum"}</td>
                  <td>
                    <select aria-label={`Usulan untuk ${c.full_name}`} value={picked[c.application_id] ?? ""} onChange={(e) => setPicked((p) => { const next = { ...p }; if (e.target.value) next[c.application_id] = e.target.value as "APPROVED"; else delete next[c.application_id]; return next; })}>
                      <option value="">—</option><option value="APPROVED">Diterima</option><option value="REJECTED">Tidak diterima</option>
                    </select>
                  </td>
                </tr>
              ))}
            </tbody>
          </table></div>
          {chosen.length > 0 && (
            <div className="sticky bottom-0 z-10 flex flex-wrap items-center gap-3 border-t border-line bg-surface py-3">
              <span className="flex-1">{t.bulk.marked(wantApprove, wantReject)}</span>
              <Button busy={act.busy} disabled={reason.trim().length < 5} onClick={async () => {
                const out = await act.run(() => many.mutateAsync({ params: { path: { id } }, body: { items: chosen.map(([application_id, result]) => ({ application_id, result, reason })) } }));
                if (out) { setOutcome(list(out)); setPicked({}); }
              }}>Usulkan ke penyetuju</Button>
            </div>
          )}
          {act.box}
          {outcome.filter((o) => o.code).map((o) => <p key={o.application_id} className="mt-1 text-sm font-bold">{errorText(o.code)}</p>)}
        </Section>
      )}
      <Section
        title="Hasil yang sudah diputuskan"
        aside={can("RESULT_EXPORT") && (
          <Button variant="secondary" onClick={async () => { setError(null); try { await download(`/periods/${id}/results.xlsx`, "hasil.xlsx"); } catch (e) { setError(toApiError(e)); } }}>Unduh hasil (Excel)</Button>
        )}
      >
        <ErrorBox error={error} />
        <div className="overflow-x-auto"><table>
          <thead><tr><th>Siswa</th><th>Hasil</th><th>Alasan</th><th>Tanggal</th></tr></thead>
          <tbody>
            {list(results.data).map((r) => (
              <tr key={r.application_id}><td>{r.full_name}<br /><span className="text-muted-foreground">{r.class_name} · {r.student_no}</span></td><td>{r.result === "APPROVED" ? "Diterima" : "Tidak diterima"}</td><td>{r.reason}</td><td>{dateLong(r.decided_at, zone)}</td></tr>
            ))}
          </tbody>
        </table></div>
        <p className="text-muted-foreground">File hanya berisi nomor induk, nama, kelas, hasil, alasan dan tanggal.</p>
      </Section>
    </>
  );
}
