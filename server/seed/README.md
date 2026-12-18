# Mock school inputs

Everything the development plan says we need from the school, made up, so no milestone waits for it. Nothing here belongs to a real person: student and family card numbers and NIKs start with `99`, the schools have NPSN `99000001` and `99000002`, and the villages use codes in the fictional province `99`.

`data/` is produced by `generate_fixtures.py` (Python, needs `openpyxl`; only for regenerating). It is deterministic: seed `2027` always gives the same JSON and CSV files. The `.xlsx` files differ only in their saved-at time. `docker compose run --rm server seed` loads these files and adds random applicants from its own seed number on top.

## Mock now, real later: the same door

A real item must enter through the same function, with the same checks, as its mock. That is what makes the switch safe. The mock files never go to the school server; the seed refuses the `school` profile.

| Needed from the school | Before | Mock file | How the real one enters | What proves the door works |
| --- | --- | --- | --- | --- |
| Student list in Excel, with NIK if known | M2 | `students-sma-contoh-1.xlsx`, `students-smk-contoh-2.xlsx`, `students-bad-rows.xlsx` | Student import screen: `ExcelPreview` reads the file, then `POST /students/import` with plain rows | Every problem in `students-bad-rows.expected.json` is named in the preview and again by the server, and nothing is half loaded |
| Names of assessors and approvers | M2 | `staff.json` | Users screen and approval workflow screen | Adding a third role is refused; the disabled account loses access at the next request |
| Consent wording | M3 | [docs/consent.md](../../docs/consent.md), version `2027-01-v1` | A new consent text version on the settings screen | A family that agreed to v1 still shows v1 after v2 is published |
| Villages served | M3 | `villages.csv` (fictional codes) | `LoadRegions` from the official Kemendagri list, limited to the school's districts | The village picker and the distance hint work on both lists without a code change |
| Bathroom photo compulsory or not | M3 | Not compulsory (quick caption only) | `evidence_type` row on the settings screen | Changing it needs no new version of the app |
| Weights, thresholds, poverty line | M4 | `formula-v1.json` (the proposed weights, national poverty line) | The same formula file loaded by command, then approved | The reference family scores 83.75 with the mock; a real file with other numbers loads and is approved the same way |
| Last year's results | M4 | `past-results-2025-2026.csv`, `work-categories.csv` | The same comparison command, on the school's file saved as CSV | Every row in `past-results-2025-2026.expected.json` is rejected or held with its reason |
| Quota, survey rule | M5 | `periods.json`: school A quota 100, REQUIRED; school B quota 30, NONE | Period screen | A period with rule NONE never shows SURVEY or SURVEYED |
| Home visit questions | M5 | `survey-questions.json` (the defaults of `register_school`) | Settings for questions | The site form and the Excel form both change when a question is added |
| Public address, UPS, caretaker, keeper of the sealed master key | M6 | none: development runs on `localhost` with its own master key | Compose `school` profile and `secrets/master.key` | A backup restored on another machine with the sealed key opens one NIK |

## Special cases in `applications.json`

Each case names its scenario, the status it is seeded in, and its expected score from `formula-v1.json`. The required cases from CLAUDE.md map like this:

| Case from CLAUDE.md | Key | Expected |
| --- | --- | --- |
| Reference family | `reference` | 83.75 |
| A family in each score group | `reference`, `review-group`, `low-group` | 83.75, 52.50, 13.75 |
| Exactly on the survey threshold | `eleventh-photo` | 60.00, so it recommends a survey |
| Missing photo | `missing-photo` | sending refused, names `HOUSE_INSIDE` |
| No SKTM | `reference` and others | accepted, same score, no warning |
| Empty NIK | `empty-nik` | accepted |
| Attempt to give a third role | `staff.json` → `refused_role_attempt` | refused |
| NIK differs from the student list | `nik-differs` (the father's NIK) | warning only |
| Two applications with one NIK in the period | `nik-first`, `nik-second` | the second is refused, without naming the first |
| The 11th house photo | `eleventh-photo` | refused; a retake does not count |
| Two siblings on one family card | `sibling-1`, `sibling-2` | same `household_id` |
| Refused phone position | `position-refused` | pin by hand, refusal saved with its reason |
| Approved override | `sibling-1`, HOUSING 3 to 0 | 73.75 to 62.50; the calculated score stays visible |
| Rejected case that was reopened | `reopened` | round 2 in REVISION, round 1 kept |
| Period without home visits | school B, `no-visit-period` | no SURVEY status |
| Excel form with one good row, one wrong choice, one formula, one income ten times too high, one visit of someone else | `visit-form-agus.wibowo.xlsx` with `.expected.json` | only the good row can be ticked unchanged; the server refuses the rest even without the browser |
| Leak between schools | school B, `school-b-other` | invisible to school A |

Photos and SKTM files are not in `data/`. The seed draws them as placeholders with the word CONTOH across them, at the counts given in each case.
