export const NIK_LENGTH = 16;

export function digitsOnly(s: string, max = NIK_LENGTH): string {
  return s.replace(/\D/g, "").slice(0, max);
}

export function nikProblem(s: string): "format" | null {
  const clean = s.replace(/[\s.-]/g, "");
  return /^\d{16}$/.test(clean) ? null : "format";
}

export function parseMoney(s: string): number {
  const n = Number(s.replace(/\D/g, "").slice(0, 10));
  return Number.isFinite(n) ? n : 0;
}

export function inIndonesia(lat: number, lon: number): boolean {
  return lon >= 95 && lon <= 141.1 && lat >= -11.1 && lat <= 6.1;
}

export type Kind = "YES_NO" | "CHOICE" | "NUMBER" | "TEXT";

export interface QuestionRule {
  code: string;
  kind: Kind;
  options: string[];
  is_required: boolean;
}

export type AnswerProblem = "required" | "yes_no_expected" | "number_expected" | "number_out_of_range" | "choice_not_allowed" | "text_expected";

export function answerProblem(q: QuestionRule, v: unknown): AnswerProblem | null {
  if (v === null || v === undefined || v === "") return q.is_required ? "required" : null;
  switch (q.kind) {
    case "YES_NO":
      return typeof v === "boolean" ? null : "yes_no_expected";
    case "NUMBER":
      if (typeof v !== "number") return "number_expected";
      return v < 0 || !Number.isFinite(v) ? "number_out_of_range" : null;
    case "CHOICE":
      return typeof v === "string" && q.options.includes(v) ? null : "choice_not_allowed";
    case "TEXT":
      return typeof v === "string" && v.length <= 2000 ? null : "text_expected";
  }
}

export function isoDate(s: string): string | null {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(s)) return null;
  const d = new Date(s + "T00:00:00Z");
  return Number.isNaN(d.getTime()) || d.toISOString().slice(0, 10) !== s ? null : s;
}