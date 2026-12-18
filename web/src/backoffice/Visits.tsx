import { useState } from "react";
import { btn } from "../theme/classes";
import { Link, useParams } from "react-router-dom";
import { $api, download, list, toApiError, upload } from "../shared/api/client";
import { Button, Choice, ErrorBox, Field, Spinner, TextField } from "../shared/ui/kit";
import { VisitPreview } from "../shared/excel/ExcelPreview";
import { SecureFile } from "../shared/ui/SecureFile";
import { MapPin, type Pin } from "../shared/ui/MapPin";
import { dateLong } from "../shared/format";
import { useSession } from "../shared/session";
import { answerProblem } from "../shared/rules";
import { errorText, t } from "../shared/text/id";
import { Section, useAction } from "./common";

export function Visits() {
  const { me, can } = useSession();
  const zone = me?.school.time_zone ?? "Asia/Jakarta";
  const visits = $api.useQuery("get", "/visits", { params: { query: { open: "true" } } });
  const [error, setError] = useState<unknown>(null);
  const [preview, setPreview] = useState(false);
  const random = $api.useMutation("post", "/visits/random");
  const act = useAction();
  const periods = $api.useQuery("get", "/periods");
  const items = list(visits.data);
  return (
    <>
      <h1>{t.office.visits}</h1>
      <div className="flex flex-wrap items-center gap-3">
        <Button onClick={async () => { setError(null); try { await download("/visits/form.xlsx", "formulir-kunjungan-rumah.xlsx"); } catch (e) { setError(toApiError(e)); } }}>Unduh formulir kunjungan rumah (Excel)</Button>
        <Button variant="secondary" onClick={() => setPreview(!preview)}>Pratinjau data Excel</Button>
        {can("VISIT_ASSIGN") && periods.data && (
          <Button variant="secondary" busy={act.busy} onClick={() => void act.run(() => random.mutateAsync({ body: { period_id: list(periods.data)[0].id, count: 10, surveyors: [], scheduled_for: "" } }))}>Pilih 10 keluarga acak berskor rendah</Button>
        )}
      </div>
      <ErrorBox error={error} />
      {act.box}
      {preview && <Section title="Pratinjau data Excel"><VisitPreview onDone={() => void visits.refetch()} /></Section>}
      {visits.isLoading ? <Spinner /> : items.length === 0 ? <p className="text-muted-foreground">Tidak ada kunjungan yang menunggu.</p> : (
        <div className="overflow-x-auto"><table>
          <thead><tr><th>Siswa</th><th>Alamat</th><th>Tanggal</th><th /></tr></thead>
          <tbody>
            {items.map((v) => (
              <tr key={v.id}>
                <td><strong>{v.full_name}</strong><br /><span className="text-muted-foreground">{v.class_name}</span></td>
                <td>{v.address}<br /><span className="text-muted-foreground">{v.village}</span></td>
                <td>{dateLong(v.scheduled_for, zone)} {v.selected_by === "RANDOM_CHECK" && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-tint text-brand">acak</span>}</td>
                <td><Link className={btn("primary")} to={`/kunjungan/${v.id}`}>Isi di situs</Link></td>
              </tr>
            ))}
          </tbody>
        </table></div>
      )}
    </>
  );
}

export function VisitForm() {
  const { id = "" } = useParams();
  const page = $api.useQuery("get", "/visits/{id}", { params: { path: { id } } });
  const act = useAction();
  const save = $api.useMutation("put", "/visits/{id}");
  const reading = $api.useMutation("post", "/applications/{id}/visit-readings");
  const [answers, setAnswers] = useState<Record<string, unknown>>({});
  const [matches, setMatches] = useState<boolean | null>(null);
  const [rec, setRec] = useState<"ELIGIBLE" | "NOT_ELIGIBLE" | null>(null);
  const [findings, setFindings] = useState("");
  const [day, setDay] = useState(new Date().toISOString().slice(0, 10));
  const [pin, setPin] = useState<Pin | null>(null);
  const [photoError, setPhotoError] = useState<unknown>(null);
  const [photos, setPhotos] = useState<string[]>([]);
  if (page.isLoading) return <Spinner />;
  if (!page.data) return <p className="mt-1 text-sm font-bold">{errorText("not_found")}</p>;
  const { visit, questions } = page.data;
  const qs = (questions ?? []).filter((q) => q.is_active);
  const problems = qs.map((q) => answerProblem({ code: q.code, kind: q.kind as never, options: q.options ?? [], is_required: q.is_required }, answers[q.code])).filter(Boolean);
  const ready = problems.length === 0 && matches !== null && rec && day;

  async function takePosition() {
    navigator.geolocation?.getCurrentPosition(
      async (p) => {
        const here = { lat: p.coords.latitude, lon: p.coords.longitude };
        setPin(here);
        await reading.mutateAsync({ params: { path: { id: visit.application_id } }, body: { purpose: "SURVEY", permission: "GRANTED", point: here, accuracy_m: p.coords.accuracy, raw: null } }).catch(() => undefined);
      },
      () => undefined,
      { enableHighAccuracy: true, timeout: 15000 },
    );
  }

  async function photo(file: File) {
    setPhotoError(null);
    const form = new FormData();
    form.set("id", crypto.randomUUID());
    form.set("type", "SURVEY_PHOTO");
    form.set("source", "CAMERA");
    form.set("file", file);
    try {
      const d = await upload<{ id: string }>(`/applications/${visit.application_id}/visit-photos`, form);
      setPhotos((p) => [...p, d.id]);
    } catch (e) {
      setPhotoError(e);
    }
  }

  return (
    <>
      <p><Link to="/kunjungan">‹ {t.office.visits}</Link></p>
      <h1>{visit.full_name}</h1>
      <p>{visit.address}, {visit.village}</p>
      <p className="text-muted-foreground">Ditulis keluarga: {visit.declared_people} orang, penghasilan orang tua Rp{visit.declared_parents_income.toLocaleString("id-ID")}.</p>
      {qs.map((q, i) => {
        const p = answerProblem({ code: q.code, kind: q.kind as never, options: q.options ?? [], is_required: q.is_required }, answers[q.code]);
        const set = (v: unknown) => setAnswers({ ...answers, [q.code]: v });
        return (
          <div key={q.code} className="border border-line rounded-card px-4 py-3.5 mb-4 bg-surface">
            <p className="text-muted-foreground">Pertanyaan {i + 1} dari {qs.length}</p>
            {q.kind === "YES_NO" && <Choice legend={q.label} columns value={answers[q.code] === true ? "ya" : answers[q.code] === false ? "tidak" : null} onChange={(v) => set(v === "ya")} options={[{ value: "ya", label: "Ya" }, { value: "tidak", label: "Tidak" }]} />}
            {q.kind === "CHOICE" && <Choice legend={q.label} columns value={(answers[q.code] as string) ?? null} onChange={set} options={(q.options ?? []).map((o) => ({ value: o, label: o }))} />}
            {q.kind === "NUMBER" && <TextField id={q.code} label={q.label} inputMode="numeric" value={answers[q.code] == null ? "" : String(answers[q.code])} onChange={(e) => set(e.target.value === "" ? null : Number(e.target.value.replace(/\D/g, "")))} />}
            {q.kind === "TEXT" && <TextField id={q.code} label={q.label} value={(answers[q.code] as string) ?? ""} onChange={(e) => set(e.target.value)} />}
            {p === "required" && answers[q.code] !== undefined && <p className="mt-1 text-sm font-bold">{errorText("required")}</p>}
          </div>
        );
      })}
      <Section title="Hasil kunjungan">
        <Choice legend="Data keluarga sesuai dengan yang ditemukan?" columns value={matches === null ? null : matches ? "ya" : "tidak"} onChange={(v) => setMatches(v === "ya")} options={[{ value: "ya", label: "Ya" }, { value: "tidak", label: "Tidak" }]} />
        <Choice legend="Layak dibantu?" columns value={rec} onChange={setRec} options={[{ value: "ELIGIBLE", label: "Layak" }, { value: "NOT_ELIGIBLE", label: "Tidak layak" }]} />
        <TextField id="findings" label="Temuan" value={findings} onChange={(e) => setFindings(e.target.value)} />
        <TextField id="day" type="date" label="Tanggal kunjungan" value={day} onChange={(e) => setDay(e.target.value)} />
        <Field label="Posisi petugas di rumah"><Button variant="secondary" onClick={() => void takePosition()}>Catat posisi saya</Button></Field>
        {pin && (
          <MapPin value={pin} readOnly />
        )}
        <Field label="Foto kunjungan">
          <input type="file" accept="image/jpeg,image/png,image/webp" capture="environment" onChange={(e) => e.target.files?.[0] && void photo(e.target.files[0])} />
        </Field>
        <ErrorBox error={photoError} />
        <div className="grid grid-cols-[repeat(auto-fill,minmax(150px,1fr))] gap-3">{photos.map((p) => <div key={p} className="border-2 border-line rounded-card p-1.5 flex flex-col gap-1.5 [&_input]:min-h-11 [&_input]:text-sm [&_input]:font-normal"><SecureFile id={p} preview alt="Foto kunjungan" /></div>)}</div>
      </Section>
      {act.ok && <p className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-ok-bg text-ok">Kunjungan tersimpan.</p>}
      {act.box}
      <Button busy={act.busy} disabled={!ready} onClick={() => void act.run(() => save.mutateAsync({ params: { path: { id } }, body: { answers: answers as never, data_matches: matches, findings, recommendation: rec!, visited_at: new Date(`${day}T12:00:00`).toISOString() } }))}>Simpan kunjungan</Button>
    </>
  );
}
