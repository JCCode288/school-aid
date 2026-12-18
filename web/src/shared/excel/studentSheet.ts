import { isoDate } from "../rules";
import type { Cell, SheetData } from "./read";

export interface StudentRow {
  student_no: string;
  full_name: string;
  birth_date: string;
  class_name: string;
  nik: string | null;
}

export interface RowProblem {
  row: number;
  field: string;
  code: string;
}

export interface StudentCheck {
  rows: StudentRow[];
  problems: RowProblem[];
  fileProblems: string[];
}

const COLUMNS: Record<string, keyof StudentRow> = {
  nis: "student_no",
  "nama lengkap": "full_name",
  "tanggal lahir": "birth_date",
  kelas: "class_name",
  nik: "nik",
};

export function checkStudentSheet(data: SheetData, today = new Date()): StudentCheck {
  const fileProblems: string[] = [...data.problems];
  const index: Partial<Record<keyof StudentRow, number>> = {};
  data.header.forEach((h, i) => {
    const key = COLUMNS[h.toLowerCase()];
    if (key) index[key] = i;
    else if (h) fileProblems.push(`unknown_column:${h}`);
  });
  for (const label of ["nis", "nama lengkap", "tanggal lahir", "kelas"]) {
    if (index[COLUMNS[label]] === undefined) fileProblems.push(`missing_column:${label}`);
  }
  const rows: StudentRow[] = [];
  const problems: RowProblem[] = [];
  const seenNo = new Set<string>();
  const seenNik = new Set<string>();
  const cell = (cells: Cell[], key: keyof StudentRow) => (index[key] === undefined ? undefined : cells[index[key]!]);

  data.rows.forEach(({ row, cells }, n) => {
    const add = (field: string, code: string) => problems.push({ row: row, field, code });
    cells.forEach((c, i) => c.formula && add(data.header[i] || `kolom ${i + 1}`, "formula_in_cell"));
    const text = (key: keyof StudentRow) => {
      const c = cell(cells, key);
      return c?.v === null || c?.v === undefined ? "" : String(c.v).trim();
    };
    const no = text("student_no");
    if (!no) add("student_no", "required");
    else if (seenNo.has(no)) add("student_no", "duplicate_in_file");
    seenNo.add(no);
    if (!text("full_name")) add("full_name", "required");
    if (!text("class_name")) add("class_name", "required");
    const dateCell = cell(cells, "birth_date");
    let birth = "";
    if (dateCell?.v === null || dateCell?.v === undefined || dateCell.v === "") add("birth_date", "required");
    else {
      const raw = String(dateCell.v);
      const slash = /^(\d{1,2})\/(\d{1,2})\/(\d{4})$/.exec(raw);
      birth = isoDate(slash ? `${slash[3]}-${slash[2].padStart(2, "0")}-${slash[1].padStart(2, "0")}` : raw) ?? "";
      if (!birth) add("birth_date", "date_format");
      else if (new Date(birth) > today) add("birth_date", "date_in_future");
    }
    const nikCell = cell(cells, "nik");
    let nik: string | null = null;
    if (nikCell && nikCell.v !== null && nikCell.v !== "") {
      if (typeof nikCell.v === "number") add("nik", "nik_stored_as_number");
      else {
        const clean = String(nikCell.v).replace(/[\s.-]/g, "");
        if (!/^\d{16}$/.test(clean)) add("nik", "nik_format");
        else if (seenNik.has(clean)) add("nik", "duplicate_in_file");
        else nik = clean;
        seenNik.add(clean);
      }
    }
    rows[n] = { student_no: no, full_name: text("full_name"), birth_date: birth, class_name: text("class_name"), nik };
  });
  return { rows, problems, fileProblems };
}

export function problemRows(check: StudentCheck): number[] {
  return [...new Set(check.problems.map((p) => p.row))].sort((a, b) => a - b);
}
