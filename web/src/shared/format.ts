const months = ["Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"];

const zoneLabel: Record<string, string> = { "Asia/Jakarta": "WIB", "Asia/Makassar": "WITA", "Asia/Jayapura": "WIT" };

export function rupiah(n: number | null | undefined): string {
  if (n == null) return "";
  return "Rp" + Math.round(n).toString().replace(/\B(?=(\d{3})+$)/g, ".");
}

export function decimal(n: number | null | undefined, digits = 2): string {
  if (n == null) return "";
  return n.toFixed(digits).replace(".", ",");
}

function parts(iso: string | Date, zone: string) {
  const d = typeof iso === "string" ? new Date(iso) : iso;
  const f = new Intl.DateTimeFormat("en-GB", { timeZone: zone, day: "numeric", month: "numeric", year: "numeric", hour: "2-digit", minute: "2-digit", hour12: false });
  const p = Object.fromEntries(f.formatToParts(d).map((x) => [x.type, x.value]));
  return { day: Number(p.day), month: Number(p.month), year: Number(p.year), hour: p.hour === "24" ? "00" : p.hour, minute: p.minute };
}

export function dateLong(iso: string | Date | null | undefined, zone = "Asia/Jakarta"): string {
  if (!iso) return "";
  const p = parts(iso, zone);
  return `${p.day} ${months[p.month - 1]} ${p.year}`;
}

export function timeShort(iso: string | Date | null | undefined, zone = "Asia/Jakarta"): string {
  if (!iso) return "";
  const p = parts(iso, zone);
  return `${p.hour}.${p.minute} ${zoneLabel[zone] ?? "WIB"}`;
}

export function dateTime(iso: string | Date | null | undefined, zone = "Asia/Jakarta"): string {
  return iso ? `${dateLong(iso, zone)}, ${timeShort(iso, zone)}` : "";
}

const small = ["", "satu", "dua", "tiga", "empat", "lima", "enam", "tujuh", "delapan", "sembilan", "sepuluh", "sebelas"];

export function inWords(n: number): string {
  const f = (x: number): string => {
    if (x < 12) return small[x];
    if (x < 20) return small[x - 10] + " belas";
    if (x < 100) return `${small[Math.floor(x / 10)]} puluh ${f(x % 10)}`;
    if (x < 200) return `seratus ${f(x - 100)}`;
    if (x < 1000) return `${small[Math.floor(x / 100)]} ratus ${f(x % 100)}`;
    if (x < 2000) return `seribu ${f(x - 1000)}`;
    if (x < 1_000_000) return `${f(Math.floor(x / 1000))} ribu ${f(x % 1000)}`;
    return `${f(Math.floor(x / 1_000_000))} juta ${f(x % 1_000_000)}`;
  };
  return n === 0 ? "nol" : f(n).replace(/ +/g, " ").trim();
}

export function groupDigits(s: string, size = 4): string {
  return s.replace(new RegExp(`(.{${size}})(?=.)`, "g"), "$1 ");
}