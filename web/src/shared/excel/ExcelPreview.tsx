import { useReducer, useRef, useState } from "react";
import { card } from "../../theme/classes";
import { $api, list, toApiError, type Schemas } from "../api/client";
import { Button, Check, ErrorBox } from "../ui/kit";
import { errorText } from "../text/id";
import { dateLong } from "../format";
import type { SheetData } from "./read";
import { checkStudentSheet, problemRows, type StudentCheck } from "./studentSheet";
import { issues, loadVisits, previewReducer, toPayload, type Issue, type Question, type VisitDraft } from "./visitSheet";

export function readInWorker(file: File): Promise<SheetData> {
  return file.arrayBuffer().then(
    (buffer) =>
      new Promise<SheetData>((resolve, reject) => {
        const worker = new Worker(new URL("./excel.worker.ts", import.meta.url), { type: "module" });
        worker.onmessage = (e: MessageEvent<SheetData>) => {
          resolve(e.data);
          worker.terminate();
        };
        worker.onerror = (e) => {
          reject(e);
          worker.terminate();
        };
        worker.postMessage({ buffer, name: file.name }, [buffer]);
      }),
  );
}

const fileProblemText: Record<string, string> = {
  not_xlsx: "File harus berupa .xlsx. File .xls, .xlsm dan .csv tidak diterima.",
  macro: "File memuat makro. Makro tidak dijalankan dan file ini ditolak.",
  extra_sheets: "File memuat lebih dari satu lembar. Hanya lembar pertama yang dibaca.",
  too_many_rows: "File terlalu panjang. Batasnya 2.000 baris.",
  too_big: "File terlalu besar. Batasnya 5 MB.",
  empty: "File kosong.",
  unreadable: "File tidak dapat dibaca.",
  no_code_row: "File ini bukan formulir kunjungan dari situs ini. Unduh formulir yang baru.",
  no_visit_id_column: "Kolom ID kunjungan tidak ada. Unduh formulir yang baru.",
};

function fileProblem(p: string): string {
  if (p.startsWith("unknown_column:")) return `Kolom “${p.slice(15)}” tidak dikenal dan tidak dibaca.`;
  if (p.startsWith("missing_column:")) return `Kolom “${p.slice(15)}” tidak ada.`;
  return fileProblemText[p] ?? p;
}

function FilePicker({ onFile, label }: { onFile: (f: File) => void; label: string }) {
  const ref = useRef<HTMLInputElement>(null);
  return (
    <>
      <input ref={ref} type="file" hidden accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" onChange={(e) => e.target.files?.[0] && onFile(e.target.files[0])} />
      <Button onClick={() => ref.current?.click()}>{label}</Button>
    </>
  );
}

export function StudentImport({ onDone }: { onDone: () => void }) {
  const [check, setCheck] = useState<StudentCheck | null>(null);
  const [name, setName] = useState("");
  const [sure, setSure] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const send = $api.useMutation("post", "/students/import");

  async function pick(f: File) {
    setError(null);
    setSure(false);
    setName(f.name);
    setCheck(checkStudentSheet(await readInWorker(f)));
  }

  const rows = check ? problemRows(check) : [];
  const blocked = !check || check.fileProblems.some((p) => !p.startsWith("unknown_column") && p !== "extra_sheets") || check.problems.length > 0 || check.rows.length === 0;

  async function submit() {
    setError(null);
    try {
      await send.mutateAsync({ body: { rows: check!.rows.map((r) => ({ ...r, nik: r.nik ?? null })) } });
      setCheck(null);
      onDone();
    } catch (e) {
      setError(toApiError(e));
    }
  }

  return (
    <div>
      <FilePicker onFile={(f) => void pick(f)} label="Pilih file Excel daftar siswa" />
      {check && (
        <div style={{ marginTop: 12 }}>
          <p>
            <strong>{name}</strong>: {check.rows.length} siswa dibaca, {rows.length} baris bermasalah.
          </p>
          {check.fileProblems.map((p) => <p key={p} className="mt-1 text-sm font-bold">{fileProblem(p)}</p>)}
          {rows.length > 0 && (
            <div className="overflow-x-auto"><table>
              <thead><tr><th>Baris</th><th>Kolom</th><th>Masalah</th></tr></thead>
              <tbody>
                {check.problems.slice(0, 200).map((p, i) => (
                  <tr key={i} className="bg-danger-bg"><td>{p.row}</td><td>{p.field}</td><td>{errorText(p.code) === errorText(undefined) ? p.code : errorText(p.code)}</td></tr>
                ))}
              </tbody>
            </table></div>
          )}
          {!blocked && (
            <>
              <Check checked={sure} onChange={setSure}>Saya sudah membaca daftar ini dan semuanya benar.</Check>
              <ErrorBox error={error} />
              <Button busy={send.isPending} disabled={!sure} onClick={() => void submit()}>Kirim daftar siswa</Button>
            </>
          )}
          {blocked && <p className="mt-1 text-sm font-bold">Perbaiki file di Excel, lalu pilih filenya lagi.</p>}
        </div>
      )}
    </div>
  );
}

