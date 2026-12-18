"""Generates the mock school inputs for development. Deterministic: same SEED, same files."""
import csv
import json
import random
import sys
import uuid
from datetime import date
from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path

from openpyxl import Workbook
from openpyxl.styles import Font
from openpyxl.worksheet.datavalidation import DataValidation

SEED = 2027
OUT = Path(sys.argv[1])
OUT.mkdir(parents=True, exist_ok=True)
rng = random.Random(SEED)


def uid():
    return str(uuid.UUID(int=rng.getrandbits(128), version=4))


def dump(name, data):
    (OUT / name).write_text(json.dumps(data, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")


# ---------- schools, staff ----------
SCHOOL_A = {"key": "A", "id": uid(), "npsn": "99000001", "name": "SMA Contoh 1", "slug": "sma-contoh-1",
            "lon": 110.4000, "lat": -7.2500, "time_zone": "Asia/Jakarta", "phone": "+62 21 0000 0001",
            "district_code": "99.01.01"}
SCHOOL_B = {"key": "B", "id": uid(), "npsn": "99000002", "name": "SMK Contoh 2", "slug": "smk-contoh-2",
            "lon": 115.2000, "lat": -8.6500, "time_zone": "Asia/Makassar", "phone": "+62 361 000 0002",
            "district_code": "99.02.01"}
dump("schools.json", [SCHOOL_A, SCHOOL_B])

STAFF = {
    "A": [
        {"login": "budi.santoso", "full_name": "Budi Santoso", "first_assessor": True,
         "approves": ["DECISION", "SCORE_OVERRIDE", "FORMULA", "REOPEN"]},
        {"login": "ratna.dewi", "full_name": "Ratna Dewi", "approves": ["DECISION", "SCORE_OVERRIDE"]},
        {"login": "agus.wibowo", "full_name": "Agus Wibowo", "approves": []},
        {"login": "sri.wahyuni", "full_name": "Sri Wahyuni", "approves": [], "is_active": False,
         "note": "disabled account: must lose access at the next request"},
    ],
    "B": [
        {"login": "made.sutama", "full_name": "I Made Sutama", "first_assessor": True,
         "approves": ["DECISION", "SCORE_OVERRIDE", "FORMULA", "REOPEN"], "self_approval": True,
         "note": "school B has one approver who may approve own proposals; the settings screen must warn"},
        {"login": "ketut.ariani", "full_name": "Ni Ketut Ariani", "approves": []},
    ],
}
REFUSED_ROLE_ATTEMPT = {"school": "A", "login": "agus.wibowo", "role": "KEPALA_SEKOLAH",
                        "expect": "refused: role outside the seeded two"}
dump("staff.json", {"staff": STAFF, "refused_role_attempt": REFUSED_ROLE_ATTEMPT,
                    "dev_password": "contoh-sandi-2027",
                    "note": "Mock accounts only. The seed refuses the school profile."})

# ---------- villages ----------
VILLAGE_NAMES = {
    "A": ["Sukamaju", "Mekarsari", "Tanjungsari", "Sidomulyo", "Karangrejo", "Wonosari", "Sumberagung", "Ngadirejo"],
    "B": ["Batuagung", "Tegalsari", "Banjarasri", "Kertajaya"],
}
villages = []
for s in (SCHOOL_A, SCHOOL_B):
    for i, name in enumerate(VILLAGE_NAMES[s["key"]]):
        villages.append({
            "code": f"{s['district_code']}.{2001 + i}",
            "name": f"Desa {name}",
            "district_code": s["district_code"],
            "district_name": "Kecamatan Contoh Utara" if s["key"] == "A" else "Kecamatan Contoh Selatan",
            "regency_code": s["district_code"][:5],
            "regency_name": "Kabupaten Contoh" if s["key"] == "A" else "Kabupaten Contoh Timur",
            "center_lat": round(s["lat"] + rng.uniform(-0.04, 0.04), 5),
            "center_lon": round(s["lon"] + rng.uniform(-0.04, 0.04), 5),
        })
with open(OUT / "villages.csv", "w", newline="", encoding="utf-8") as f:
    w = csv.DictWriter(f, fieldnames=list(villages[0].keys()))
    w.writeheader()
    w.writerows(villages)
VILLAGES_OF = {k: [v for v in villages if v["district_code"].startswith(s["district_code"])]
               for k, s in (("A", SCHOOL_A), ("B", SCHOOL_B))}

# ---------- formula ----------
FORMULA = {
    "name": "Rumus bantuan",
    "version": 1,
    "poverty_line": 669235,
    "poverty_line_source": "BPS national, March 2026 (mock choice until the school decides)",
    "survey_threshold": 60,
    "review_threshold": 40,
    "criteria": [
        {"code": "INCOME_RATIO", "weight": 40, "bands": [
            {"range": "[0,1.0]", "points": 4}, {"range": "(1.0,1.5]", "points": 3},
            {"range": "(1.5,2.0]", "points": 2}, {"range": "(2.0,3.0]", "points": 1},
            {"range": "(3.0,)", "points": 0}]},
        {"code": "DEPENDENTS", "weight": 15, "bands": [
            {"range": "[4,)", "points": 4}, {"range": "[3,3]", "points": 3},
            {"range": "[2,2]", "points": 2}, {"range": "[0,1]", "points": 1}]},
        {"code": "EMPLOYMENT", "weight": 15, "bands": [
            {"match": "NONE", "points": 4}, {"match": "INFORMAL", "points": 3},
            {"match": "CONTRACT", "points": 1}, {"match": "PERMANENT", "points": 0}]},
        {"code": "HOUSING", "weight": 15, "bands": [
            {"match": "RENTED", "points": 4}, {"match": "SHARED", "points": 3}, {"match": "OWNED", "points": 0}]},
        {"code": "SOCIAL_AID", "weight": 10, "bands": [
            {"match": "YES", "points": 4}, {"match": "NO", "points": 0}]},
        {"code": "PARENT_STATUS", "weight": 5, "bands": [
            {"match": "NONE", "points": 4}, {"match": "ONE", "points": 3}, {"match": "BOTH", "points": 0}]},
    ],
}
dump("formula-v1.json", FORMULA)


def in_range(x, spec):
    lo_inc, hi_inc = spec[0] == "[", spec[-1] == "]"
    lo, hi = spec[1:-1].split(",")
    if lo and (x < Decimal(lo) or (x == Decimal(lo) and not lo_inc)):
        return False
    if hi and (x > Decimal(hi) or (x == Decimal(hi) and not hi_inc)):
        return False
    return True


PARENTS = {"FATHER", "MOTHER", "GUARDIAN"}
EMPLOYMENT_RANK = ["NONE", "INFORMAL", "CONTRACT", "PERMANENT"]


def facts(app):
    members = app["household"]
    parents = [m for m in members if m["relation"] in PARENTS]
    income = sum(m["monthly_income"] for m in parents)
    earner = max(parents, key=lambda m: m["monthly_income"]) if parents else None
    return {
        "INCOME_RATIO": (Decimal(income) / len(members)) / FORMULA["poverty_line"],
        "DEPENDENTS": Decimal(sum(m["in_education"] for m in members)),
        "EMPLOYMENT": earner["employment"] if earner else "NONE",
        "HOUSING": app["housing"],
        "SOCIAL_AID": "YES" if app["has_social_aid"] else "NO",
        "PARENT_STATUS": app["parent_status"],
    }


def score(app, overrides=None):
    f = facts(app)
    total = Decimal(0)
    for c in FORMULA["criteria"]:
        v = f[c["code"]]
        pts = next(b["points"] for b in c["bands"]
                   if ("match" in b and b["match"] == v) or ("range" in b and isinstance(v, Decimal) and in_range(v, b["range"])))
        if overrides and c["code"] in overrides:
            pts = overrides[c["code"]]
        total += Decimal(c["weight"]) * pts / 4
    return total.quantize(Decimal("0.01"), ROUND_HALF_UP)


# ---------- students ----------
FIRST_F = ["Ayu", "Dewi", "Fitri", "Indah", "Lestari", "Maya", "Nur", "Putri", "Rina", "Sari", "Tari", "Wulan", "Yuni", "Zahra", "Annisa", "Citra"]
FIRST_M = ["Adi", "Bayu", "Dimas", "Eko", "Fajar", "Gilang", "Hendra", "Irfan", "Joko", "Rizal", "Taufik", "Wahyu", "Yoga", "Arif", "Bagus", "Dani"]
LAST = ["Pratama", "Saputra", "Hidayat", "Kurniawan", "Setiawan", "Wijaya", "Nugroho", "Rahmawati", "Permata", "Anggraini", "Susanto", "Utami", "Maulana", "Ramadhan"]
BALI_F = ["Ni Kadek Ayu", "Ni Komang Sari", "Ni Wayan Lestari", "Ni Nyoman Dewi"]
BALI_M = ["I Made Wirawan", "I Wayan Putra", "I Nyoman Adi", "I Ketut Bagus", "I Gede Surya"]


def nik(district, born, female, seq):
    """99 + 4-digit area, DDMMYY (day +40 for women), 4-digit sequence. Starts with 99: never real."""
    day = born.day + (40 if female else 0)
    return f"99{district.replace('.', '')[2:6]}{day:02d}{born.month:02d}{born.year % 100:02d}{seq:04d}"


CLASS_YEAR = {"X": 2010, "XI": 2009, "XII": 2008}
students = {"A": [], "B": []}
nis_counter = {"A": 200, "B": 500}
nik_seq = [1]


def add_student(school, name, female, klass, has_nik=True, nis=None, born=None):
    s = SCHOOL_A if school == "A" else SCHOOL_B
    level = klass.split("-")[0]
    born = born or date(CLASS_YEAR[level], rng.randint(1, 12), rng.randint(1, 28))
    if nis is None:
        nis_counter[school] += rng.randint(1, 9)
        nis = f"99{nis_counter[school]:04d}"
    row = {"nis": nis, "full_name": name, "birth_date": born.isoformat(), "class_name": klass,
           "nik": nik(s["district_code"], born, female, nik_seq[0]) if has_nik else ""}
    nik_seq[0] += 1
    students[school].append(row)
    return row


# named students used by the special application cases
named = {}
named["siti"] = add_student("A", "Siti Nurhaliza", True, "X-2", nis="990217", born=date(2010, 1, 15))
named["dewi"] = add_student("A", "Dewi Lestari", True, "X-4")
named["putri"] = add_student("A", "Putri Ayu", True, "XI-2")
named["bagas"] = add_student("A", "Bagas Pratama", False, "XI-1")
named["bima"] = add_student("A", "Bima Pratama", False, "X-1")
named["rizky"] = add_student("A", "Rizky Maulana", False, "XII-3")
named["laras"] = add_student("A", "Laras Wulandari", True, "XII-1", has_nik=False)
named["dimas"] = add_student("A", "Dimas Saputra", False, "X-1")
named["fajar"] = add_student("A", "Fajar Nugroho", False, "XI-3")
named["gilang"] = add_student("A", "Gilang Ramadhan", False, "XI-3")
named["hana"] = add_student("A", "Hana Safitri", True, "X-3")
named["indah"] = add_student("A", "Indah Permata", True, "XII-2")
named["joko"] = add_student("A", "Joko Susilo", False, "X-2")
named["kadek"] = add_student("B", "Ni Kadek Ayu", True, "X-TKJ")
named["made"] = add_student("B", "I Made Wirawan", False, "XI-TKR")

CLASSES_A = ["X-1", "X-2", "X-3", "X-4", "XI-1", "XI-2", "XI-3", "XII-1", "XII-2", "XII-3"]
CLASSES_B = ["X-TKJ", "XI-TKJ", "XII-TKJ", "X-TKR", "XI-TKR", "XII-TKR"]
CLASS_YEAR.update({"X-TKJ": 2010})
used = {r["full_name"] for rows in students.values() for r in rows}


def fresh_name(first_f, first_m, last):
    while True:
        female = rng.random() < 0.5
        name = rng.choice(first_f if female else first_m) + (" " + rng.choice(last) if last else "")
        if name not in used:
            used.add(name)
            return name, female


for _ in range(60 - len(students["A"])):
    name, female = fresh_name(FIRST_F, FIRST_M, LAST)
    add_student("A", name, female, rng.choice(CLASSES_A), has_nik=rng.random() > 0.15)
for _ in range(20 - len(students["B"])):
    female = rng.random() < 0.5
    name = rng.choice(BALI_F if female else BALI_M) + " " + rng.choice(["Pratiwi", "Santika", "Wijaya", "Mahendra", "Suryani", "Adnyana", "Antari", "Saputra"])
    while name in used:
        name = rng.choice(BALI_F if female else BALI_M) + " " + rng.choice(["Pratiwi", "Santika", "Wijaya", "Mahendra", "Suryani", "Adnyana", "Antari", "Saputra", "Dharma"])
    used.add(name)
    add_student("B", name, female, rng.choice(CLASSES_B), has_nik=rng.random() > 0.15)

HEADERS = ["NIS", "Nama lengkap", "Tanggal lahir", "Kelas", "NIK"]


def student_sheet(path, rows, extra=None):
    wb = Workbook()
    ws = wb.active
    ws.title = "Daftar siswa"
    ws.append(HEADERS + (extra or []))
    for c in ws[1]:
        c.font = Font(bold=True)
    for r in rows:
        ws.append(r)
    for col, width in zip("ABCDEF", (10, 28, 14, 10, 20, 16)):
        ws.column_dimensions[col].width = width
    for row in ws.iter_rows(min_row=2, min_col=1, max_col=5):
        for c in (row[0], row[4]):
            c.number_format = "@"   # NIS and NIK as text: Excel would round a 16-digit number
    wb.save(path)


for key, slug in (("A", SCHOOL_A["slug"]), ("B", SCHOOL_B["slug"])):
    dump(f"students-{slug}.json", students[key])
    student_sheet(OUT / f"students-{slug}.xlsx",
                  [[s["nis"], s["full_name"], date.fromisoformat(s["birth_date"]), s["class_name"], s["nik"]]
                   for s in students[key]])

# A file with one problem per row, for the ExcelPreview and the server import tests
a0 = students["A"][20]
BAD = [
    (["990217", "Siti Nurhaliza", date(2010, 1, 15), "X-2", named["siti"]["nik"]], "duplicate NIS in the file"),
    ([a0["nis"] + "9", "Wahyu Hidayat", date(2009, 3, 2), "XI-1", "99010102030900"], "NIK has 14 digits"),
    (["990901", "Eko Kurniawan", date(2009, 6, 6), "XI-2", named["dewi"]["nik"]], "NIK already on another student"),
    (["990902", "", date(2010, 2, 2), "X-1", ""], "empty name"),
    (["990903", "Yoga Setiawan", date(2031, 1, 1), "X-3", ""], "birth date in the future"),
    (["990904", "Rina Utami", "=TODAY()", "X-4", ""], "formula in a cell"),
    (["990905", "Arif Wijaya", date(2010, 5, 5), "X-9", "", "08123456789"], "unknown column (No HP)"),
    ([9.90906e5, "Taufik Susanto", date(2010, 7, 7), "X-1", 9.90101070710e15], "numbers stored as numbers: NIK rounded by Excel"),
]
wb = Workbook()
ws = wb.active
ws.title = "Daftar siswa"
ws.append(HEADERS + ["No HP"])
for row, _ in BAD:
    ws.append(row)
wb.save(OUT / "students-bad-rows.xlsx")
dump("students-bad-rows.expected.json", [{"row": i + 2, "problem": p} for i, (_, p) in enumerate(BAD)])

# ---------- periods ----------
dump("periods.json", [
    {"school": "A", "name": "Bantuan biaya sekolah 2027", "opens_at": "2027-01-04T07:00:00+07:00",
     "closes_at": "2027-01-31T23:59:00+07:00", "quota": 100, "survey_rule": "REQUIRED",
     "required_evidence": ["HOUSE_OUTSIDE", "HOUSE_INSIDE"], "random_low_score_visits": 10},
    {"school": "B", "name": "Bantuan biaya sekolah 2027", "opens_at": "2027-01-04T08:00:00+08:00",
     "closes_at": "2027-01-31T23:59:00+08:00", "quota": 30, "survey_rule": "NONE",
     "required_evidence": ["HOUSE_OUTSIDE", "HOUSE_INSIDE"], "random_low_score_visits": 0,
     "note": "the period without home visits"},
])

# ---------- survey questions (same as register_school defaults) ----------
dump("survey-questions.json", [
    {"code": "ADDRESS_MATCHES", "label": "Alamat sesuai dengan data?", "kind": "YES_NO", "options": [], "is_required": True},
    {"code": "PEOPLE_AT_HOME", "label": "Jumlah orang yang tinggal di rumah", "kind": "NUMBER", "options": [], "is_required": True},
    {"code": "PARENT_INCOME", "label": "Penghasilan orang tua per bulan (Rp)", "kind": "NUMBER", "options": [], "is_required": True},
    {"code": "PARENT_WORK", "label": "Pekerjaan orang tua", "kind": "TEXT", "options": [], "is_required": True},
    {"code": "HOUSE_STATUS", "label": "Status rumah", "kind": "CHOICE", "options": ["Sewa", "Menumpang", "Milik sendiri"], "is_required": True},
    {"code": "FLOOR", "label": "Jenis lantai", "kind": "CHOICE", "options": ["Tanah", "Semen", "Keramik", "Lainnya"], "is_required": True},
    {"code": "WALL", "label": "Jenis dinding", "kind": "CHOICE", "options": ["Bambu", "Kayu", "Tembok", "Lainnya"], "is_required": True},
    {"code": "ROOF", "label": "Jenis atap", "kind": "CHOICE", "options": ["Seng", "Asbes", "Genteng", "Lainnya"], "is_required": True},
    {"code": "BATHROOM", "label": "Kamar mandi", "kind": "CHOICE", "options": ["Sendiri", "Bersama", "Tidak ada"], "is_required": True},
    {"code": "NOTES", "label": "Catatan lain", "kind": "TEXT", "options": [], "is_required": False},
])

# ---------- special applications ----------
kk_seq = [1]


def kk():
    kk_seq[0] += 1
    return f"99{rng.randint(10, 99)}{rng.randint(100000, 999999)}{kk_seq[0]:06d}"


def member(name, relation, employment="NONE", income=0, in_education=False):
    return {"full_name": name, "relation": relation, "employment": employment,
            "monthly_income": income, "in_education": in_education}


def place(school, village_index=0, accuracy=12):
    v = VILLAGES_OF[school][village_index]
    return {"village_code": v["code"], "lat": round(v["center_lat"] + rng.uniform(-0.004, 0.004), 6),
            "lon": round(v["center_lon"] + rng.uniform(-0.004, 0.004), 6), "accuracy_m": accuracy,
            "address": f"Jl. {rng.choice(['Melati', 'Mawar', 'Kenanga', 'Flamboyan', 'Cempaka'])} No. {rng.randint(1, 60)}, RT {rng.randint(1, 9):02d} RW {rng.randint(1, 9):02d}"}


pratama_kk = kk()
pratama_household = [
    member("Bagas Pratama", "APPLICANT", in_education=True),
    member("Hendra Pratama", "FATHER", "INFORMAL", 1700000),
    member("Yuni Anggraini", "MOTHER", "NONE", 0),
    member("Bima Pratama", "SIBLING", in_education=True),
    member("Citra Pratama", "SIBLING", in_education=True),
    member("Nenek Sumarni", "OTHER", "NONE", 300000),
]
pratama_place = place("A", 1)

apps = [
    {"key": "reference", "school": "A", "student_nis": named["siti"]["nis"], "status": "SURVEY",
     "scenario": "reference family: Rp 2.400.000 for 5 people (Rp 480.000 each, 0,72 of the poverty line), informal work, 2 in school, rented, KIP, both parents",
     "nik": named["siti"]["nik"], "family_card": kk(), "housing": "RENTED", "parent_status": "BOTH", "has_social_aid": True,
     "household": [member("Siti Nurhaliza", "APPLICANT", in_education=True),
                   member("Slamet Riyadi", "FATHER", "INFORMAL", 1600000),
                   member("Ani Rahayu", "MOTHER", "INFORMAL", 800000),
                   member("Rudi Riyadi", "SIBLING", in_education=True),
                   member("Lina Riyadi", "SIBLING")],
     "location": place("A", 0), "photos": {"HOUSE_OUTSIDE": 2, "HOUSE_INSIDE": 4}, "sktm": False,
     "consent": {"guardian_name": "Ani Rahayu", "relation": "Ibu", "allow_training_use": True},
     "visit": {"id": uid(), "assessor": "agus.wibowo", "filled_in": "SITE"}},
    {"key": "review-group", "school": "A", "student_nis": named["dewi"]["nis"], "status": "VERIFIED",
     "scenario": "score group 40-60 (review)", "nik": named["dewi"]["nik"], "family_card": kk(),
     "housing": "SHARED", "parent_status": "ONE", "has_social_aid": False,
     "household": [member("Dewi Lestari", "APPLICANT", in_education=True),
                   member("Sumiati", "MOTHER", "CONTRACT", 2400000),
                   member("Nenek Painem", "OTHER")],
     "location": place("A", 2), "photos": {"HOUSE_OUTSIDE": 1, "HOUSE_INSIDE": 3}, "sktm": True,
     "consent": {"guardian_name": "Sumiati", "relation": "Ibu", "allow_training_use": False}},
    {"key": "low-group", "school": "A", "student_nis": named["putri"]["nis"], "status": "REJECTED",
     "scenario": "score group below 40, rejected without a visit (a rejection never needs one)",
     "nik": named["putri"]["nik"], "family_card": kk(), "housing": "OWNED", "parent_status": "BOTH", "has_social_aid": False,
     "household": [member("Putri Ayu", "APPLICANT", in_education=True),
                   member("Bambang Setiawan", "FATHER", "PERMANENT", 4200000),
                   member("Rahmawati", "MOTHER", "PERMANENT", 2500000),
                   member("Adi Setiawan", "SIBLING")],
     "location": place("A", 3), "photos": {"HOUSE_OUTSIDE": 2, "HOUSE_INSIDE": 2}, "sktm": False,
     "consent": {"guardian_name": "Rahmawati", "relation": "Ibu", "allow_training_use": False},
     "random_visit": {"id": uid(), "assessor": "ratna.dewi", "note": "random low-score visit"}},
    {"key": "sibling-1", "school": "A", "student_nis": named["bagas"]["nis"], "status": "SURVEY",
     "scenario": "two siblings on one family card (same household_id); approved override HOUSING 3 -> 0",
     "nik": named["bagas"]["nik"], "family_card": pratama_kk, "housing": "SHARED", "parent_status": "BOTH",
     "has_social_aid": False, "household": pratama_household, "location": pratama_place,
     "photos": {"HOUSE_OUTSIDE": 2, "HOUSE_INSIDE": 3}, "sktm": False,
     "consent": {"guardian_name": "Hendra Pratama", "relation": "Ayah", "allow_training_use": True},
     "override": {"criterion": "HOUSING", "points": 0, "reason": "Keluarga ternyata menempati rumah milik sendiri yang diwariskan.",
                  "proposed_by": "agus.wibowo", "approved_by": "budi.santoso"},
     "visit": {"id": uid(), "assessor": "agus.wibowo", "filled_in": "EXCEL"}},
    {"key": "sibling-2", "school": "A", "student_nis": named["bima"]["nis"], "status": "SUBMITTED",
     "scenario": "second sibling on the same family card",
     "nik": named["bima"]["nik"], "family_card": pratama_kk, "housing": "SHARED", "parent_status": "BOTH",
     "has_social_aid": False,
     "household": [dict(m, relation="APPLICANT" if m["full_name"] == "Bima Pratama" else ("SIBLING" if m["full_name"] == "Bagas Pratama" else m["relation"])) for m in pratama_household],
     "location": pratama_place, "photos": {"HOUSE_OUTSIDE": 2, "HOUSE_INSIDE": 3}, "sktm": False,
     "consent": {"guardian_name": "Hendra Pratama", "relation": "Ayah", "allow_training_use": True}},
    {"key": "reopened", "school": "A", "student_nis": named["rizky"]["nis"], "status": "REVISION", "round": 2,
     "scenario": "rejected in round 1, reopening approved, now round 2 in REVISION; round 1 stays on record",
     "nik": named["rizky"]["nik"], "family_card": kk(), "housing": "RENTED", "parent_status": "ONE", "has_social_aid": False,
     "household": [member("Rizky Maulana", "APPLICANT", in_education=True),
                   member("Wahyu Maulana", "FATHER", "CONTRACT", 3600000),
                   member("Taufik Maulana", "SIBLING", in_education=True)],
     "location": place("A", 4), "photos": {"HOUSE_OUTSIDE": 1, "HOUSE_INSIDE": 2}, "sktm": False,
     "consent": {"guardian_name": "Wahyu Maulana", "relation": "Ayah", "allow_training_use": False},
     "rounds": [{"round": 1, "visit": {"id": uid(), "assessor": "agus.wibowo", "data_matches": False},
                 "decision": "REJECTED", "reason": "Data tidak sesuai saat dikunjungi"},
                {"round": 2, "reopen_reason": "Ayah kehilangan pekerjaan setelah kunjungan; keluarga membawa surat PHK.",
                 "proposed_by": "agus.wibowo", "approved_by": "budi.santoso"}]},
    {"key": "empty-nik", "school": "A", "student_nis": named["laras"]["nis"], "status": "SURVEYED",
     "status_note": "visited by ratna.dewi, found eligible", "scenario": "NIK left empty on the form and unknown in the student list: accepted, assessor confirms another way",
     "nik": None, "family_card": kk(), "housing": "RENTED", "parent_status": "ONE", "has_social_aid": True,
     "household": [member("Laras Wulandari", "APPLICANT", in_education=True),
                   member("Maya Wulandari", "MOTHER", "NONE", 1200000),
                   member("Dani Wulandari", "SIBLING")],
     "location": place("A", 5), "photos": {"HOUSE_OUTSIDE": 1, "HOUSE_INSIDE": 2}, "sktm": True,
     "consent": {"guardian_name": "Maya Wulandari", "relation": "Ibu", "allow_training_use": True}},
    {"key": "nik-differs", "school": "A", "student_nis": named["dimas"]["nis"], "status": "VERIFIED",
     "scenario": "family typed the father's NIK: differs from the student list, warns only",
     "nik": nik(SCHOOL_A["district_code"], date(1980, 4, 12), False, 9001), "family_card": kk(),
     "housing": "OWNED", "parent_status": "BOTH", "has_social_aid": False,
     "household": [member("Dimas Saputra", "APPLICANT", in_education=True),
                   member("Eko Saputra", "FATHER", "INFORMAL", 1900000),
                   member("Fitri Saputra", "MOTHER", "NONE"),
                   member("Wulan Saputra", "SIBLING", in_education=True)],
     "location": place("A", 6), "photos": {"HOUSE_OUTSIDE": 2, "HOUSE_INSIDE": 2}, "sktm": False,
     "consent": {"guardian_name": "Eko Saputra", "relation": "Ayah", "allow_training_use": False}},
    {"key": "nik-first", "school": "A", "student_nis": named["fajar"]["nis"], "status": "SUBMITTED",
     "scenario": "first of two applications with one NIK in the period: this one was sent first",
     "nik": named["fajar"]["nik"], "family_card": kk(), "housing": "SHARED", "parent_status": "BOTH", "has_social_aid": True,
     "household": [member("Fajar Nugroho", "APPLICANT", in_education=True),
                   member("Arif Nugroho", "FATHER", "INFORMAL", 2000000),
                   member("Sari Nugroho", "MOTHER", "INFORMAL", 600000),
                   member("Zahra Nugroho", "SIBLING", in_education=True)],
     "location": place("A", 7), "photos": {"HOUSE_OUTSIDE": 1, "HOUSE_INSIDE": 2}, "sktm": False,
     "consent": {"guardian_name": "Sari Nugroho", "relation": "Ibu", "allow_training_use": False}},
    {"key": "nik-second", "school": "A", "student_nis": named["gilang"]["nis"], "status": "DRAFT",
     "scenario": "typed Fajar's NIK by mistake; sending is refused with nik_used_in_period and the family is not told who used it",
     "nik": named["fajar"]["nik"], "family_card": kk(), "housing": "RENTED", "parent_status": "BOTH", "has_social_aid": False,
     "household": [member("Gilang Ramadhan", "APPLICANT", in_education=True),
                   member("Irfan Ramadhan", "FATHER", "CONTRACT", 2800000),
                   member("Tari Ramadhan", "MOTHER", "NONE")],
     "location": place("A", 0), "photos": {"HOUSE_OUTSIDE": 1, "HOUSE_INSIDE": 1}, "sktm": False,
     "consent": {"guardian_name": "Irfan Ramadhan", "relation": "Ayah", "allow_training_use": False},
     "expect_on_submit": "nik_used_in_period"},
    {"key": "eleventh-photo", "school": "A", "student_nis": named["hana"]["nis"], "status": "DRAFT",
     "scenario": "10 house photos (3 outside, 7 inside) plus one retake; the 11th new photo is refused",
     "nik": named["hana"]["nik"], "family_card": kk(), "housing": "RENTED", "parent_status": "BOTH", "has_social_aid": False,
     "household": [member("Hana Safitri", "APPLICANT", in_education=True),
                   member("Joko Safitri", "FATHER", "INFORMAL", 2200000),
                   member("Nur Safitri", "MOTHER", "INFORMAL", 500000)],
     "location": place("A", 1), "photos": {"HOUSE_OUTSIDE": 3, "HOUSE_INSIDE": 7}, "retakes": 1, "sktm": False,
     "consent": {"guardian_name": "Nur Safitri", "relation": "Ibu", "allow_training_use": True},
     "expect_on_upload": "evidence_limit_reached"},
    {"key": "position-refused", "school": "A", "student_nis": named["indah"]["nis"], "status": "SUBMITTED",
     "scenario": "phone position refused; pin placed by hand; refusal saved as a reading with its reason and shown as a hint",
     "nik": named["indah"]["nik"], "family_card": kk(), "housing": "SHARED", "parent_status": "NONE", "has_social_aid": True,
     "household": [member("Indah Permata", "APPLICANT", in_education=True),
                   member("Hendra Permata", "GUARDIAN", "INFORMAL", 1500000),
                   member("Wulan Permata", "OTHER", "INFORMAL", 700000)],
     "location": dict(place("A", 2, accuracy=None), source="FAMILY_MANUAL", refused_reason="PERMISSION_DENIED"),
     "photos": {"HOUSE_OUTSIDE": 1, "HOUSE_INSIDE": 2}, "sktm": True,
     "consent": {"guardian_name": "Hendra Permata", "relation": "Paman (wali)", "allow_training_use": False}},
    {"key": "missing-photo", "school": "A", "student_nis": named["joko"]["nis"], "status": "DRAFT",
     "scenario": "no inside photo; sending is refused and the missing item is named",
     "nik": named["joko"]["nik"], "family_card": kk(), "housing": "RENTED", "parent_status": "BOTH", "has_social_aid": False,
     "household": [member("Joko Susilo", "APPLICANT", in_education=True),
                   member("Bagus Susilo", "FATHER", "INFORMAL", 1800000),
                   member("Rina Susilo", "MOTHER", "NONE")],
     "location": place("A", 3), "photos": {"HOUSE_OUTSIDE": 2, "HOUSE_INSIDE": 0}, "sktm": False,
     "consent": {"guardian_name": "Rina Susilo", "relation": "Ibu", "allow_training_use": False},
     "expect_on_submit": "evidence_missing:HOUSE_INSIDE"},
    {"key": "no-visit-period", "school": "B", "student_nis": named["kadek"]["nis"], "status": "DECIDING",
     "scenario": "school B, survey rule NONE: score 60+ recommends a proposal, no SURVEY status",
     "nik": named["kadek"]["nik"], "family_card": kk(), "housing": "RENTED", "parent_status": "BOTH", "has_social_aid": True,
     "household": [member("Ni Kadek Ayu", "APPLICANT", in_education=True),
                   member("I Wayan Putra", "FATHER", "INFORMAL", 1500000),
                   member("Ni Wayan Lestari", "MOTHER", "INFORMAL", 500000),
                   member("I Komang Putra", "SIBLING", in_education=True)],
     "location": place("B", 0), "photos": {"HOUSE_OUTSIDE": 1, "HOUSE_INSIDE": 2}, "sktm": False,
     "consent": {"guardian_name": "Ni Wayan Lestari", "relation": "Ibu", "allow_training_use": False}},
    {"key": "school-b-other", "school": "B", "student_nis": named["made"]["nis"], "status": "SUBMITTED",
     "scenario": "school B case that school A must never see",
     "nik": named["made"]["nik"], "family_card": kk(), "housing": "OWNED", "parent_status": "BOTH", "has_social_aid": False,
     "household": [member("I Made Wirawan", "APPLICANT", in_education=True),
                   member("I Gede Surya", "FATHER", "PERMANENT", 3800000),
                   member("Ni Komang Sari", "MOTHER", "CONTRACT", 1500000)],
     "location": place("B", 1), "photos": {"HOUSE_OUTSIDE": 1, "HOUSE_INSIDE": 1}, "sktm": False,
     "consent": {"guardian_name": "Ni Komang Sari", "relation": "Ibu", "allow_training_use": False}},
]
for a in apps:
    a["id"] = uid()
    a["expected_score"] = str(score(a))
    if "override" in a:
        a["override"]["expected_final_score"] = str(score(a, {a["override"]["criterion"]: a["override"]["points"]}))
ref = next(a for a in apps if a["key"] == "reference")
assert ref["expected_score"] == "83.75", ref["expected_score"]
assert score(ref, {"HOUSING": 0}) == Decimal("68.75")
groups = {a["key"]: Decimal(a["expected_score"]) for a in apps}
assert groups["reference"] >= 60 and 40 <= groups["review-group"] < 60 and groups["low-group"] < 40, groups
dump("applications.json", {"note": "Fixed special cases. The seed adds random applicants from the seed number on top.",
                           "seed": SEED, "applications": apps})

# ---------- visit form from Excel, one defect per row ----------
visit_q = json.loads((OUT / "survey-questions.json").read_text(encoding="utf-8"))
wb = Workbook()
ws = wb.active
ws.title = "Kunjungan rumah"
ws.append(["ID kunjungan", "Nama siswa", "Alamat"] + [q["label"] for q in visit_q] + ["Data keluarga sesuai?", "Temuan", "Layak dibantu?", "Tanggal kunjungan"])
ws.append(["visit_id", "", ""] + [q["code"] for q in visit_q] + ["data_matches", "findings", "recommendation", "visited_at"])
ws.row_dimensions[2].hidden = True
for c in ws[1]:
    c.font = Font(bold=True)
bagas = next(a for a in apps if a["key"] == "sibling-1")
siti = ref
putri = next(a for a in apps if a["key"] == "low-group")
other_assessor_visit = putri["random_visit"]
rows = [
    ([bagas["visit"]["id"], "Bagas Pratama", bagas["location"]["address"], "Ya", 6, 2000000, "Buruh bangunan",
      "Menumpang", "Semen", "Kayu", "Seng", "Bersama", "", "Ya", "Sesuai", "Layak", date(2027, 1, 20)], "good row"),
    ([siti["visit"]["id"], "Siti Nurhaliza", siti["location"]["address"], "Ya", 5, 2400000, "Pedagang keliling",
      "Sewa", "Semen", "Kayuu", "Seng", "Sendiri", "", "Ya", "Sesuai", "Layak", date(2027, 1, 21)], "wrong choice: Kayuu"),
    ([uid(), "Dewi Lestari", "Jl. Kenanga No. 4", "Ya", "=2+1", 2400000, "Karyawan kontrak",
      "Menumpang", "Keramik", "Tembok", "Genteng", "Sendiri", "", "Ya", "Sesuai", "Tidak layak", date(2027, 1, 22)], "formula in a cell; also an unknown visit id"),
    ([bagas["visit"]["id"], "Bagas Pratama", bagas["location"]["address"], "Ya", 6, 17000000, "Buruh bangunan",
      "Menumpang", "Semen", "Kayu", "Seng", "Bersama", "", "Ya", "Sesuai", "Layak", date(2027, 1, 20)], "income ten times the declared one (and a second row for the same visit)"),
    ([other_assessor_visit["id"], "Putri Ayu", putri["location"]["address"], "Ya", 4, 6700000, "PNS",
      "Milik sendiri", "Keramik", "Tembok", "Genteng", "Sendiri", "", "Ya", "Sesuai", "Tidak layak", date(2027, 1, 23)], "visit assigned to someone else"),
]
for r, _ in rows:
    ws.append(r)
for i, q in enumerate(visit_q):
    if q["kind"] in ("CHOICE", "YES_NO"):
        opts = q["options"] or ["Ya", "Tidak"]
        dv = DataValidation(type="list", formula1='"' + ",".join(opts) + '"', allow_blank=True)
        ws.add_data_validation(dv)
        col = ws.cell(row=1, column=4 + i).column_letter
        dv.add(f"{col}3:{col}200")
wb.save(OUT / "visit-form-agus.wibowo.xlsx")
dump("visit-form-agus.wibowo.expected.json", {
    "downloaded_by": "agus.wibowo",
    "rows": [{"row": i + 3, "problem": p} for i, (_, p) in enumerate(rows)],
    "note": "The good row is the only one that can be ticked without a change. The server must refuse rows 4-7 even if the browser check is skipped."})

# ---------- last year's results (cleaned layout from the architecture document) ----------
WORK_FREE_TEXT = {"buruh harian": "INFORMAL", "buruh tani": "INFORMAL", "petani": "INFORMAL", "pedagang": "INFORMAL",
                  "ojek": "INFORMAL", "tukang": "INFORMAL", "karyawan kontrak": "CONTRACT", "honorer": "CONTRACT",
                  "pns": "PERMANENT", "karyawan tetap": "PERMANENT", "tidak bekerja": "NONE", "ibu rumah tangga": "NONE"}
with open(OUT / "work-categories.csv", "w", newline="", encoding="utf-8") as f:
    w = csv.writer(f)
    w.writerow(["free_text", "category"])
    w.writerows(sorted(WORK_FREE_TEXT.items()))

HOUSE = {"sewa": "RENTED", "menumpang": "SHARED", "milik sendiri": "OWNED"}
PAST_HEADERS = ["periode", "nomor_kasus", "penghasilan_orang_tua", "jumlah_anggota_rumah", "jarak_km", "anggota_sekolah",
                "pekerjaan", "status_rumah", "kip_pkh_kks", "orang_tua", "kecamatan", "hasil_kunjungan", "hasil_akhir", "alasan"]
past = []
for i in range(1, 121):
    people = rng.randint(3, 7)
    income = rng.choice([0, 400000, 800000, 1200000, 1500000, 1800000, 2200000, 2600000, 3200000, 4500000, 6000000])
    work = rng.choice(list(WORK_FREE_TEXT))
    ratio = income / people / FORMULA["poverty_line"]
    eligible = ratio < 1.4 or (ratio < 2.0 and rng.random() < 0.4)
    surveyed = rng.random() < 0.6
    approved = eligible if rng.random() < 0.85 else not eligible
    past.append({"periode": "2025/2026", "nomor_kasus": f"K25-{i:04d}", "penghasilan_orang_tua": income,
                 "jumlah_anggota_rumah": people, "jarak_km": "" if rng.random() < 0.1 else round(rng.uniform(0.5, 14), 1),
                 "anggota_sekolah": rng.randint(1, min(4, people)), "pekerjaan": work,
                 "status_rumah": rng.choice(list(HOUSE)), "kip_pkh_kks": rng.choice(["ya", "tidak"]),
                 "orang_tua": rng.choice(["lengkap", "salah satu", "tidak ada"]),
                 "kecamatan": rng.choice(["Kecamatan Contoh Utara", "99.01.01"]),
                 "hasil_kunjungan": ("layak" if eligible else "tidak layak") if surveyed else "",
                 "hasil_akhir": "diterima" if approved else "tidak diterima",
                 "alasan": "Sesuai hasil kunjungan" if surveyed else "Penghasilan di atas batas" if not approved else "Data lengkap"})
past[10]["periode"] = ""                       # row rejected: no period
past[20]["nomor_kasus"] = past[19]["nomor_kasus"]  # duplicate case number
past[30]["penghasilan_orang_tua"] = -500000    # impossible value
past[40]["jumlah_anggota_rumah"] = 0           # impossible value
past[50]["pekerjaan"] = "serabutan"            # free text not on the list yet
with open(OUT / "past-results-2025-2026.csv", "w", newline="", encoding="utf-8") as f:
    w = csv.DictWriter(f, fieldnames=PAST_HEADERS)
    w.writeheader()
    w.writerows(past)
dump("past-results-2025-2026.expected.json", [
    {"row": 12, "problem": "no period: rejected"}, {"row": 22, "problem": "duplicate case number: rejected"},
    {"row": 32, "problem": "negative income: rejected"}, {"row": 42, "problem": "household of 0: rejected"},
    {"row": 52, "problem": "free text 'serabutan' has no category: waits for the mapping list"}])

print("ok", {a["key"]: a["expected_score"] for a in apps})
