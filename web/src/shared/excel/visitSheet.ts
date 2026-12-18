import { answerProblem, isoDate, type QuestionRule } from "../rules";
import type { SheetData } from "./read";

export interface Question extends QuestionRule {
  label: string;
  sort_no: number;
  is_active: boolean;
}

export interface OpenVisit {
  id: string;
  full_name: string;
  declared_people: number;
  declared_parents_income: number;
  declared_housing: string | null;
}

export interface VisitDraft {
  id: string;
  name: string;
  rowNo: number;
  values: Record<string, unknown>;
  formulaFields: string[];
  declared: { people: number; income: number; housing: string | null } | null;
  grey: "visit_unknown" | "duplicate_row" | null;
  ticked: boolean;
  acknowledged: boolean;
}

export interface Issue {
  field: string;
  code: string;
  level: "red" | "yellow";
}

const FIXED = ["data_matches", "findings", "recommendation", "visited_at"] as const;

function convert(raw: unknown, kind: string): unknown {
  if (typeof raw === "string") {
    const s = raw.trim().toLowerCase();
    if (kind === "YES_NO") return s === "ya" ? true : s === "tidak" ? false : raw;
    if (s === "") return null;
  }
  return raw;
}

export function loadVisits(data: SheetData, questions: Question[], open: OpenVisit[]): { drafts: VisitDraft[]; fileProblems: string[] } {
  const fileProblems: string[] = [...data.problems];
  if (!data.codes) {
    fileProblems.push("no_code_row");
    return { drafts: [], fileProblems };
  }
  const col: Record<string, number> = {};
  data.codes.forEach((c, i) => c && (col[c] = i));
  if (col.visit_id === undefined) fileProblems.push("no_visit_id_column");
  const known = new Set([...questions.map((q) => q.code), ...FIXED, "visit_id", "full_name", "class_name", "address", "village", "declared_people", "declared_parents_income"]);
  data.codes.forEach((c, i) => c && !known.has(c) && fileProblems.push(`unknown_column:${data.header[i] || c}`));
  if (fileProblems.some((p) => p === "no_visit_id_column")) return { drafts: [], fileProblems };

  const byId = new Map(open.map((v) => [v.id, v]));
  const seen = new Set<string>();
  const drafts = data.rows.map(({ row, cells }): VisitDraft => {
    const get = (code: string) => (col[code] === undefined ? null : cells[col[code]].v);
    const id = String(get("visit_id") ?? "").trim();
    const values: Record<string, unknown> = {};
    for (const q of questions) values[q.code] = convert(get(q.code), q.kind);
    values.data_matches = convert(get("data_matches"), "YES_NO");
    values.findings = get("findings") ?? "";
    const rec = String(get("recommendation") ?? "").trim().toLowerCase();
    values.recommendation = rec === "layak" ? "ELIGIBLE" : rec === "tidak layak" ? "NOT_ELIGIBLE" : rec || null;
    values.visited_at = get("visited_at") === null ? "" : String(get("visited_at"));
    const formulaFields = Object.entries(col).filter(([, i]) => cells[i].formula).map(([c]) => c);
    const visit = byId.get(id);
    const duplicate = seen.has(id);
    seen.add(id);
    return {
      id, name: visit?.full_name ?? "", rowNo: row, values, formulaFields,
      declared: visit ? { people: visit.declared_people, income: visit.declared_parents_income, housing: visit.declared_housing } : null,
      grey: !visit ? "visit_unknown" : duplicate ? "duplicate_row" : null,
      ticked: false, acknowledged: false,
    };
  });
  return { drafts, fileProblems };
}

export function issues(d: VisitDraft, questions: Question[], now: Date): Issue[] {
  const out: Issue[] = [];
  const red = (field: string, code: string) => out.push({ field, code, level: "red" });
  d.formulaFields.forEach((f) => red(f, "formula_in_cell"));
  for (const q of questions.filter((x) => x.is_active)) {
    const p = answerProblem(q, d.values[q.code]);
    if (p) red(q.code, p);
  }
  if (typeof d.values.data_matches !== "boolean") red("data_matches", d.values.data_matches == null ? "required" : "yes_no_expected");
  if (d.values.recommendation !== "ELIGIBLE" && d.values.recommendation !== "NOT_ELIGIBLE") red("recommendation", "required");
  const day = isoDate(String(d.values.visited_at ?? ""));
  if (!day) red("visited_at", d.values.visited_at ? "date_format" : "required");
  else if (new Date(day + "T00:00:00") > now) red("visited_at", "date_in_future");

  const income = d.values.PARENT_INCOME;
  if (d.declared && typeof income === "number" && d.declared.income > 0 && (income >= d.declared.income * 5 || income * 5 <= d.declared.income)) {
    out.push({ field: "PARENT_INCOME", code: "income_far_from_declared", level: "yellow" });
  }
  const people = d.values.PEOPLE_AT_HOME;
  if (d.declared && typeof people === "number" && Math.abs(people - d.declared.people) > 3) {
    out.push({ field: "PEOPLE_AT_HOME", code: "people_far_from_declared", level: "yellow" });
  }
  return out;
}

export function toPayload(d: VisitDraft, questions: Question[]) {
  const answers: Record<string, unknown> = {};
  for (const q of questions) if (q.is_active && d.values[q.code] !== null && d.values[q.code] !== "") answers[q.code] = d.values[q.code];
  return {
    visit_id: d.id,
    answers,
    data_matches: d.values.data_matches as boolean,
    findings: String(d.values.findings ?? ""),
    recommendation: d.values.recommendation as string,
    visited_at: new Date(`${String(d.values.visited_at)}T12:00:00`).toISOString(),
  };
}

export interface PreviewState {
  drafts: VisitDraft[];
  questions: Question[];
  now: Date;
}

export type PreviewAction =
  | { type: "load"; drafts: VisitDraft[]; questions: Question[]; now: Date }
  | { type: "edit"; id: string; field: string; value: unknown }
  | { type: "tick"; id: string; on: boolean }
  | { type: "acknowledge"; id: string; on: boolean }
  | { type: "drop"; ids: string[] };

export function previewReducer(state: PreviewState, action: PreviewAction): PreviewState {
  const map = (id: string, f: (d: VisitDraft) => VisitDraft) => ({ ...state, drafts: state.drafts.map((d) => (d.id === id && !d.grey ? f(d) : d)) });
  switch (action.type) {
    case "load":
      return { drafts: action.drafts, questions: action.questions, now: action.now };
    case "edit":
      return map(action.id, (d) => ({
        ...d,
        values: { ...d.values, [action.field]: action.value },
        formulaFields: d.formulaFields.filter((f) => f !== action.field),
        ticked: false,
        acknowledged: false,
      }));
    case "acknowledge":
      return map(action.id, (d) => ({ ...d, acknowledged: action.on, ticked: action.on ? d.ticked : false }));
    case "tick":
      return map(action.id, (d) => {
        if (!action.on) return { ...d, ticked: false };
        const found = issues(d, state.questions, state.now);
        if (found.some((i) => i.level === "red")) return d;
        if (found.some((i) => i.level === "yellow") && !d.acknowledged) return d;
        return { ...d, ticked: true };
      });
    case "drop":
      return { ...state, drafts: state.drafts.filter((d) => !action.ids.includes(d.id)) };
    default:
      return state;
  }
}