const issueText: Record<string, string> = {
  income_far_from_declared: "Penghasilan jauh berbeda dari yang ditulis keluarga. Benarkah?",
  people_far_from_declared: "Jumlah orang jauh berbeda dari yang ditulis keluarga. Benarkah?",
  formula_in_cell: "Sel berisi rumus. Isi dengan angka atau teks.",
  required: "Belum diisi.",
  choice_not_allowed: "Pilihan tidak ada dalam daftar.",
  number_expected: "Harus berupa angka.",
  number_out_of_range: "Angka tidak masuk akal.",
  yes_no_expected: "Pilih Ya atau Tidak.",
  text_expected: "Teks terlalu panjang.",
  date_format: "Tanggal harus berbentuk TTTT-BB-HH.",
  date_in_future: "Tanggal kunjungan tidak boleh di masa depan.",
};

function Input({ q, value, onChange }: { q: Pick<Question, "kind" | "options">; value: unknown; onChange: (v: unknown) => void }) {
  if (q.kind === "YES_NO") {
    return (
      <select value={value === true ? "ya" : value === false ? "tidak" : ""} onChange={(e) => onChange(e.target.value === "ya" ? true : e.target.value === "tidak" ? false : null)}>
        <option value="">—</option><option value="ya">Ya</option><option value="tidak">Tidak</option>
      </select>
    );
  }
  if (q.kind === "CHOICE") {
    return (
      <select value={typeof value === "string" ? value : ""} onChange={(e) => onChange(e.target.value || null)}>
        <option value="">—</option>
        {typeof value === "string" && value && !q.options.includes(value) && <option value={value}>{value} (tidak ada dalam daftar)</option>}
        {q.options.map((o) => <option key={o} value={o}>{o}</option>)}
      </select>
    );
  }
  if (q.kind === "NUMBER") {
    return <input inputMode="numeric" value={value === null || value === undefined ? "" : String(value)} onChange={(e) => onChange(e.target.value === "" ? null : Number.isNaN(Number(e.target.value)) ? e.target.value : Number(e.target.value))} />;
  }
  return <input value={value === null || value === undefined ? "" : String(value)} onChange={(e) => onChange(e.target.value)} />;
}

export function VisitPreview({ onDone }: { onDone: () => void }) {
  const questionsQ = $api.useQuery("get", "/survey-questions");
  const openQ = $api.useQuery("get", "/visits", { params: { query: { open: "true" } } });
  const send = $api.useMutation("post", "/visits/checked");
  const questions = list(questionsQ.data).filter((q) => q.is_active) as unknown as Question[];
  const [state, dispatch] = useReducer(previewReducer, { drafts: [], questions: [], now: new Date() });
  const [problems, setProblems] = useState<string[]>([]);
  const [results, setResults] = useState<Schemas["SurveyCheckedResult"][]>([]);
  const [error, setError] = useState<unknown>(null);
  const [loaded, setLoaded] = useState(false);

  async function pick(f: File) {
    setError(null);
    setResults([]);
    const { drafts, fileProblems } = loadVisits(
      await readInWorker(f),
      questions,
      list(openQ.data).map((v) => ({ id: v.id, full_name: v.full_name, declared_people: v.declared_people, declared_parents_income: v.declared_parents_income, declared_housing: v.declared_housing ?? null })),
    );
    setProblems(fileProblems);
    dispatch({ type: "load", drafts, questions, now: new Date() });
    setLoaded(true);
  }

  const drafts = state.drafts;
  const ticked = drafts.filter((d) => d.ticked);
  const waiting = drafts.filter((d) => !d.ticked && !d.grey).length;

  async function submit() {
    setError(null);
    try {
      const out = await send.mutateAsync({ body: { visits: ticked.map((d) => toPayload(d, questions)) as never } });
      setResults(list(out));
      dispatch({ type: "drop", ids: list(out).filter((r) => r.saved).map((r) => r.visit_id) });
      onDone();
    } catch (e) {
      setError(toApiError(e));
    }
  }

  return (
    <div>
      <FilePicker onFile={(f) => void pick(f)} label="Pilih file Excel kunjungan" />
      {problems.map((p) => <p key={p} className="mt-1 text-sm font-bold">{fileProblem(p)}</p>)}
      {loaded && (
        <>
          <p className="text-muted-foreground">Baca setiap kunjungan, lalu centang “Sudah saya periksa”. Belum ada yang tersimpan.</p>
          {drafts.map((d) => (
            <VisitCard key={`${d.rowNo}-${d.id}`} draft={d} questions={questions} dispatch={dispatch} now={state.now} />
          ))}
          <div className="flex flex-wrap items-center gap-3" style={{ position: "sticky", bottom: 0, background: "#fff", padding: "10px 0" }}>
            <span className="flex-1">
              <strong>{ticked.length} dari {drafts.filter((d) => !d.grey).length} kunjungan sudah dicentang.</strong> {waiting > 0 && <span className="text-muted-foreground">{waiting} belum dikirim.</span>}
            </span>
            <Button busy={send.isPending} disabled={ticked.length === 0} onClick={() => void submit()}>Kirim yang sudah diperiksa</Button>
          </div>
        </>
      )}
      <ErrorBox error={error} />
      {results.filter((r) => !r.saved).map((r) => (
        <p key={r.visit_id} className="mt-1 text-sm font-bold">Ditolak server: {errorText(r.code)}</p>
      ))}
    </div>
  );
}

