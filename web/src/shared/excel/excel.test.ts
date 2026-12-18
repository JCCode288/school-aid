import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import * as XLSX from "xlsx";
import { readWorkbook } from "./read";
import { checkStudentSheet, problemRows } from "./studentSheet";
import { issues, loadVisits, previewReducer, toPayload, type OpenVisit, type PreviewState, type Question } from "./visitSheet";

const seed = (name: string) => resolve(process.cwd(), "../server/seed/data", name);
const sheet = (name: string) => {
  const b = readFileSync(seed(name));
  return readWorkbook(b.buffer.slice(b.byteOffset, b.byteOffset + b.byteLength) as ArrayBuffer, name);
};
const json = <T>(name: string) => JSON.parse(readFileSync(seed(name), "utf8")) as T;

describe("student list", () => {
  it("accepts the mock list of school A without a problem", () => {
    const check = checkStudentSheet(sheet("students-sma-contoh-1.xlsx"));
    expect(check.fileProblems).toEqual([]);
    expect(check.problems).toEqual([]);
    expect(check.rows).toHaveLength(60);
    expect(check.rows[0].birth_date).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });

  it("finds each problem the browser can see in the bad file", () => {
    const check = checkStudentSheet(sheet("students-bad-rows.xlsx"));
    const byRow = (row: number) => check.problems.filter((p) => p.row === row).map((p) => p.code);
    expect(byRow(3)).toContain("nik_format");
    expect(byRow(5)).toContain("required");
    expect(byRow(6)).toContain("date_in_future");
    expect(byRow(7).length).toBeGreaterThan(0);
    expect(byRow(9)).toContain("nik_stored_as_number");
    expect(check.fileProblems).toContain("unknown_column:No HP");
    expect(problemRows(check).length).toBeGreaterThanOrEqual(5);
  });

  it("flags a formula that has a saved result, as Excel writes it", () => {
    const ws = XLSX.utils.aoa_to_sheet([["NIS", "Nama lengkap", "Tanggal lahir", "Kelas", "NIK"], ["990001", "Contoh Satu", "2010-01-01", "X-1", ""]]);
    ws.C2 = { t: "n", v: 40000, f: "TODAY()-1" } as XLSX.CellObject;
    const wb = XLSX.utils.book_new();
    XLSX.utils.book_append_sheet(wb, ws, "Daftar siswa");
    const bytes = XLSX.write(wb, { type: "array", bookType: "xlsx" }) as ArrayBuffer;
    const check = checkStudentSheet(readWorkbook(bytes, "daftar.xlsx"));
    expect(check.problems.map((p) => p.code)).toContain("formula_in_cell");
  });

  it("refuses a file that is not .xlsx", () => {
    const data = readWorkbook(new ArrayBuffer(8), "daftar.xls");
    expect(data.problems).toContain("not_xlsx");
    expect(checkStudentSheet(data).fileProblems).toContain("not_xlsx");
  });
});

const questions: Question[] = json<{ code: string; label: string; kind: Question["kind"]; options: string[]; is_required: boolean }[]>("survey-questions.json").map(
  (q, i) => ({ ...q, sort_no: i, is_active: true }),
);

function load() {
  const data = sheet("visit-form-agus.wibowo.xlsx");
  const ids = data.rows.map((r) => String(r.cells[data.codes!.indexOf("visit_id")].v));
  const open: OpenVisit[] = [
    { id: ids[0], full_name: "Bagas Pratama", declared_people: 6, declared_parents_income: 1_700_000, declared_housing: "SHARED" },
    { id: ids[1], full_name: "Siti Nurhaliza", declared_people: 5, declared_parents_income: 2_400_000, declared_housing: "RENTED" },
  ];
  return { ...loadVisits(data, questions, open), ids, open };
}

describe("home visit form", () => {
  const now = new Date("2027-02-01T00:00:00");

  it("reads the hidden code row and the five mock rows", () => {
    const { drafts, fileProblems } = load();
    expect(fileProblems).toEqual([]);
    expect(drafts).toHaveLength(5);
  });

  it("lets only the good row be ticked unchanged", () => {
    const { drafts } = load();
    const found = drafts.map((d) => ({ red: issues(d, questions, now).filter((i) => i.level === "red").map((i) => i.code), grey: d.grey }));
    expect(found[0]).toEqual({ red: [], grey: null });
    expect(found[1].red).toContain("choice_not_allowed");
    expect(found[2].grey).toBe("visit_unknown");
    expect(found[3].grey).toBe("duplicate_row");
    expect(found[4].grey).toBe("visit_unknown");
  });

  it("flags a formula in a cell as a red problem", () => {
    const { drafts } = load();
    const withFormula = { ...drafts[0], formulaFields: ["PEOPLE_AT_HOME"] };
    expect(issues(withFormula, questions, now)).toContainEqual({ field: "PEOPLE_AT_HOME", code: "formula_in_cell", level: "red" });
  });

  it("marks an income ten times the declared one as yellow, which needs a look", () => {
    const { drafts } = load();
    const state: PreviewState = { drafts: [{ ...drafts[0], values: { ...drafts[0].values, PARENT_INCOME: 17_000_000 } }], questions, now };
    expect(issues(state.drafts[0], questions, now)).toContainEqual({ field: "PARENT_INCOME", code: "income_far_from_declared", level: "yellow" });
    const refused = previewReducer(state, { type: "tick", id: state.drafts[0].id, on: true });
    expect(refused.drafts[0].ticked).toBe(false);
    const looked = previewReducer(previewReducer(state, { type: "acknowledge", id: state.drafts[0].id, on: true }), { type: "tick", id: state.drafts[0].id, on: true });
    expect(looked.drafts[0].ticked).toBe(true);
  });

  it("removes the tick when an answer changes", () => {
    const { drafts } = load();
    const id = drafts[0].id;
    let state: PreviewState = { drafts, questions, now };
    state = previewReducer(state, { type: "tick", id, on: true });
    expect(state.drafts[0].ticked).toBe(true);
    state = previewReducer(state, { type: "edit", id, field: "PEOPLE_AT_HOME", value: 5 });
    expect(state.drafts[0].ticked).toBe(false);
  });

  it("refuses to tick a red row, a grey row, and has no action that ticks all", () => {
    const { drafts } = load();
    let state: PreviewState = { drafts, questions, now };
    state = previewReducer(state, { type: "tick", id: drafts[1].id, on: true });
    expect(state.drafts[1].ticked).toBe(false);
    state = previewReducer(state, { type: "tick", id: drafts[2].id, on: true });
    expect(state.drafts[2].ticked).toBe(false);
    const all = previewReducer(state, { type: "tickAll" } as never);
    expect(all.drafts.some((d) => d.ticked)).toBe(false);
  });

  it("builds the payload the server expects from a ticked row", () => {
    const { drafts } = load();
    const payload = toPayload(drafts[0], questions);
    expect(payload.visit_id).toBe(drafts[0].id);
    expect(payload.answers.HOUSE_STATUS).toBe("Menumpang");
    expect(payload.recommendation).toBe("ELIGIBLE");
    expect(payload.data_matches).toBe(true);
    expect(() => new Date(payload.visited_at).toISOString()).not.toThrow();
  });
});
