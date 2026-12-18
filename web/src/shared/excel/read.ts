import * as XLSX from "xlsx";

export interface Cell {
  v: string | number | boolean | null;
  formula: boolean;
  date: boolean;
}

export type FileProblem = "not_xlsx" | "macro" | "extra_sheets" | "too_many_rows" | "too_big" | "empty" | "unreadable";

export interface SheetData {
  problems: FileProblem[];
  header: string[];
  codes: string[] | null;
  rows: { row: number; cells: Cell[] }[];
}

export const MAX_ROWS = 2000;
export const MAX_BYTES = 5 * 1024 * 1024;

const empty = (problems: FileProblem[]): SheetData => ({ problems, header: [], codes: null, rows: [] });

export function readWorkbook(buffer: ArrayBuffer, fileName: string): SheetData {
  if (!fileName.toLowerCase().endsWith(".xlsx")) return empty(["not_xlsx"]);
  if (buffer.byteLength > MAX_BYTES) return empty(["too_big"]);
  let wb: XLSX.WorkBook;
  try {
    wb = XLSX.read(new Uint8Array(buffer), { type: "array", cellFormula: true, cellNF: true, cellDates: false, bookVBA: true });
  } catch {
    return empty(["unreadable"]);
  }
  const problems: FileProblem[] = [];
  if ((wb as { vbaraw?: unknown }).vbaraw) problems.push("macro");
  if (wb.SheetNames.length > 1) problems.push("extra_sheets");
  const sheet = wb.Sheets[wb.SheetNames[0]];
  if (!sheet?.["!ref"]) return empty([...problems, "empty"]);
  const range = XLSX.utils.decode_range(sheet["!ref"]);
  if (range.e.r - range.s.r > MAX_ROWS + 2) problems.push("too_many_rows");

  const cellAt = (r: number, c: number): Cell => {
    const raw = sheet[XLSX.utils.encode_cell({ r, c })] as XLSX.CellObject | undefined;
    if (!raw) return { v: null, formula: false, date: false };
    const isDate = raw.t === "n" && typeof raw.v === "number" && !!raw.z && XLSX.SSF.is_date(String(raw.z));
    let v: Cell["v"] = raw.v === undefined ? null : (raw.v as Cell["v"]);
    if (isDate) {
      const d = XLSX.SSF.parse_date_code(raw.v as number);
      v = `${String(d.y).padStart(4, "0")}-${String(d.m).padStart(2, "0")}-${String(d.d).padStart(2, "0")}`;
    }
    if (typeof v === "string") v = v.trim();
    return { v, formula: raw.f !== undefined, date: isDate };
  };

  const width = range.e.c - range.s.c + 1;
  const row = (r: number) => Array.from({ length: width }, (_, c) => cellAt(r, range.s.c + c));
  const header = row(range.s.r).map((c) => String(c.v ?? "").trim());
  const second = range.e.r > range.s.r ? row(range.s.r + 1).map((c) => String(c.v ?? "").trim()) : [];
  const hasCodes = second[0] === "visit_id";
  const codes = hasCodes ? second : null;
  const first = range.s.r + (hasCodes ? 2 : 1);
  const rows: SheetData["rows"] = [];
  for (let r = first; r <= range.e.r && rows.length < MAX_ROWS; r++) {
    const cells = row(r);
    if (cells.every((c) => c.v === null || c.v === "")) continue;
    rows.push({ row: r + 1, cells });
  }
  return { problems, header, codes, rows };
}
