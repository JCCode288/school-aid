# School financial aid system

A school decides which students receive financial aid. Applicants send their data and proof from a phone. Assessors check it, visit homes and propose a result in a backoffice. Approvers named in a workflow sign it. The system decides only whether aid is given, not how much.

**What the app is for.** Aid must reach the right students, and the school must stop running the process in Excel. Excel can be loaded in. It comes out only from the results page, and as the form for home visits. Build for choosing the right students first. Charts of improvement by household and area come in release 3; until then, only keep the data they need.

**Status (19 December 2026): phase 1 is built and runs on the mock data.** Server, web app, seed, Docker image and the first tests exist. Still open: browser flow tests, tests of every route with every role, offline shell, map file, retention jobs and the school-server drill. See "What is built" in `docs/development-plan.md`.

## Read first

- `docs/togaf-architecture.md`: the design and the reasons behind it. It wins over this file if they disagree.
- `docs/development-plan.md`: what to build now. **It covers phase 1 only.** If a task is in its "Not in phase 1" column, say so instead of building it.
- `docs/module-design.md`: functions, routes, events, screens and tests of every module. Read the section of a module before opening its code.
- `docs/erd.md`: drawings of all 42 tables, per module.
- `docs/database-schema.md`: the tested PostgreSQL scripts, in order.
- `docs/implementation-plan.md`: libraries, in-house parts, server and app design (state management included), edge cases, tests and order of work.
- `docs/consent.md`: the consent wording families agree to, and how it is versioned.
- `server/seed/README.md`: the mock school inputs and the door each real one comes through.

If a request contradicts the design, say so and ask before writing code. Update the design document in the same change when a decision changes.

## Stack

| Part | Choice |
| --- | --- |
| Server | Go, Echo, sqlx, pgx driver |
| Database | PostgreSQL 16 with PostGIS |
| Background jobs | River, stored in PostgreSQL |
| Files | SeaweedFS through the S3 protocol |
| App | React PWA, TypeScript, Vite, Google Maps JavaScript API, Tailwind 4 with shadcn/ui (Radix) components in `web/src/components/ui`, TanStack Query for server state |
| API contract | OpenAPI, **generated from the server's routes** (`server spec`) into `server/api/openapi.json`; the TypeScript types are generated from that file. The server refuses to start when a route and the file disagree about its right |
| Hosting | School server with Docker Compose; applicant app also on Firebase Hosting |

Do not add MinIO (its free server is archived), MongoDB, a graph database, an ORM or a separate service without a decision recorded in the design document.

## Layout

```text
compose.yaml             profiles: none/dev (database and files), stack, school
deploy/                  Caddyfile, backup script, SeaweedFS start script, map file folder
scripts/                 dev.ps1 and dev.sh (the same tasks), seed-local.ps1 and seed-local.sh
docs/
server/
  api/                   openapi.json, generated, committed
  cmd/server/            starts the program, connects the modules; commands serve, migrate, seed, formula, regions, key, spec
  migrations/            goose scripts, embedded in the binary, in order, never edited once applied
  seed/                  mock school inputs and their README; development only
  internal/
    platform/            database, files, messages, web
    contract/            small shared types and events, no logic
    caseflow/            order of the steps, application status, aid periods
    steps/               intake, scoring, review, survey, decision
    blocks/              identity, evidence, location, approval
    insight/             reports, need maps, suggestions; only reads
web/
  src/applicant/         phone pages
  src/backoffice/        assessor pages
  src/features/          one folder per module, used by both
  src/shared/            API client, common parts
```

Every module has the same four files: `domain.go` (rules and types), `service.go` (one function per use case, and the ports it needs), `store.go` (SQL through sqlx) and `handler.go` (Echo routes).

