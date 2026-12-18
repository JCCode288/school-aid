import { useState } from "react";
import { chipFilled } from "../theme/classes";
import { NavLink, Navigate, Route, Routes } from "react-router-dom";
import { $api, list, type Schemas } from "../shared/api/client";
import { Button, Check, Field, Spinner, TextField } from "../shared/ui/kit";
import { StudentImport } from "../shared/excel/ExcelPreview";
import { dateLong, rupiah } from "../shared/format";
import { useSession } from "../shared/session";
import { Section, useAction } from "./common";
import { presets, scales, useTheme, type PresetId } from "../theme/themeStore";

const tabs = [
  ["pengguna", "Pengguna", "ACCESS_MANAGE"], ["siswa", "Daftar siswa", "STUDENT_LIST"], ["periode", "Periode bantuan", "PERIOD_MANAGE"],
  ["bukti", "Jenis bukti", "SETTINGS_MANAGE"], ["pertanyaan", "Pertanyaan kunjungan", "SETTINGS_MANAGE"], ["penyetuju", "Penyetuju", "WORKFLOW_MANAGE"],
  ["rumus", "Rumus skor", "FORMULA_PROPOSE"], ["persetujuan", "Teks persetujuan", "SETTINGS_MANAGE"], ["tampilan", "Tampilan", ""],
] as const;

export function Settings() {
  const { can } = useSession();
  const shown = tabs.filter(([, , r]) => !r || can(r));
  return (
    <>
      <h1>Pengaturan</h1>
      <div className="flex flex-wrap gap-2 my-3">
        {shown.map(([to, label]) => (
          <NavLink key={to} to={`/pengaturan/${to}`} style={{ textDecoration: "none" }}>
            {({ isActive }) => <button className={chipFilled(isActive)} type="button">{label}</button>}
          </NavLink>
        ))}
      </div>
      <Routes>
        <Route path="pengguna" element={<Users />} />
        <Route path="siswa" element={<Students />} />
        <Route path="periode" element={<Periods />} />
        <Route path="bukti" element={<EvidenceKinds />} />
        <Route path="pertanyaan" element={<Questions />} />
        <Route path="penyetuju" element={<Workflows />} />
        <Route path="rumus" element={<Formulas />} />
        <Route path="persetujuan" element={<ConsentTexts />} />
        <Route path="tampilan" element={<Appearance />} />
        <Route path="*" element={<Navigate to={shown[0] ? shown[0][0] : "pengguna"} replace />} />
      </Routes>
    </>
  );
}

