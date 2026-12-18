import { useState } from "react";
import { Link } from "react-router-dom";
import { $api, list } from "../shared/api/client";
import { Checkbox } from "@/components/ui/checkbox";
import { Button, Field, Modal, Spinner } from "../shared/ui/kit";
import { dateTime } from "../shared/format";
import { useSession } from "../shared/session";
import { errorText, t } from "../shared/text/id";
import { Score, useAction } from "./common";

const actionLabel: Record<string, string> = { DECISION: "Keputusan", SCORE_OVERRIDE: "Penyesuaian skor", FORMULA: "Rumus baru", REOPEN: "Buka kembali pengajuan" };

export function Approvals() {
  const { me } = useSession();
  const zone = me?.school.time_zone ?? "Asia/Jakarta";
  const q = $api.useQuery("get", "/approval-requests", { params: { query: { status: "OPEN" } } });
  const many = $api.useMutation("post", "/approval-requests/votes");
  const act = useAction();
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [confirm, setConfirm] = useState(false);
  const [returning, setReturning] = useState(false);
  const [note, setNote] = useState("");
  const [results, setResults] = useState<{ request_id: string; status?: string; code?: string }[]>([]);
  const items = list(q.data);
  const mine = items.filter((r) => r.can_vote);
  const chosen = [...picked].filter((id) => mine.some((r) => r.id === id));
  const approvals = mine.filter((r) => picked.has(r.id) && r.proposal === "APPROVED").length;
  const rejections = mine.filter((r) => picked.has(r.id) && r.proposal === "REJECTED").length;

  const allPicked = mine.length > 0 && mine.every((r) => picked.has(r.id));
  const toggle = (id: string) => setPicked((s) => { const n = new Set(s); if (n.has(id)) n.delete(id); else n.add(id); return n; });

  async function vote(kind: "AGREE" | "RETURN") {
    const out = await act.run(() => many.mutateAsync({ body: { ids: chosen, vote: kind, note: kind === "RETURN" ? note : "" } }));
    setConfirm(false);
    setReturning(false);
    setNote("");
    if (out) {
      setResults(list(out));
      setPicked(new Set());
    }
  }

  if (q.isLoading) return <Spinner />;
  return (
    <>
      <h1>{t.office.approvals}</h1>
      {items.length === 0 && <p className="text-muted-foreground">Tidak ada usulan yang menunggu.</p>}
      {items.length > 0 && (
        <div className="overflow-x-auto"><table>
          <thead><tr><th className="w-10">{mine.length > 0 && <Checkbox aria-label={t.bulk.selectAll} checked={allPicked} onCheckedChange={(on) => setPicked(on === true ? new Set(mine.map((r) => r.id)) : new Set())} />}</th><th>Usulan</th><th>Siswa</th><th>Skor</th><th>Kunjungan</th><th>Alasan</th><th>Diusulkan</th><th /></tr></thead>
          <tbody>
            {items.map((r) => (
              <tr key={r.id}>
                <td>{r.can_vote && <Checkbox aria-label={`Pilih ${r.student_name ?? r.action}`} checked={picked.has(r.id)} onCheckedChange={() => toggle(r.id)} />}</td>
                <td><strong>{actionLabel[r.action] ?? r.action}</strong>{r.proposal !== "CHANGE" && <><br />{r.proposal === "APPROVED" ? "Diterima" : "Tidak diterima"}</>}</td>
                <td>{r.student_name ? <>{r.student_name}<br /><span className="text-muted-foreground">{r.class_name}</span></> : "—"}</td>
                <td><Score value={r.final_score} /></td>
                <td>{r.visited_at ? (r.visit_result === "ELIGIBLE" ? "Sesuai" : "Tidak sesuai") : r.application_id ? "Tidak dikunjungi" : "—"}</td>
                <td>{r.reason}</td>
                <td>{r.requested_by_name}<br /><span className="text-muted-foreground">{dateTime(r.created_at, zone)}</span></td>
                <td>{r.application_id && <Link to={`/kasus/${r.application_id}`}>Lihat bukti</Link>}{!r.can_vote && <><br /><span className="text-muted-foreground">{r.allow_own ? "Bukan penyetuju Anda" : "Anda bukan penyetuju, atau ini usulan Anda"}</span></>}</td>
              </tr>
            ))}
          </tbody>
        </table></div>
      )}
      {chosen.length > 0 && (
        <div className="sticky bottom-0 flex flex-wrap items-center gap-3 border-t border-line bg-surface p-3">
          <strong className="flex-1">{t.bulk.selected(chosen.length)}{approvals + rejections > 0 ? `: ${approvals} diterima, ${rejections} tidak diterima` : ""}</strong>
          <Button variant="secondary" onClick={() => setReturning(true)}>Kembalikan</Button>
          <Button onClick={() => setConfirm(true)}>Setujui</Button>
        </div>
      )}
      {act.box}
      {results.filter((r) => r.code).map((r) => <p key={r.request_id} className="mt-1 text-sm font-bold">{errorText(r.code)}</p>)}
      {results.length > 0 && <p className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-ok-bg text-ok">{results.filter((r) => !r.code).length} usulan diproses.</p>}
      <Modal open={confirm} title={`Setujui ${chosen.length} usulan ini?`} onClose={() => setConfirm(false)}>
        <p>{approvals} diterima, {rejections} tidak diterima. Keluarga akan melihat hasilnya.</p>
        <div className="flex flex-wrap items-center gap-3"><Button variant="secondary" onClick={() => setConfirm(false)}>Batal</Button><Button busy={act.busy} onClick={() => void vote("AGREE")}>Ya, setujui</Button></div>
      </Modal>
      <Modal open={returning} title={`Catatan untuk ${chosen.length} usulan yang dikembalikan`} onClose={() => setReturning(false)}>
        <Field label="Catatan" htmlFor="note"><textarea id="note" value={note} onChange={(e) => setNote(e.target.value)} /></Field>
        <div className="flex flex-wrap items-center gap-3"><Button variant="secondary" onClick={() => setReturning(false)}>Batal</Button><Button busy={act.busy} disabled={!note.trim()} onClick={() => void vote("RETURN")}>Kembalikan</Button></div>
      </Modal>
    </>
  );
}