function VisitCard({ draft: d, questions, dispatch, now }: { draft: VisitDraft; questions: Question[]; dispatch: (a: Parameters<typeof previewReducer>[1]) => void; now: Date }) {
  const found: Issue[] = d.grey ? [] : issues(d, questions, now);
  const red = found.filter((i) => i.level === "red");
  const yellow = found.filter((i) => i.level === "yellow");
  const tone = d.grey ? "grey" : red.length ? "red" : yellow.length ? "yellow" : "";
  const edit = (field: string, value: unknown) => dispatch({ type: "edit", id: d.id, field, value });
  const note = (field: string) => found.filter((i) => i.field === field).map((i) => issueText[i.code] ?? i.code);
  return (
    <div className={`${card} flex flex-col gap-3 ${tone === "red" ? "border-danger" : tone === "yellow" ? "border-warn" : tone === "grey" ? "opacity-70" : ""}`}>
      <div className="flex flex-wrap items-center gap-3">
        <h3 className="flex-1" style={{ margin: 0 }}>{d.name || "Kunjungan tidak dikenal"} <span className="text-muted-foreground">· baris {d.rowNo}</span></h3>
        {d.grey && <span className="inline-block px-2 py-0.5 rounded-[10px] text-sm font-bold bg-tint text-brand">{d.grey === "duplicate_row" ? "Baris ganda, dilewati" : "Bukan kunjungan Anda atau sudah tercatat, dilewati"}</span>}
      </div>
      {!d.grey && (
        <>
          {d.declared && (
            <p className="text-muted-foreground">
              Ditulis keluarga: {d.declared.people} orang, penghasilan orang tua Rp{d.declared.income.toLocaleString("id-ID")}{d.declared.housing ? `, rumah ${d.declared.housing}` : ""}.
            </p>
          )}
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(220px, 1fr))", gap: 10 }}>
            {questions.map((q) => (
              <label key={q.code} className="flex flex-col gap-2">
                <span>{q.label}</span>
                <Input q={q} value={d.values[q.code]} onChange={(v) => edit(q.code, v)} />
                {note(q.code).map((n) => <small key={n} className="mt-1 text-sm font-bold">{n}</small>)}
              </label>
            ))}
            <label className="flex flex-col gap-2"><span>Data keluarga sesuai?</span><Input q={{ kind: "YES_NO", options: [] }} value={d.values.data_matches} onChange={(v) => edit("data_matches", v)} />{note("data_matches").map((n) => <small key={n} className="mt-1 text-sm font-bold">{n}</small>)}</label>
            <label className="flex flex-col gap-2"><span>Layak dibantu?</span>
              <select value={String(d.values.recommendation ?? "")} onChange={(e) => edit("recommendation", e.target.value || null)}>
                <option value="">—</option><option value="ELIGIBLE">Layak</option><option value="NOT_ELIGIBLE">Tidak layak</option>
              </select>
              {note("recommendation").map((n) => <small key={n} className="mt-1 text-sm font-bold">{n}</small>)}
            </label>
            <label className="flex flex-col gap-2"><span>Tanggal kunjungan</span><input type="date" value={String(d.values.visited_at ?? "")} onChange={(e) => edit("visited_at", e.target.value)} />{note("visited_at").map((n) => <small key={n} className="mt-1 text-sm font-bold">{n}</small>)}</label>
            <label className="flex flex-col gap-2"><span>Temuan</span><input value={String(d.values.findings ?? "")} onChange={(e) => edit("findings", e.target.value)} /></label>
          </div>
          {d.formulaFields.length > 0 && <p className="mt-1 text-sm font-bold">Sel berisi rumus: {d.formulaFields.join(", ")}. Isi ulang di sini.</p>}
          {yellow.length > 0 && (
            <Check checked={d.acknowledged} onChange={(on) => dispatch({ type: "acknowledge", id: d.id, on })}>
              {yellow.map((y) => issueText[y.code]).join(" ")} Ya, sudah saya lihat.
            </Check>
          )}
          <Check checked={d.ticked} onChange={(on) => dispatch({ type: "tick", id: d.id, on })}>
            <strong>Sudah saya periksa</strong>
            {red.length > 0 && <span className="mt-1 text-sm font-bold"> · perbaiki {red.length} masalah dulu ({dateLong(now)})</span>}
          </Check>
        </>
      )}
    </div>
  );
}