function Users() {
  const users = $api.useQuery("get", "/users", { params: { query: { staff: "true" } } });
  const roles = $api.useQuery("get", "/roles");
  const add = $api.useMutation("post", "/users");
  const patch = $api.useMutation("patch", "/users/{id}");
  const code = $api.useMutation("post", "/users/{id}/first-code");
  const act = useAction();
  const [form, setForm] = useState({ login: "", full_name: "", role: "ASSESSOR" });
  const [issued, setIssued] = useState<Schemas["IdentityIssuedCode"] | null>(null);
  const staffRoles = list(roles.data).filter((r) => r.kind === "STAFF");
  return (
    <>
      <Section title="Tambah petugas">
        <div className="flex flex-wrap items-center gap-3">
          <TextField id="login" label="Nama pengguna" value={form.login} onChange={(e) => setForm({ ...form, login: e.target.value })} />
          <TextField id="fn" label="Nama lengkap" value={form.full_name} onChange={(e) => setForm({ ...form, full_name: e.target.value })} />
          <Field label="Peran" htmlFor="role">
            <select id="role" value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value })}>
              {staffRoles.map((r) => <option key={r.code} value={r.code}>{r.label}</option>)}
            </select>
          </Field>
          <Button busy={act.busy} disabled={!form.login || !form.full_name} onClick={async () => { const out = await act.run(() => add.mutateAsync({ body: form })); if (out) { setIssued(out); setForm({ login: "", full_name: "", role: "ASSESSOR" }); } }}>Tambah</Button>
        </div>
        {issued && <p className="bg-tint rounded-card px-3 py-2.5 text-base">Kode masuk pertama untuk orang ini: <strong style={{ fontSize: 22 }}>{issued.code}</strong>. Hanya ditampilkan sekali, berlaku sampai {dateLong(issued.expires_at)}. Berikan langsung kepada orangnya.</p>}
        {act.box}
      </Section>
      <Section title="Petugas">
        {users.isLoading ? <Spinner /> : (
          <table>
            <thead><tr><th>Nama</th><th>Pengguna</th><th>Peran</th><th>Dua langkah</th><th /></tr></thead>
            <tbody>
              {list(users.data).map((u) => (
                <tr key={u.id}>
                  <td>{u.full_name} {!u.is_active && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-warn-bg text-warn">nonaktif</span>}</td>
                  <td>{u.login}</td><td>{(u.roles ?? []).join(", ")}</td><td>{u.second_factor ? "Aktif" : "Belum"}</td>
                  <td className="flex flex-wrap items-center gap-3">
                    <Button variant="secondary" onClick={async () => { const out = await act.run(() => code.mutateAsync({ params: { path: { id: u.id } } })); if (out) setIssued(out); }}>Kode masuk baru</Button>
                    <Button variant="secondary" onClick={() => void act.run(() => patch.mutateAsync({ params: { path: { id: u.id } }, body: { is_active: !u.is_active, full_name: null } }))}>{u.is_active ? "Nonaktifkan" : "Aktifkan"}</Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Section>
    </>
  );
}

function Students() {
  const students = $api.useQuery("get", "/students");
  const code = $api.useMutation("post", "/users/{id}/first-code");
  const act = useAction();
  const [issued, setIssued] = useState<{ name: string; code: string; until: string } | null>(null);
  const [q, setQ] = useState("");
  const items = list(students.data).filter((s) => !q || s.full_name.toLowerCase().includes(q.toLowerCase()) || s.student_no.includes(q));
  return (
    <>
      <Section title="Muat daftar siswa dari Excel">
        <p className="text-muted-foreground">Kolom: NIS, Nama lengkap, Tanggal lahir, Kelas, NIK (boleh kosong). File dibaca di peramban dan diperiksa dulu; hanya data yang sudah benar yang dikirim.</p>
        <StudentImport onDone={() => void students.refetch()} />
      </Section>
      <Section title={`Siswa (${list(students.data).length})`}>
        <input aria-label="Cari siswa" placeholder="Cari nama atau NIS" value={q} onChange={(e) => setQ(e.target.value)} />
        {issued && <p className="bg-tint rounded-card px-3 py-2.5 text-base">Kode masuk pertama untuk {issued.name}: <strong style={{ fontSize: 22 }}>{issued.code}</strong> (sekali tampil, sampai {issued.until}). Berikan langsung kepada orang tua atau siswa.</p>}
        {act.box}
        <table>
          <thead><tr><th>NIS</th><th>Nama</th><th>Kelas</th><th>NIK</th><th>Kata sandi</th><th /></tr></thead>
          <tbody>
            {items.slice(0, 200).map((s) => (
              <tr key={s.id}>
                <td>{s.student_no}</td><td>{s.full_name}</td><td>{s.class_name}</td><td>{s.nik_last4 ? `…${s.nik_last4}` : "—"}</td><td>{s.has_login ? "Sudah dibuat" : "Belum"}</td>
                <td>{s.user_id && <Button variant="secondary" onClick={async () => { const out = await act.run(() => code.mutateAsync({ params: { path: { id: s.user_id! } } })); if (out) setIssued({ name: s.full_name, code: out.code, until: dateLong(out.expires_at) }); }}>Kode masuk</Button>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Section>
    </>
  );
}

function Periods() {
  const periods = $api.useQuery("get", "/periods");
  const kinds = $api.useQuery("get", "/evidence-types");
  const add = $api.useMutation("post", "/periods");
  const patch = $api.useMutation("patch", "/periods/{id}");
  const act = useAction();
  const day = (d: Date) => d.toISOString().slice(0, 10);
  const [f, setF] = useState({ name: "", opens: day(new Date()), closes: day(new Date(Date.now() + 30 * 86_400_000)), quota: "100", rule: "REQUIRED", required: ["HOUSE_OUTSIDE", "HOUSE_INSIDE"] });
  const body = (p: typeof f) => ({ name: p.name, opens_at: new Date(`${p.opens}T00:00:00`).toISOString(), closes_at: new Date(`${p.closes}T23:59:00`).toISOString(), quota: Number(p.quota), survey_rule: p.rule, required_evidence: p.required, rubric_id: "00000000-0000-0000-0000-000000000000" });
  return (
    <>
      <Section title="Buka periode baru">
        <div className="flex flex-wrap items-center gap-3">
          <TextField id="pn" label="Nama periode" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
          <TextField id="po" type="date" label="Dibuka" value={f.opens} onChange={(e) => setF({ ...f, opens: e.target.value })} />
          <TextField id="pc" type="date" label="Ditutup" value={f.closes} onChange={(e) => setF({ ...f, closes: e.target.value })} />
          <TextField id="pq" label="Kuota" inputMode="numeric" value={f.quota} onChange={(e) => setF({ ...f, quota: e.target.value.replace(/\D/g, "") })} />
          <Field label="Kunjungan rumah" htmlFor="pr">
            <select id="pr" value={f.rule} onChange={(e) => setF({ ...f, rule: e.target.value })}>
              <option value="REQUIRED">Wajib sebelum usulan</option><option value="OPTIONAL">Boleh dilewati dengan alasan</option><option value="NONE">Tidak dipakai</option>
            </select>
          </Field>
        </div>
        <fieldset><legend>Bukti yang wajib</legend>
          {list(kinds.data).filter((k) => k.is_active && k.code !== "SURVEY_PHOTO").map((k) => (
            <Check key={k.code} checked={f.required.includes(k.code)} onChange={(on) => setF({ ...f, required: on ? [...f.required, k.code] : f.required.filter((c) => c !== k.code) })}>{k.label}</Check>
          ))}
        </fieldset>
        <Button busy={act.busy} disabled={!f.name || !f.quota} onClick={() => void act.run(() => add.mutateAsync({ body: body(f) }))}>Buka periode</Button>
        {act.box}
      </Section>
      <Section title="Periode">
        <table>
          <thead><tr><th>Nama</th><th>Dibuka</th><th>Ditutup</th><th>Kuota</th><th>Kunjungan</th><th>Bukti wajib</th><th /></tr></thead>
          <tbody>
            {list(periods.data).map((p) => (
              <tr key={p.id}>
                <td>{p.name}</td><td>{dateLong(p.opens_at)}</td><td>{dateLong(p.closes_at)}</td><td>{p.quota}</td><td>{p.survey_rule}</td><td>{(p.required_evidence ?? []).join(", ")}</td>
                <td><Button variant="secondary" onClick={() => { const q = window.prompt("Kuota baru", String(p.quota)); if (q) void act.run(() => patch.mutateAsync({ params: { path: { id: p.id } }, body: { name: p.name, opens_at: p.opens_at, closes_at: p.closes_at, quota: Number(q), survey_rule: p.survey_rule, required_evidence: p.required_evidence, rubric_id: p.rubric_id } })); }}>Ubah kuota</Button></td>
              </tr>
            ))}
          </tbody>
        </table>
      </Section>
    </>
  );
}

function EvidenceKinds() {
  const kinds = $api.useQuery("get", "/evidence-types");
  const add = $api.useMutation("post", "/evidence-types");
  const patch = $api.useMutation("patch", "/evidence-types/{code}");
  const act = useAction();
  const blank = { code: "", label: "", instructions: "", accepts: "PHOTO", min_files: 1, max_files: 2, counts_toward: null as string | null, caption_rule: "OPTIONAL", quick_captions: [] as string[], record_position: true, sort_no: 20, is_active: true, required: false };
  const [f, setF] = useState(blank);
  const [quick, setQuick] = useState("");
  return (
    <>
      <Section title="Tambah jenis bukti">
        <p className="text-muted-foreground">Jenis bukti baru langsung muncul di formulir keluarga, tanpa versi aplikasi baru.</p>
        <div className="flex flex-wrap items-center gap-3">
          <TextField id="kc" label="Kode (huruf besar)" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, "") })} />
          <TextField id="kl" label="Nama untuk keluarga" value={f.label} onChange={(e) => setF({ ...f, label: e.target.value })} />
          <TextField id="km" label="Jumlah paling banyak" type="number" value={f.max_files} onChange={(e) => setF({ ...f, max_files: Number(e.target.value) })} />
          <Field label="Jenis berkas" htmlFor="ka"><select id="ka" value={f.accepts} onChange={(e) => setF({ ...f, accepts: e.target.value })}><option value="PHOTO">Foto</option><option value="FILE">PDF</option><option value="BOTH">Foto atau PDF</option></select></Field>
          <Field label="Keterangan foto" htmlFor="kr"><select id="kr" value={f.caption_rule} onChange={(e) => setF({ ...f, caption_rule: e.target.value })}><option value="OFF">Tidak dipakai</option><option value="OPTIONAL">Boleh</option><option value="REQUIRED">Wajib</option></select></Field>
        </div>
        <TextField id="kq" label="Keterangan cepat, dipisah koma" value={quick} onChange={(e) => setQuick(e.target.value)} />
        <TextField id="ki" label="Petunjuk untuk keluarga" value={f.instructions} onChange={(e) => setF({ ...f, instructions: e.target.value })} />
        <Check checked={f.record_position} onChange={(v) => setF({ ...f, record_position: v })}>Catat posisi HP saat foto diambil</Check>
        <Button busy={act.busy} disabled={f.code.length < 2 || !f.label} onClick={() => void act.run(() => add.mutateAsync({ body: { ...f, quick_captions: quick.split(",").map((s) => s.trim()).filter(Boolean) } }))}>Tambah</Button>
        {act.box}
      </Section>
      <Section title="Jenis bukti">
        <table>
          <thead><tr><th>Kode</th><th>Nama</th><th>Jumlah</th><th>Keterangan</th><th>Aktif</th></tr></thead>
          <tbody>
            {list(kinds.data).map((k) => (
              <tr key={k.code}>
                <td>{k.code}</td><td>{k.label}</td><td>{k.min_files} sampai {k.max_files}{k.counts_toward ? ` (bersama ${k.counts_toward})` : ""}</td><td>{k.caption_rule}</td>
                <td><Check checked={k.is_active} onChange={(v) => void act.run(() => patch.mutateAsync({ params: { path: { code: k.code } }, body: { ...k, quick_captions: k.quick_captions ?? [], is_active: v } }))}>{k.is_active ? "Ya" : "Tidak"}</Check></td>
              </tr>
            ))}
          </tbody>
        </table>
      </Section>
    </>
  );
}

function Questions() {
  const qs = $api.useQuery("get", "/survey-questions", { params: { query: { all: "true" } } });
  const add = $api.useMutation("post", "/survey-questions");
  const patch = $api.useMutation("patch", "/survey-questions/{code}");
  const act = useAction();
  const [f, setF] = useState({ code: "", label: "", kind: "TEXT", options: "", is_required: false });
  return (
    <>
      <Section title="Tambah pertanyaan">
        <p className="text-muted-foreground">Formulir di situs dan file Excel kunjungan sama-sama mengikuti daftar ini.</p>
        <div className="flex flex-wrap items-center gap-3">
          <TextField id="qc" label="Kode" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value.toUpperCase().replace(/[^A-Z0-9_]/g, "") })} />
          <TextField id="ql" label="Pertanyaan" value={f.label} onChange={(e) => setF({ ...f, label: e.target.value })} />
          <Field label="Jenis jawaban" htmlFor="qk"><select id="qk" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}><option value="TEXT">Teks</option><option value="NUMBER">Angka</option><option value="YES_NO">Ya atau Tidak</option><option value="CHOICE">Pilihan</option></select></Field>
          {f.kind === "CHOICE" && <TextField id="qo" label="Pilihan, dipisah koma" value={f.options} onChange={(e) => setF({ ...f, options: e.target.value })} />}
        </div>
        <Check checked={f.is_required} onChange={(v) => setF({ ...f, is_required: v })}>Wajib dijawab</Check>
        <Button busy={act.busy} disabled={f.code.length < 2 || !f.label} onClick={() => void act.run(() => add.mutateAsync({ body: { code: f.code, label: f.label, kind: f.kind, options: f.kind === "CHOICE" ? f.options.split(",").map((s) => s.trim()).filter(Boolean) : [], is_required: f.is_required, is_active: true, sort_no: (list(qs.data).length + 1) * 10 } }))}>Tambah</Button>
        {act.box}
      </Section>
      <Section title="Pertanyaan">
        <table>
          <thead><tr><th>Kode</th><th>Pertanyaan</th><th>Jenis</th><th>Pilihan</th><th>Aktif</th></tr></thead>
          <tbody>
            {list(qs.data).map((q) => (
              <tr key={q.code}>
                <td>{q.code}</td><td>{q.label}{q.is_required && " *"}</td><td>{q.kind}</td><td>{(q.options ?? []).join(", ")}</td>
                <td><Check checked={q.is_active} onChange={(v) => void act.run(() => patch.mutateAsync({ params: { path: { code: q.code } }, body: { ...q, options: q.options ?? [], is_active: v } }))}>{q.is_active ? "Ya" : "Tidak"}</Check></td>
              </tr>
            ))}
          </tbody>
        </table>
      </Section>
    </>
  );
}

