import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { $api, list, type Schemas } from "../shared/api/client";
import { Button, Choice, Field, Modal, Spinner, TextField } from "../shared/ui/kit";
import { SecureFile } from "../shared/ui/SecureFile";
import { MapPin } from "../shared/ui/MapPin";
import { dateTime, decimal, rupiah } from "../shared/format";
import { useSession } from "../shared/session";
import { errorText, t } from "../shared/text/id";
import { Score, Section, mapsLink, useAction } from "./common";

const criterionLabel: Record<string, string> = {
  INCOME_RATIO: "Penghasilan orang tua", DEPENDENTS: "Anak yang sekolah", EMPLOYMENT: "Pekerjaan", HOUSING: "Rumah",
  SOCIAL_AID: "Punya KIP, PKH atau KKS", PARENT_STATUS: "Orang tua lengkap", AREA_NEED: "Kebutuhan wilayah", DISTANCE: "Jarak ke sekolah",
};

export function Case() {
  const { id = "" } = useParams();
  const { me, can } = useSession();
  const zone = me?.school.time_zone ?? "Asia/Jakarta";
  const path = { params: { path: { id } } };
  const app = $api.useQuery("get", "/applications/{id}", path);
  const score = $api.useQuery("get", "/applications/{id}/score", path, { retry: false });
  const identity = $api.useQuery("get", "/applications/{id}/identity", path);
  const album = $api.useQuery("get", "/applications/{id}/documents", path);
  const location = $api.useQuery("get", "/applications/{id}/location", path);
  const survey = $api.useQuery("get", "/applications/{id}/survey", path);
  const history = $api.useQuery("get", "/applications/{id}/history", path);
  const requests = $api.useQuery("get", "/approval-requests", { params: { query: { application: id } } });
  if (app.isLoading) return <Spinner />;
  if (!app.data) return <p className="mt-1 text-sm font-bold">{errorText("not_found")}</p>;
  const a = app.data;
  const members = a.household ?? [];
  const name = members.find((m) => m.relation === "APPLICANT")?.full_name ?? "";
  const docs = album.data?.documents ?? [];
  const hints = album.data?.hints ?? [];
  const home = location.data?.homes?.find((h) => h.source === "FAMILY");
  const visited = location.data?.homes?.find((h) => h.source === "SURVEYOR");
  const open = list(requests.data).filter((r) => r.status === "OPEN");
  const parentsIncome = members.filter((m) => ["FATHER", "MOTHER", "GUARDIAN"].includes(m.relation)).reduce((s, m) => s + m.monthly_income, 0);

  return (
    <>
      <p><Link to="/antrean">‹ {t.office.queue}</Link></p>
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="flex-1">{name} <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-tint text-brand">{t.staffStatus[a.status]}</span>{a.round > 1 && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-warn-bg text-warn">putaran {a.round}</span>}</h1>
      </div>
      {open.map((r) => (
        <div key={r.id} className="bg-tint rounded-card px-3 py-2.5 text-base">
          Menunggu persetujuan: <strong>{r.action}</strong>{r.proposal !== "CHANGE" ? ` (${r.proposal === "APPROVED" ? "diterima" : "tidak diterima"})` : ""} dari {r.requested_by_name}. Alasan: {r.reason}
        </div>
      ))}
      <div className="grid grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)] gap-6 items-start max-[960px]:grid-cols-1">
        <div className="flex flex-col gap-4">
          <Section title="1. Foto rumah">
            <div className="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3">
              {docs.filter((d) => !d.removed_at && !d.replaced_by).map((d) => {
                const h = hints.find((x) => x.document_id === d.id);
                return (
                  <div key={d.id} className="border-2 border-line rounded-card p-1.5 flex flex-col gap-1.5 [&_input]:min-h-11 [&_input]:text-sm [&_input]:font-normal">
                    <SecureFile id={d.id} preview mime={d.mime_type} alt={d.caption ?? d.type} />
                    <small><strong>{d.caption ?? d.type}</strong> · {d.review_status}</small>
                    {h?.metres_from_home != null && <small>Diambil {Math.round(h.metres_from_home)} m dari titik rumah</small>}
                    {h?.not_taken_in_app && <small className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-warn-bg text-warn">bukan dari kamera aplikasi</small>}
                    {h?.file_used_elsewhere && <small className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-warn-bg text-warn">file dipakai di pengajuan lain</small>}
                    <DocReview id={id} docId={d.id} />
                  </div>
                );
              })}
            </div>
          </Section>

          <Section title="2. Letak rumah">
            {home ? (
              <>
                <p>{home.address}{home.village_name ? `, ${home.village_name}` : ""}</p>
                {home.lat != null && home.lon != null && (
                  <>
                    <MapPin value={{ lat: home.lat, lon: home.lon }} readOnly satellite />
                    <p><a href={mapsLink(home.lat, home.lon)} target="_blank" rel="noreferrer">Buka di Google Maps</a> <span className="text-muted-foreground">(hanya koordinat yang dikirim)</span></p>
                  </>
                )}
                <p>
                  Jarak ke sekolah: <strong>{decimal(location.data?.check?.km_to_school, 1)} km</strong>
                  {location.data?.check?.weak_gps && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-warn-bg text-warn">GPS kurang tepat</span>}
                  {location.data?.check?.outside_village && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-warn-bg text-warn">di luar batas desa</span>}
                  {visited && location.data?.check?.pin_gap_m != null && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-tint text-brand">selisih dengan kunjungan {Math.round(location.data.check.pin_gap_m)} m</span>}
                </p>
                {(location.data?.readings ?? []).some((r) => r.permission !== "GRANTED") && <p className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-warn-bg text-warn">Keluarga menolak atau tidak bisa memberi posisi HP.</p>}
                {can("CASE_CHECK") && <RouteKm id={id} />}
              </>
            ) : <p className="text-muted-foreground">Belum ada.</p>}
          </Section>

          <Section title="3. Siapa pemohonnya">
            <Identity id={id} appNik={a.nik_last4 ?? null} identity={identity.data} canOpen={can("NIK_OPEN")} />
          </Section>

          <Section title="Keluarga">
            <div className="overflow-x-auto"><table>
              <thead><tr><th>Nama</th><th>Hubungan</th><th>Pekerjaan</th><th>Penghasilan</th><th>Sekolah</th></tr></thead>
              <tbody>
                {members.map((m, i) => (
                  <tr key={i}><td>{m.full_name}</td><td>{t.relation[m.relation]}</td><td>{t.employment[m.employment]}</td><td>{rupiah(m.monthly_income)}</td><td>{m.in_education ? "Ya" : ""}</td></tr>
                ))}
              </tbody>
            </table></div>
            <p>Penghasilan orang tua: <strong>{rupiah(parentsIncome)}</strong> · {members.length} orang · Rumah: {a.housing ? t.housing[a.housing] : "—"} · Orang tua: {a.parent_status ? t.parentStatus[a.parent_status] : "—"} · KIP/PKH/KKS: {a.has_social_aid ? "Ya" : "Tidak"} · SKTM: {docs.some((d) => d.type === "SKTM" && !d.removed_at) ? "Ada" : "Tidak ada, dan tidak wajib"}</p>
            {a.consent && <p className="text-muted-foreground">Persetujuan oleh {a.consent.guardian_name} ({a.consent.relation}), teks {a.consent.text_version}{a.consent.allows_training ? ", foto boleh disimpan lebih lama" : ""}.</p>}
          </Section>

          <Section title="Riwayat">
            <ul className="list-none m-0 p-0 flex flex-col gap-2.5">
              {list(history.data).map((e, i) => (
                <li key={i} className="text-muted-foreground">
                  {dateTime(e.occurred_at, zone)} · {e.action}{e.to_status ? ` → ${t.staffStatus[e.to_status] ?? e.to_status}` : ""}{e.actor_name ? ` · ${e.actor_name}` : ""}{e.reason ? ` · ${e.reason}` : ""}
                </li>
              ))}
            </ul>
          </Section>
        </div>

        <div className="flex flex-col gap-4">
          <Section title="Skor">
            {score.data ? <ScorePanel id={id} panel={score.data} canOverride={can("SCORE_OVERRIDE")} /> : <p className="text-muted-foreground">Belum dihitung.</p>}
          </Section>
          {survey.data?.visit && <VisitResult visit={survey.data.visit} />}
          <Actions id={id} status={a.status} />
        </div>
      </div>
    </>
  );
}

function DocReview({ id, docId }: { id: string; docId: string }) {
  const act = useAction();
  const add = $api.useMutation("post", "/applications/{id}/checks");
  const [note, setNote] = useState("");
  const [asking, setAsking] = useState(false);
  const send = (result: string, n: string) => act.run(() => add.mutateAsync({ params: { path: { id } }, body: { check_code: "DOC_REVIEW", document_id: docId, result, note: n } }));
  return (
    <div>
      <div className="flex flex-wrap items-center gap-3">
        <button className="min-h-chip px-3 rounded-full border-2 text-sm font-normal cursor-pointer bg-surface border-line" onClick={() => void send("PASS", "")}>Terima</button>
        <button className="min-h-chip px-3 rounded-full border-2 text-sm font-normal cursor-pointer bg-surface border-line" onClick={() => setAsking(!asking)}>Minta ulang</button>
      </div>
      {asking && (
        <div>
          <input aria-label="Catatan" placeholder="Catatan untuk keluarga" value={note} onChange={(e) => setNote(e.target.value)} />
          <button className="min-h-chip px-3 rounded-full border-2 text-sm font-normal cursor-pointer bg-surface border-line" disabled={!note.trim()} onClick={() => void send("FAIL", note)}>Simpan</button>
        </div>
      )}
      {act.box}
    </div>
  );
}

function RouteKm({ id }: { id: string }) {
  const act = useAction();
  const put = $api.useMutation("put", "/applications/{id}/route-km");
  const [km, setKm] = useState("");
  return (
    <div className="flex flex-wrap items-center gap-3">
      <TextField id="km" label="Jarak jalan (km), bila jauh lebih panjang dari garis lurus" inputMode="decimal" value={km} onChange={(e) => setKm(e.target.value)} />
      <Button variant="secondary" disabled={!km} busy={act.busy} onClick={() => void act.run(() => put.mutateAsync({ params: { path: { id } }, body: { route_km: Number(km.replace(",", ".")) } }))}>Simpan</Button>
      {act.box}
    </div>
  );
}

function Identity({ id, identity, appNik, canOpen }: { id: string; identity: Schemas["ReviewIdentityView"] | undefined; appNik: string | null; canOpen: boolean }) {
  const act = useAction();
  const confirm = $api.useMutation("post", "/applications/{id}/identity");
  const openNik = $api.useMutation("post", "/applications/{id}/nik/open");
  const setNik = $api.useMutation("put", "/applications/{id}/staff-nik");
  const [note, setNote] = useState("");
  const [modal, setModal] = useState(false);
  const [reason, setReason] = useState("");
  const [shown, setShown] = useState<string | null>(null);
  const [nik, setNikValue] = useState("");
  if (!identity) return <Spinner />;
  const mark = (v: boolean | null | undefined, ok: string, bad: string, unknown: string) => (v == null ? <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-tint text-brand">{unknown}</span> : v ? <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-ok-bg text-ok">{ok}</span> : <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-warn-bg text-warn">{bad}</span>);
  return (
    <>
      <ul className="list-none m-0 p-0 flex flex-col gap-2.5">
        <li>NIS: <strong>{identity.student_no}</strong></li>
        <li>Nama: {mark(identity.same_name, "sama dengan daftar siswa", "berbeda dari daftar siswa", "tidak dapat dibandingkan")}</li>
        <li>NIK: {appNik ? `…${appNik}` : "tidak diisi"} {mark(identity.same_nik, "sama dengan daftar siswa", "berbeda dari daftar siswa (hanya peringatan)", appNik ? "daftar siswa tanpa NIK" : "")} {identity.nik_used_by_another_student && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-warn-bg text-warn">NIK ini juga ada pada siswa lain</span>}</li>
        <li>Kartu Keluarga: {identity.siblings > 0 ? <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-tint text-brand">{identity.siblings} saudara mendaftar dengan KK yang sama</span> : "belum ada saudara yang mendaftar"}</li>
      </ul>
      {canOpen && appNik && <Button variant="secondary" onClick={() => setModal(true)}>Lihat NIK lengkap</Button>}
      {!appNik && canOpen && (
        <div className="flex flex-wrap items-center gap-3">
          <TextField id="staffnik" label="Tambah NIK dari kartu keluarga" inputMode="numeric" value={nik} onChange={(e) => setNikValue(e.target.value.replace(/\D/g, "").slice(0, 16))} />
          <Button variant="secondary" disabled={nik.length !== 16} onClick={() => void act.run(() => setNik.mutateAsync({ params: { path: { id } }, body: { nik, reason: "NIK ditambahkan dari kartu keluarga yang ditunjukkan keluarga" } }))}>Simpan NIK</Button>
        </div>
      )}
      {identity.confirmed ? <p className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-ok-bg text-ok">Identitas sudah dikonfirmasi</p> : (
        <>
          <TextField id="idnote" label="Catatan pemeriksaan" value={note} onChange={(e) => setNote(e.target.value)} />
          <div className="flex flex-wrap items-center gap-3">
            <Button busy={act.busy} onClick={() => void act.run(() => confirm.mutateAsync({ params: { path: { id } }, body: { result: "PASS", note } }))}>Identitas cocok</Button>
            <Button variant="secondary" disabled={!note.trim()} onClick={() => void act.run(() => confirm.mutateAsync({ params: { path: { id } }, body: { result: "FLAG", note } }))}>Ragu</Button>
            <Button variant="danger" disabled={!note.trim()} onClick={() => void act.run(() => confirm.mutateAsync({ params: { path: { id } }, body: { result: "FAIL", note } }))}>Tidak cocok</Button>
          </div>
        </>
      )}
      {act.box}
      <Modal open={modal} title="Lihat NIK lengkap" onClose={() => { setModal(false); setShown(null); setReason(""); }}>
        {shown ? <p style={{ fontSize: 24, letterSpacing: 1 }}><strong>{shown}</strong></p> : (
          <>
            <p>Alasan membuka NIK akan dicatat di riwayat.</p>
            <TextField id="reason" label="Alasan" value={reason} onChange={(e) => setReason(e.target.value)} />
            <Button disabled={reason.trim().length < 10} busy={act.busy} onClick={async () => { const out = await act.run(() => openNik.mutateAsync({ params: { path: { id } }, body: { reason } })); if (out) setShown(out.nik); }}>Buka</Button>
          </>
        )}
        {act.box}
        <Button variant="secondary" onClick={() => { setModal(false); setShown(null); setReason(""); }}>Tutup</Button>
      </Modal>
    </>
  );
}

function ScorePanel({ id, panel, canOverride }: { id: string; panel: Schemas["ScoringPanel"]; canOverride: boolean }) {
  const act = useAction();
  const add = $api.useMutation("post", "/applications/{id}/overrides");
  const revoke = $api.useMutation("post", "/overrides/{id}/revoke");
  const [criterion, setCriterion] = useState("");
  const [points, setPoints] = useState("0");
  const [total, setTotal] = useState("");
  const [reason, setReason] = useState("");
  const a = panel.assessment;
  return (
    <>
      <p style={{ fontSize: 22 }}>
        <Score value={a.final_score} />
        {a.is_overridden && <span className="text-muted-foreground"> (dihitung {decimal(a.system_score)})</span>}
      </p>
      <p>Saran sistem: <strong>{t.recommendation[a.final_recommendation]}</strong>. <span className="text-muted-foreground">Anda yang memutuskan. Batas kunjungan {decimal(panel.survey_threshold, 0)}, batas baca {decimal(panel.review_threshold, 0)}, rumus versi {panel.formula_version}.</span></p>
      <div className="overflow-x-auto"><table>
        <thead><tr><th>Bagian</th><th>Nilai</th><th>Poin</th><th>Skor</th></tr></thead>
        <tbody>
          {(panel.scores ?? []).map((s) => (
            <tr key={s.criterion_id}>
              <td>{criterionLabel[s.code] ?? s.code}</td>
              <td>{s.raw_value}</td>
              <td>{s.override_points != null ? <strong>{s.override_points} (disesuaikan, semula {s.points})</strong> : s.points}</td>
              <td>{decimal(s.weighted_score)} / {decimal(s.weight, 0)}</td>
            </tr>
          ))}
        </tbody>
      </table></div>
      <p className="text-muted-foreground">Jarak {decimal(panel.km_to_school, 1)} km dan kebutuhan wilayah {panel.area_need == null ? "—" : decimal(panel.area_need)} hanya petunjuk; belum diberi bobot.</p>
      {(panel.overrides ?? []).map((o) => (
        <p key={o.id} className="bg-tint rounded-card px-3 py-2.5 text-base">
          Penyesuaian {o.criterion ? criterionLabel[o.criterion] : "skor total"}: {o.criterion ? `${o.new_points} poin` : decimal(o.new_total)} · {o.reason} · {o.made_by_name} · {o.revoked_at ? "dicabut" : o.approved_at ? "disetujui" : "menunggu persetujuan"}
          {!o.revoked_at && canOverride && <> <button className="min-h-chip px-3 rounded-full border-2 text-sm font-normal cursor-pointer bg-surface border-line" onClick={() => void act.run(() => revoke.mutateAsync({ params: { path: { id: o.id } } }))}>Cabut</button></>}
        </p>
      ))}
      {canOverride && (
        <details>
          <summary>{t.office.open} penyesuaian skor</summary>
          <Field label="Bagian yang disesuaikan" htmlFor="crit">
            <select id="crit" value={criterion} onChange={(e) => setCriterion(e.target.value)}>
              <option value="">Skor total</option>
              {(panel.scores ?? []).map((s) => <option key={s.code} value={s.code}>{criterionLabel[s.code] ?? s.code}</option>)}
            </select>
          </Field>
          {criterion ? <TextField id="pts" label="Poin baru (0 sampai 4)" type="number" value={points} onChange={(e) => setPoints(e.target.value)} /> : <TextField id="tot" label="Skor total baru (0 sampai 100)" value={total} onChange={(e) => setTotal(e.target.value)} />}
          <Field label="Alasan (minimal 10 huruf)" htmlFor="why"><textarea id="why" value={reason} onChange={(e) => setReason(e.target.value)} /></Field>
          <Button busy={act.busy} disabled={reason.trim().length < 10} onClick={() => void act.run(() => add.mutateAsync({ params: { path: { id } }, body: criterion ? { criterion, new_points: Number(points), new_total: null, reason } : { criterion: null, new_points: null, new_total: Number(total.replace(",", ".")), reason } }))}>Usulkan penyesuaian</Button>
        </details>
      )}
      {act.box}
    </>
  );
}

function VisitResult({ visit }: { visit: Schemas["SurveyVisitRow"] }) {
  return (
    <Section title="Kunjungan rumah">
      <p>Petugas: {visit.surveyor_name} · {visit.visited_at ? "sudah dikunjungi" : `dijadwalkan ${visit.scheduled_for?.slice(0, 10)}`} {visit.selected_by === "RANDOM_CHECK" && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-tint text-brand">pemeriksaan acak</span>}</p>
      {visit.visited_at && (
        <>
          <p>Data keluarga sesuai: <strong>{visit.data_matches ? "Ya" : "Tidak"}</strong> · Hasil: <strong>{visit.recommendation === "ELIGIBLE" ? "Layak" : "Tidak layak"}</strong> · Diisi lewat {visit.filled_in === "EXCEL" ? "Excel" : "situs"}</p>
          {visit.findings && <p>{visit.findings}</p>}
          <div className="overflow-x-auto"><table><tbody>{Object.entries((visit.answers ?? {}) as Record<string, unknown>).map(([k, v]) => <tr key={k}><td>{k}</td><td>{String(v)}</td></tr>)}</tbody></table></div>
        </>
      )}
    </Section>
  );
}

function Actions({ id, status }: { id: string; status: string }) {
  const act = useAction();
  const staff = $api.useQuery("get", "/users", { params: { query: { staff: "true" } } });
  const recommend = $api.useMutation("post", "/applications/{id}/recommendation");
  const revision = $api.useMutation("post", "/applications/{id}/request-revision");
  const assign = $api.useMutation("post", "/applications/{id}/survey");
  const propose = $api.useMutation("post", "/applications/{id}/proposal");
  const reopen = $api.useMutation("post", "/applications/{id}/reopen");
  const [choice, setChoice] = useState<"SURVEY" | "PROPOSE" | "REJECT">("SURVEY");
  const [reason, setReason] = useState("");
  const [note, setNote] = useState("");
  const [surveyor, setSurveyor] = useState("");
  const [day, setDay] = useState(new Date().toISOString().slice(0, 10));
  const [result, setResult] = useState<"APPROVED" | "REJECTED">("APPROVED");
  const path = { params: { path: { id } } };
  return (
    <Section title="Apa berikutnya?">
      {status === "VERIFIED" && (
        <>
          <Choice legend="Pilihan Anda" value={choice} onChange={setChoice} options={[
            { value: "SURVEY", label: "Kunjungi rumah", hint: "Bukti sudah jelas" },
            { value: "PROPOSE", label: "Usulkan tanpa kunjungan", hint: "Hanya bila periode tidak mewajibkan kunjungan" },
            { value: "REJECT", label: "Usulkan tidak diterima", hint: "Perlu persetujuan dulu" },
          ]} />
          <Field label="Alasan (wajib bila tidak sesuai saran sistem atau menolak)" htmlFor="why"><textarea id="why" value={reason} onChange={(e) => setReason(e.target.value)} /></Field>
          <Button busy={act.busy} onClick={() => void act.run(() => recommend.mutateAsync({ ...path, body: { choice, reason } }))}>Simpan pilihan</Button>
          <hr />
          <Field label="Minta keluarga memperbaiki" htmlFor="rev"><textarea id="rev" placeholder="Tulis apa yang perlu diperbaiki, dengan kalimat yang mudah dipahami" value={note} onChange={(e) => setNote(e.target.value)} /></Field>
          <Button variant="secondary" disabled={note.trim().length < 10} busy={act.busy} onClick={() => void act.run(() => revision.mutateAsync({ ...path, body: { note, documents: [] } }))}>Minta perbaikan</Button>
        </>
      )}
      {status === "SURVEY" && (
        <>
          <Field label="Petugas yang berkunjung" htmlFor="who">
            <select id="who" value={surveyor} onChange={(e) => setSurveyor(e.target.value)}>
              <option value="">—</option>
              {list(staff.data).filter((u) => u.is_active).map((u) => <option key={u.id} value={u.id}>{u.full_name}</option>)}
            </select>
          </Field>
          <TextField id="day" type="date" label="Tanggal kunjungan" value={day} onChange={(e) => setDay(e.target.value)} />
          <Button busy={act.busy} disabled={!surveyor} onClick={() => void act.run(() => assign.mutateAsync({ ...path, body: { surveyor_id: surveyor, scheduled_for: day, id: null } }))}>Atur kunjungan</Button>
        </>
      )}
      {(status === "VERIFIED" || status === "SURVEYED") && (
        <>
          {status === "VERIFIED" && <hr />}
          <Choice legend="Usulan hasil" columns value={result} onChange={setResult} options={[{ value: "APPROVED", label: "Diterima" }, { value: "REJECTED", label: "Tidak diterima" }]} />
          <Field label="Alasan hasil (akan dilihat keluarga)" htmlFor="res"><textarea id="res" value={reason} onChange={(e) => setReason(e.target.value)} /></Field>
          <Button busy={act.busy} disabled={reason.trim().length < 5} onClick={() => void act.run(() => propose.mutateAsync({ ...path, body: { result, reason } }))}>Usulkan ke penyetuju</Button>
        </>
      )}
      {status === "REJECTED" && (
        <>
          <Field label="Alasan membuka kembali pengajuan" htmlFor="reopen"><textarea id="reopen" value={reason} onChange={(e) => setReason(e.target.value)} /></Field>
          <Button busy={act.busy} disabled={reason.trim().length < 10} onClick={() => void act.run(() => reopen.mutateAsync({ ...path, body: { reason } }))}>Buka kembali pengajuan</Button>
        </>
      )}
      {["DECIDING", "APPROVED", "WITHDRAWN", "REVISION", "SUBMITTED", "DRAFT"].includes(status) && <p className="text-muted-foreground">Tidak ada yang perlu Anda lakukan pada status ini.</p>}
      {act.box}
    </Section>
  );
}