| Module | Owns these tables |
| --- | --- |
| `caseflow` | aid_period, application_event, school_event |
| `intake` | application, household_member, consent, consent_text, application_snapshot |
| `scoring` | rubric, rubric_criterion, criterion_band, assessment, assessment_score, score_override |
| `review` | check_result, step_policy |
| `survey` | survey, survey_question |
| `decision` | decision |
| `identity` | school, user_account, role, role_permission, user_role, user_session, attempt, student, installation, encryption_key |
| `evidence` | evidence_type, document |
| `location` | region, home_location, location_reading, area_index |
| `approval` | approval_workflow, approval_step, approval_step_user, approval_request, approval_vote |
| `insight` | import_batch, import_row, case_feature, case_outcome, suggestion_model, suggestion |

Prepared read-only views that cross modules (script 9): `case_queue` (the assessor's queue), `application_access` (who may reach an application: owner, assigned visitors, period rules), `declared_facts` (what the family declared, for visits) and `approval_inbox` (requests with what an approver needs). A building block checks reach through `application_access`, never by reading a step's table. The application's own routes (`POST /applications`, `submit`, `status`) sit in `caseflow`, because only it changes status.

## Architecture rules

1. Calls go down only: `caseflow` to `steps`, `steps` to `blocks`, all to `platform`. Never sideways or up. A module never imports another or reads its tables. It declares a small interface for what it needs; `cmd/server` connects them. News for a module beside or above goes out as an event, handled in the same transaction.
2. Lists that combine modules, such as the assessor's queue, read prepared read-only views.
3. Only `caseflow` knows the order of the steps and changes the status of an application. A step reports that it has finished and its outcome, nothing more. Adding, moving or skipping a step must not change another step.
4. Handlers hold no rules. Stores hold no decisions. Domain code touches no database, network or clock.
5. Each request is one transaction, limited to one school: `SET LOCAL ROLE aid_app` and `SET LOCAL app.school_id`. Never query outside it, except during first-time setup.
6. Score criteria and evidence checks are strategies. A rule, a model or a person can answer the same check.
7. File storage is an adapter. Business code never knows which one is used.

## Rules that must not be broken

- Every key is a UUID v4. Phones may create it.
- Every table a school owns has `school_id` and a row-level security policy. Every primary key, unique key and foreign key starts with `school_id`, so large tables can be split by school later. Never add a unique key without it.
- Large tables are split by school, not by year. See Growing to billions of rows in the architecture document.
- Original files, form answers, GPS readings and checks are never changed or deleted. Add a row instead.
- Kinds of evidence, limits, captions, approvers, weights and the survey rule are settings. Never write one of them into the code, on the server or in the app.
- The starting limits are 10 house photos per applicant, outside and inside together, and 1 SKTM as a photo or PDF. A retake does not count.
- The SKTM is optional. A form without it can be sent, scores the same, and shows no warning to the family. Only the setting `required_evidence` of an aid period can make it compulsory.
- Who the applicant is comes from several clues together: student number, name, NIK and family card number. Use the view `identity_match`. An empty NIK is accepted, a NIK that differs from the student list only warns, and an assessor confirms the person before recommending a result. Never reject or link an applicant by NIK alone.
- A NIK is stored four ways at once or not at all: encrypted (`nik_enc`), with its key (`nik_key_id`), as a keyed hash (`nik_hmac`) and as its last 4 digits. The encrypted value is tied to its school, table, row and column. Only `SealNIK` and `OpenNIK` in `identity` handle it.
- Show the last 4 digits. Opening a full NIK needs a reason and writes a `VIEW` row to `application_event`. Never put a readable NIK or KK number in an address, a saved form (`application_snapshot`), an event, a log or an error.
- One NIK can be in only one sent application per period. The unique index `one_nik_per_period_idx` decides; the check in the form only helps. Never replace it with a Bloom filter or a check in code. Do not tell a family who used the NIK.
- The KK number is kept only as a keyed hash.
- Keys live in `encryption_key`, locked by the master key of the deployment. The master key comes from a file, never from the database, the repository, `.env` or a log. The server refuses to start without the right one. Never delete a key; retire it.
- Rights are rows: a person has roles, a role has rights, a right has a reach (`OWN`, `ASSIGNED`, `SCHOOL`). Ask for a right, for example `CASE_CHECK`, and never for the name of a role, in Go or in React.
- Phase 1 has two seeded roles, `APPLICANT` and `ASSESSOR`. Adding a user offers only these, from `GET /roles`; students get `APPLICANT` when the list is loaded. The server's database login cannot write to `role` or `role_permission`. Build no screen for them, but do not write code that assumes there are only two.
- Every route names the right it needs, or is marked public (only sign-in and first setup). Read the rights from the view `user_right` on each request; the token holds only the person and the school. Put the reach in the SQL `WHERE`, and answer "not found" for a record outside it.
- The app hides what a person cannot use, from the rights in `GET /me`. That is not protection. Keep the test that calls every route with every role and compares the answers with the matrix.
- A new right is a new value in the check on `role_permission`, added in a migration together with the route that uses it. Approving is not a right: the workflow names its people.
- Aid cannot be proposed before the home visit when the aid period's `survey_rule` is `REQUIRED`.
- The browser never reaches the file storage. Files go in and out through the Go server, which checks the `Authorization` header and the user's right to that file. Never create direct or presigned storage links, and never put a token in an address. In the app, show files only with the shared `SecureFile` component.
- Photos are stored exactly as received. Never resize or compress an original.
- A student has at most one open application. After a rejection, only an approved reopening continues it, as a new round.
- A decision, score override, new formula or reopening takes effect only after its workflow agrees.
- Parents' or guardian's income drives the score. Distance and area need are saved and shown as hints, with no weight until a formula version gives them one.
- Automation may pass a case forward. A person signs every rejection and the final list.
- Excel goes in (student list, past results) and comes out in two places only: the results page, built from the view `result_list`, and the home visit form. Never add an export, download or copy button anywhere else. Record every download in `application_event`.
- The home visit form has one definition, the table `survey_question`. The site and the Excel file are both built from it, and both save through the same function. Never write a question into the code.
- The Excel form holds only the visits assigned to the person who downloads it, without scores or family card numbers. Each row carries the id of its visit. It never overwrites a recorded visit.
- **Excel input is never trusted.** The browser reads the file with the shared `ExcelPreview` component, checks every cell, and shows declared and found side by side. The assessor must look at each visit and tick "Sudah saya periksa". Never add a "tick all" button for visits, and remove the tick when an answer changes. Only ticked visits are sent, as plain data to `POST /visits/checked`; the file itself is never sent to the server.
- The browser check is help, not protection. The server repeats every check, and the database refuses an Excel visit without `checked_by` and `checked_at`. Keep a test that sends bad data straight to the server.
- Never log names, addresses, exact positions, NIK or KK numbers. The results file holds only student number, name, class, result, reason and date, nothing more. Google receives only the map area being viewed, the pin coordinates and the device address, never a name or other data. The key is the setting `AID_GOOGLE_MAPS_KEY` in `.env`, never in the repository; the browser gets it from `GET /map-config` after sign-in.
- Every application gets a `household_id` from the database. Never set or change it in code; yearly charts depend on it.

The database already enforces most of these. Do not work around a refusal; find out which rule it protects.

## Theming

- For developers only; the app has one look, red maroon, and no screen changes it.
- Colors, radius, font scale and density are CSS variables in `web/src/theme/theme.css`; shadcn tokens (`--primary`, `--muted`, ...) are aliases of them. Change a look there, never in a component.
- `data-layout="phone"` and `data-layout="office"` set sizes.
- Use the shadcn components through `web/src/shared/ui/kit.tsx`; its text and error handling stay Indonesian.

## Spacing

- Tailwind removes every default margin, so spacing comes from the container: `flex flex-col gap-*` on pages, sections, forms and cards (`form`, `fieldset` and `section` already do this in `theme.css`). Do not space children with margins of their own.
- Wrap every table in `<div className="overflow-x-auto">`, so a wide table scrolls inside its box and never widens the page.
- `web/e2e/screens.e2e.ts` saves a full-page screenshot of every screen into `web/test-results/screens/` and fails when two stacked blocks touch or the page is wider than the screen. Look at the screenshots after a UI change; the check does not see everything.

## Language

**Everything a user sees is in Indonesian.** That covers screens, buttons, hints, error messages, e-mails, the results file and the labels stored as settings. Code, table names, API fields, comments and commit messages stay in English.

- Write plain, polite Indonesian that a parent can follow on a phone. Use "Anda". Avoid English words where a common Indonesian word exists.
- Keep all texts of the app in `web/src/shared/text/id.ts`. Do not write a text directly in a component.
- The server answers with an error code, for example `second_open_application`. The app turns the code into an Indonesian message. Never show an English database or server message to a user.
- Dates: `18 Desember 2026`. Times in the school's time zone, for example `14.30 WIB`. Money: `Rp2.400.000`. Decimals with a comma: `83,75`.

Use the same word everywhere:

| In the code | On the screen |
| --- | --- |
| applicant | Pemohon |
| assessor | Petugas penilai |
| role, right | Peran, hak akses |
| approver | Penyetuju |
| aid period | Periode bantuan |
| identity check | Pemeriksaan identitas |
| evidence | Bukti |
| home visit, survey | Kunjungan rumah |
| home visit form | Formulir kunjungan rumah |
| Excel preview | Pratinjau data Excel |
| checked by the assessor | Sudah saya periksa |
| send checked visits | Kirim yang sudah diperiksa |
| score | Skor |
| override | Penyesuaian skor |
| reopen | Buka kembali pengajuan |

| Status | Pemohon sees |
| --- | --- |
| DRAFT | Draf, belum dikirim |
| SUBMITTED | Terkirim |
| REVISION | Perlu diperbaiki |
| VERIFIED, SURVEYED | Sedang diperiksa |
| SURVEY | Kunjungan rumah dijadwalkan |
| DECIDING | Menunggu keputusan |
| APPROVED | Diterima |
| REJECTED | Tidak diterima |
| WITHDRAWN | Dibatalkan |

## Mock data

**Development uses only mock data that we make ourselves.** Never ask for, copy or load data of real students or families, and never put a real photo, SKTM or card in the repository or in a test.

- One command fills an empty development database: `docker compose run --rm server seed`. The same seed number always gives the same data.
- Names, addresses and income look Indonesian and believable, but belong to nobody. Student and family card numbers start with `99`, so anyone can see they are not real.
- Photos and SKTM files are drawn placeholders with the word CONTOH across them.
- Make two schools, so that a leak between schools shows up.
- Always include these cases: the reference family with score 83.75; a family in each score group; a missing photo; a family without an SKTM; an empty NIK; an attempt to give a third role; a NIK that differs from the student list; two applications with one NIK in the same period; the 11th house photo; two siblings on one family card; a refused phone position; an approved override; a rejected case that was reopened; a period without home visits; an Excel form with one good row, one wrong choice, one formula, one income ten times too high and one visit of someone else.
- The seed command refuses to run with the `school` profile, and mock accounts never exist on the school's server.

## Code style

- Let names carry the meaning. Write a comment only for a reason the code cannot show.
- Small functions that do one thing. Early returns instead of nesting.
- Return errors with a message an applicant or assessor can act on. Keep technical detail in the log.
- No commented-out code, no unused options "for later", no helper used only once unless it makes the caller clearer.
- Use the words of the design: application, applicant, assessor, evidence, check, rubric, override, workflow, round.

## Tests

- Every domain rule has a plain unit test.
- Every store is tested against a real PostgreSQL with the real migrations. Do not mock the database.
- Keep a test that fails if one module imports another.
- Keep a test that reads and writes as school A and proves school B stays invisible.
- Reference score: income Rp 480,000 per person against a poverty line of Rp 669,235, two children in education, informal work, rented house, KIP holder, both parents living. Expected score: **83.75**.

## Commands

Development runs the Go server and the web app on your machine, and only the database and file storage in Docker. Run from the repository root.

| Task | Command |
| --- | --- |
| First time: `.env` with random passwords, a development master key, web packages | `.\scripts\dev.ps1 setup` |
| Linux or macOS | every task above as `scripts/dev.sh <task>` (for example `scripts/dev.sh dev`) |
| Start the database and file storage | `.\scripts\dev.ps1 up` |
| Apply database scripts | `.\scripts\dev.ps1 migrate` |
| Fill an empty database with mock data | `.\scripts\dev.ps1 seed` |
| Reset, migrate and seed in one go | `.\scripts\seed-local.ps1` (`scripts/seed-local.sh`) |
| Run the server / the app | `.\scripts\dev.ps1 server` / `.\scripts\dev.ps1 web` |
| Everything for development | `.\scripts\dev.ps1 dev` |
| Regenerate the OpenAPI file and the app's types | `.\scripts\dev.ps1 spec` |
| Format, vet, build, spec up to date | `.\scripts\dev.ps1 check` |
| Server tests / app tests | `cd server && go test ./...` / `cd web && npm test` |
| Run the built images like the school server, over http | `.\scripts\dev.ps1 stack` |
| End-to-end tests against that stack | `.\scripts\dev.ps1 e2e` |
| Dump the database, restore to a scratch copy, compare row counts | `.\scripts\dev.ps1 drill` |
| Start on the school server | `docker compose --profile school up -d` |
| Deploy | push to `main`; GitHub Actions tests, then runs `deploy/deploy.sh` on the VM (`docs/deployment.md`) |

Services: `db`, `files`, `migrate` and `server` (`stack` and `school`), `proxy` and `backup` (`school` only). `docker compose run --rm server seed` loads the mock data inside the stack.

Passwords live in `.env` and the master key in `secrets/master.key`; neither is ever committed. Development uses a master key of its own. Port 5432 can be blocked on Windows: set `AID_DB_PORT` in `.env` (the setup leaves 5432; this machine uses 55432).

The server logs in as `aid_server`, which can only `SET ROLE aid_app` and work River's job tables (`aid_jobs`). Migrations run as the owner `aid_owner`. `server migrate` creates `aid_server` with `AID_SERVER_DB_PASSWORD`.

## Git

- Everything is merged into `development`. Branch from `development`, never commit to it directly.
- Branch name: `<type>/<module or change>`, for example `feat/intake-nik-check`, `fix/evidence-photo-limit`, `docs/consent-text`.
- Types: `feat`, `fix`, `docs`, `refactor`, `test`, `chore`.
- Commit message: the branch name on the first line, then one line per change, indented with a tab:

```text
feat/intake-nik-check
	-feat: refuse a NIK already sent in the same period
	-test: two submits with one NIK at the same moment
```

## When adding something

- **New kind of photo or file:** add it on the settings screen (a row in `evidence_type`), then its code to the period's `required_evidence`. No code and no migration.
- **New step:** a folder under `steps/` that follows the `Step` interface, then its place in the list in `caseflow`.
- **New automatic check:** write a strategy that saves a `check_result` with its version. Start at level `ASSIST`. Move it to `AUTO` only with a named approver and the agreement figures from `analytics.check_agreement`.
- **New score criterion:** add its code, save its input in `case_feature` first, and give it weight only through an approved formula version.
- **New table owned by a school:** follow script 7 in the schema document for `school_id`, keys and policy, and add the table to the list used for moving a school.