const actionLabel: Record<string, string> = { DECISION: "Keputusan", SCORE_OVERRIDE: "Penyesuaian skor", FORMULA: "Rumus baru", REOPEN: "Buka kembali pengajuan" };

function Workflows() {
  const wf = $api.useQuery("get", "/workflows");
  const staff = $api.useQuery("get", "/users", { params: { query: { staff: "true" } } });
  const put = $api.useMutation("put", "/workflows/{action}");
  const act = useAction();
  const [edit, setEdit] = useState<Record<string, { ids: string[]; own: boolean }>>({});
  const people = list(staff.data).filter((u) => u.is_active);
  return (
    <Section title="Siapa yang menyetujui apa">
      <p className="text-muted-foreground">Setiap perubahan membuat versi alur baru. Bila hanya ada satu petugas, penyetuju harus boleh menyetujui usulannya sendiri, dan pemeriksaan kedua hilang.</p>
      {list(wf.data).map((w) => {
        const cur = edit[w.action] ?? { ids: (w.approvers ?? []).map((a) => a.id), own: w.allow_own };
        return (
          <div key={w.id} className="border border-line rounded-card px-4 py-3.5 mb-4 bg-surface">
            <h3>{actionLabel[w.action] ?? w.action} <span className="text-muted-foreground">versi {w.version}</span></h3>
            {people.map((u) => (
              <Check key={u.id} checked={cur.ids.includes(u.id)} onChange={(on) => setEdit({ ...edit, [w.action]: { ...cur, ids: on ? [...cur.ids, u.id] : cur.ids.filter((x) => x !== u.id) } })}>{u.full_name}</Check>
            ))}
            <Check checked={cur.own} onChange={(v) => setEdit({ ...edit, [w.action]: { ...cur, own: v } })}>Penyetuju boleh menyetujui usulannya sendiri</Check>
            {people.length <= 1 && <p className="mt-1 text-sm font-bold">Hanya ada satu petugas aktif: centang kotak di atas.</p>}
            <Button busy={act.busy} disabled={!edit[w.action] || cur.ids.length === 0} onClick={() => void act.run(() => put.mutateAsync({ params: { path: { action: w.action } }, body: { approvers: cur.ids, allow_own: cur.own } }))}>Simpan versi baru</Button>
          </div>
        );
      })}
      {act.box}
    </Section>
  );
}

function Formulas() {
  const formulas = $api.useQuery("get", "/rubrics");
  const add = $api.useMutation("post", "/rubrics");
  const act = useAction();
  const [error, setError] = useState<string | null>(null);
  return (
    <>
      <Section title="Usulkan rumus baru">
        <p className="text-muted-foreground">Pilih file JSON rumus (bobot, pita nilai, garis kemiskinan, batas). Rumus baru berlaku setelah disetujui penyetuju rumus.</p>
        <input type="file" accept="application/json,.json" onChange={async (e) => {
          setError(null);
          const file = e.target.files?.[0];
          if (!file) return;
          try {
            const body = JSON.parse(await file.text());
            delete body.id;
            await act.run(() => add.mutateAsync({ body }));
          } catch {
            setError("File tidak dapat dibaca sebagai rumus.");
          }
        }} />
        {error && <p className="mt-1 text-sm font-bold">{error}</p>}
        {act.box}
      </Section>
      <Section title="Rumus">
        {list(formulas.data).map((f) => (
          <div key={f.id} className="border border-line rounded-card px-4 py-3.5 mb-4 bg-surface">
            <strong>{f.name} versi {f.version}</strong> <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-tint text-brand">{f.status}</span>
            <p>Garis kemiskinan {rupiah(f.poverty_line)} · batas kunjungan {f.survey_threshold} · batas baca {f.review_threshold}</p>
            <p className="text-muted-foreground">{(f.criteria ?? []).map((c) => `${c.code} ${c.weight}`).join(" · ")}</p>
          </div>
        ))}
      </Section>
    </>
  );
}

function ConsentTexts() {
  const current = $api.useQuery("get", "/consent-text");
  const add = $api.useMutation("post", "/consent-texts");
  const act = useAction();
  const [f, setF] = useState({ version: "", summary: "", body: "" });
  const text = current.data?.text;
  return (
    <>
      <Section title="Teks yang berlaku">
        {text ? <><p><strong>Versi {text.version}</strong></p><div className="whitespace-pre-wrap max-h-[50dvh] overflow-auto text-sm border-2 border-line rounded-card p-3">{text.summary}</div></> : <p className="text-muted-foreground">Belum ada.</p>}
      </Section>
      <Section title="Terbitkan versi baru">
        <p className="text-muted-foreground">Keluarga yang sudah setuju tetap tercatat dengan versi yang mereka lihat.</p>
        <TextField id="cv" label="Nomor versi, misalnya 2027-02-v1" value={f.version} onChange={(e) => setF({ ...f, version: e.target.value })} />
        <Field label="Ringkasan (tampil pertama di HP)" htmlFor="cs"><textarea id="cs" value={f.summary} onChange={(e) => setF({ ...f, summary: e.target.value })} /></Field>
        <Field label="Teks lengkap" htmlFor="cb"><textarea id="cb" style={{ minHeight: 200 }} value={f.body} onChange={(e) => setF({ ...f, body: e.target.value })} /></Field>
        <Button busy={act.busy} disabled={!f.version || !f.summary || !f.body} onClick={() => void act.run(() => add.mutateAsync({ body: { ...f, published_at: new Date().toISOString() } }))}>Terbitkan</Button>
        {act.box}
      </Section>
    </>
  );
}

function Appearance() {
  const { preset, scale, setPreset, setScale } = useTheme();
  return (
    <Section title="Tampilan">
      <p className="text-muted-foreground">Berlaku di perangkat ini saja.</p>
      <h3>Warna</h3>
      <div className="flex flex-wrap gap-2 my-3">
        {(Object.keys(presets) as PresetId[]).map((id) => (
          <button key={id} type="button" className={chipFilled(preset === id)} aria-pressed={preset === id} onClick={() => setPreset(id)}>
            {presets[id].label}
          </button>
        ))}
      </div>
      <h3>Ukuran huruf</h3>
      <div className="flex flex-wrap gap-2 my-3">
        {scales.map((s) => (
          <button key={s} type="button" className={chipFilled(scale === s)} aria-pressed={scale === s} onClick={() => setScale(s)}>
            {Math.round(s * 100)}%
          </button>
        ))}
      </div>
    </Section>
  );
}