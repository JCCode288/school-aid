# Implementation plan

How phase 1 is built: the libraries, what is written in-house, how the server and the app are put together, the edge cases and where each is handled, the tests, and the order of work. The scope is the [Development plan](development-plan.md); the rules are in CLAUDE.md and the [TOGAF architecture](togaf-architecture.md). Written 18 December 2026.

## How choices were made

1. **Use a library when it removes a hard problem.** Examples: parsing Excel, TOTP, job queues, map rendering, request caching.
2. **Write it in-house when it is small, or when it carries one of our rules.** Examples: the rights check, error codes, Indonesian formatting, the Excel preview checks, the status machine. A rule in someone else's code is a rule we can't see or test.
3. **Prefer one dependency that covers several needs.** For example, OpenAPI generates the types, validates requests and lists the rights per route.
4. **No library for a problem we don't have.** At about 1,000 students, a queue of 500 rows needs no virtual scrolling and no global store.

Each library's version is pinned when it is added. Its current documentation is checked at that moment (context7), and the CI build fails if generated code differs from what is committed.

## Backend choices

| Need | Choice | Why this one | Edge cases it covers |
| --- | --- | --- | --- |
| HTTP | Echo v4 (fixed by the stack) | — | Body size limit per route, recover from panics |
| API contract | One `api/openapi.yaml`; **oapi-codegen** with `echo-server` + `strict-server` + `embedded-spec` | Typed handlers, so nothing is written by hand from the spec. The embedded spec is read at startup for rights and validation | A route missing from the spec cannot compile |
| Request validation | oapi-codegen `OapiRequestValidator` echo middleware | The strict server does not validate by itself (stated in its docs) | Wrong types, missing fields, unknown enum values are refused before the handler |
| Rights per route | In-house: an `x-permission` key on each operation (or `x-public: true`), read from the embedded spec at startup | The matrix test and the server read the same source | The server refuses to start if any operation names neither |
| Database access | sqlx on `pgx/v5/stdlib`, the database/sql pool opened from a `pgxpool` | sqlx is fixed. One pgx pool also serves River | `*pgconn.PgError` reaches us with its code and constraint name |
| Migrations | **goose**, SQL files embedded in the binary, run by `server migrate` with the owner login (never `aid_app`) | Plain SQL files, `StatementBegin/End` for `DO $$` blocks, version table | A migration that is already applied is never edited; CI checks the files' hashes against a lock list |
| Jobs | **River**: `riverpgxv5` client that works jobs on the pgx pool; `riverdatabasesql` client only to `InsertTx` on the request's `*sql.Tx` | A job is enqueued atomically with the request (River docs: not worked until commit, gone on rollback) | A job carries `school_id`; its worker opens its own transaction with `SET LOCAL ROLE aid_app` and that school. River's migrations are copied into a goose file, so one tool owns the order |
| Decimals | `shopspring/decimal` in scoring | Weights like 33.33 × 3/4 are not exact in integers or floats | Band edges compare exactly; `numeric(5,2)` round-trips as a string |
| Passwords | `golang.org/x/crypto/argon2` (argon2id), PHC string, in-house wrapper | Standard library family, no extra service | Constant-time compare; parameters stored per hash so they can be raised later |
| Sign-in token | `golang-jwt/jwt/v5`, HS256, 15 minutes, key derived by HKDF from the master key | Small, widely used | The claims hold user, school and session id only. Each request also checks that the session is not revoked and the account is active |
| Renewal | In-house: random 32-byte token in a `__Host-` cookie (HttpOnly, Secure, SameSite=Strict), stored hashed in `user_session`, rotated on each use | A few lines; a library would add more than it saves | Reuse of an old token revokes the whole session family. Sign-out revokes at once |
| Second factor | `pquerna/otp` (TOTP); secret sealed with the `SECOND_FACTOR` key; 10 recovery codes stored hashed | The common Go TOTP library | Clock drift of ±1 step; a code can't be used twice (last used step is stored) |
| Limits on tries | In-house table `attempt (school_id, action, subject_hmac, window_start, count)` | Works across several server copies without Redis | Sign-in: 5 per 15 minutes per login, 30 per IP. NIK check: 10 per hour per application. A River job clears old rows |
| Encryption | Go standard library (AES-256-GCM, HMAC-SHA-256, HKDF), in `platform/crypto` | No dependency needed | Additional data = school, table, row, column, so a copied value fails to open. A wrong master key stops startup |
| File storage | `aws-sdk-go-v2` S3 client, path-style, endpoint from config | Same code for SeaweedFS and any cloud S3 | Upload is written to a temp file while hashing, then put. A seekable body makes the SDK's retries safe |
| Image previews | `disintegration/imaging` (pure Go) + `golang.org/x/image/webp` | No cgo, so one static binary | EXIF orientation is applied. Image size is checked with `DecodeConfig` before decoding (no huge-image bombs). PDFs get an icon in phase 1 |
| Excel out | **excelize** | Drop-down lists, hidden rows, protected cells, text cells | Visit IDs sit in a hidden code row; NIS and NIK cells are text, so Excel does not round them |
| Logging | `log/slog` with an in-house handler that drops attributes not on an allow list | Names, NIK, addresses and positions can't be logged by accident | Logs carry the route template, never the URL with ids and query |
| Time | Standard library with `import _ "time/tzdata"` | A small container has no zone files; WIB, WITA and WIT would silently become UTC | The domain receives a clock, so tests fix the time |
| Config | Standard library `os.Getenv` in one `config.go` | About 15 settings; no library needed | Missing required settings stop startup with a clear list |

## Frontend choices

| Need | Choice | Why this one | Edge cases it covers |
| --- | --- | --- | --- |
| Build | Vite + React + TypeScript (fixed) | — | — |
| API types | **openapi-typescript** (generated `paths`) | Types only, no runtime cost | A changed API breaks the build, not the user |
| API calls | **openapi-fetch** with one middleware | Small, typed, middleware for the header and renewal | See "API client" below |
| Server state | **TanStack Query** through **openapi-react-query** | Caching, retries, refetch, invalidation and loading states come for free; hooks are typed from the spec | Stale data after a mutation is refreshed by invalidating the case's queries |
| Client state | No global store. React context for the session; `useReducer` for the Excel preview; URL search parameters for queue filters | After server state is in TanStack Query, what is left is small. Redux or Zustand would add a second source of truth | Back button and shared links keep the queue filters |
| Forms | **react-hook-form**, rules written once in `shared/rules.ts` | Handles one-question screens and dynamic survey questions with few re-renders | Server field errors are mapped onto fields with `setError` |
| Routing | React Router, with lazy routes for the applicant and backoffice parts | A phone never downloads backoffice code, SheetJS or the visit form | Unknown route goes to a page in Indonesian |
| Excel in | **SheetJS** from its CDN tarball (`xlsx-0.20.3`), parsed in a Web Worker | Reads values and formulas (`cell.f`), dates and hidden rows. The npm registry copy is stale at 0.18.5, so install from the CDN as its docs say | A large list does not freeze the page. Formulas, macros (`.xlsm`, `vbaraw`), unknown columns and extra sheets are flagged, never run |
| Map | **Google Maps JavaScript API** through `@googlemaps/js-api-loader`; the key is a server setting delivered by `GET /map-config` | Building and hosting our own map file was too big a task for phase 1; Google also gives the assessor a satellite view | Without a key or without internet, the pin step shows typed coordinates. Google receives the map area being viewed and the device address, never a name or any other data |
| QR for TOTP setup | `qrcode` (renders the otpauth URI in the browser) | Tiny | The secret never leaves memory |
| Installable app | **vite-plugin-pwa**, precache static files only | Installs from the browser | `/api` and `/files` are never cached; a new version asks to reload |
| Styling | Tailwind 4 with shadcn/ui (Radix) components; every colour, radius, size and density is a CSS variable in `web/src/theme/theme.css`; Lexend is bundled with the app | No UI kit to fight; the design already has every component | No Google Fonts request from a family's phone |
| Dialogs | Native `<dialog>` | Focus trapping and Escape are built in | — |
| Indonesian texts | In-house `shared/text/id.ts`, typed keys | Required by CLAUDE.md | Every error code has a message; a missing one fails `tsc` |
| Formatting | In-house `shared/format.ts` on `Intl` | `Intl` gives "Rp 2.400.000" with a space and no WIB abbreviation; both need a small wrapper | `Rp2.400.000`, `18 Desember 2026`, `14.30 WIB/WITA/WIT`, `83,75` |

## Server design

### One request

Middleware, in order:

1. Request id → recover → access log (route template, status, time; no ids or bodies).
2. Security headers. API answers carry `Cache-Control: no-store`.
3. Body limit: 1 MB, or 26 MB on upload routes.
4. **Authenticate**: read the Bearer token. Public operations skip this.
5. **Transaction**:
   - `BEGIN`, then `SET LOCAL ROLE aid_app`, then `select set_config('app.school_id', $1, true)`. `SET LOCAL` cannot take a parameter, so `set_config` is used.
   - The `*sqlx.Tx` goes into the context.
6. **Session and rights**:
   - One query: is the session live, is the account active, and which rights does it have (`user_right`).
   - Missing session, or missing right named by `x-permission` → `401` or `403` with a code.
7. OpenAPI request validation.
8. Handler → service → stores.
   - Events run on the in-process bus, inside the same transaction.
   - River jobs are added with `InsertTx`.
9. **Commit, then write the response.** JSON responses are buffered, so a client never sees success for a rolled-back change. File downloads write their `VIEW` row, commit early through `db.CommitNow(ctx)`, then stream.

Public operations:
- `POST /setup` uses `register_school`.
- `POST /auth/login`, `POST /auth/refresh` and `POST /auth/first-login` find the school by its `slug` (the `school` table is readable by all), then set it.
- `GET /health`.

### Reach in SQL

A store method receives a `Reach{Kind, UserID}` from the service and adds the clause itself:
- `OWN`: `a.student_id = (select id from student where user_id = $u)`.
- `ASSIGNED`: an `EXISTS` on `survey.surveyor_id = $u`.
- `SCHOOL`: nothing extra, because RLS already limits rows to the school.

No rows means `404 not_found`, never `403`.

### Errors

- The domain returns typed errors with a code.
- Stores turn `*pgconn.PgError` into codes, keyed by constraint name, for example:

| Database error | Code |
| --- | --- |
| `23505` on `one_nik_per_period_idx` | `nik_used_in_period` |
| `23505` on `one_open_application_idx` | `second_open_application` |
| `P0001` with a `HINT` code (script 9) | that code |
| `40001` serialization failure | retried once by the transaction middleware |
| Anything else | `internal_error`, logged with the request id |

- Every code is an enum in the OpenAPI spec, so the app must have a message for each.

### Writes that can be retried

- **New records** get a UUID made by the app: applications, documents, location readings and visits.
  - A repeated `POST` with the same id returns the existing record.
  - The same id with a different body → `409 id_reused`.
- **Updates** carry `lock_version`. If someone else changed the record first → `409 stale_version`, with the current record attached.

### Status changes

- `caseflow/domain.go` holds the transition table from the module design. It is tested row by row, and every pair not in it is tested to be refused.
- `SetStatus` runs `UPDATE … WHERE id=$1 AND status=$from AND lock_version=$v`, then writes the `application_event` row in the same transaction.

### Files

**Upload:**
1. Read one multipart part through a 25 MB limit into a temp file, hashing as it goes.
2. Check the type from the bytes, not the name:
   - JPEG, PNG, WebP and PDF are accepted.
   - HEIC → `heic_not_supported`.
3. Put the object at `{school}/{application}/{document}`.
4. Insert the row.
5. Enqueue the preview job.

If the transaction then fails, the object is left with no row. A daily River job deletes objects older than one day that have no row.

**Download:**
1. `GET /files/{id}` checks reach.
2. A full file (not `?size=preview`) writes a `VIEW` row.
3. The response is streamed with `Cache-Control: no-store, private`.

### Excel out

- **Visit form:** for the downloading person's assigned visits only.
  - Row 1 holds the labels; row 2 is hidden and holds the question codes and `visit_id`.
  - Drop-down lists come from `survey_question`.
  - ID and name columns are protected.
- **Results file:** from `result_list` only.
- Each download writes its history row.

## App design

### Layout

- `src/applicant/` and `src/backoffice/` hold only page layouts.
- Each module has a folder in `src/features/<module>/` with its screens, hooks and query keys.
- `src/shared/` holds:
  - `api/`: client, middleware, generated types;
  - `ui/`: Button, Field, RadioCards, Stepper, Dialog, Toast, SecureFile, MapPin, ExcelPreview;
  - `text/id.ts`, `format.ts` and `rules.ts`.

### State, layer by layer

| State | Where it lives | Rule |
| --- | --- | --- |
| Data from the server (application, queue, case, me) | TanStack Query cache | Never copied into another store. Mutations invalidate the affected keys |
| Session (access token, renewal in progress) | A module-level token store plus a small React context for "signed in / out" | The token is never written to `localStorage`, `sessionStorage` or a cookie readable by scripts |
| Rights | The `GET /me` query; `useCan('CASE_CHECK')` reads it | Only hides things; the server decides |
| A screen of the form | react-hook-form, saved to the server on "Simpan dan lanjut" | Nothing personal is kept in browser storage, because school computers and family phones are shared |
| Queue filters, sort and page | URL search parameters | Back button and shared links work |
| Excel preview rows, edits and ticks | `useReducer` with a pure reducer | Editing a cell removes that row's tick. There is no "tick all" action in the reducer, so none can be wired to a button |
| Uploads in progress | `useUploadQueue` hook | Two at a time; each keeps its document UUID for retries |
| Small UI state | `useState` | — |

### API client

- The `onRequest` middleware adds `Authorization`. It keeps a copy of the request body so the request can be sent again after a renewal.
- On a `401` with code `token_expired`, one shared renewal promise runs. Every request waiting on it is sent again once.
  - If renewal fails, the session is cleared and the person goes to the sign-in screen with a note.
  - A `BroadcastChannel` tells the other tabs to sign out too.
- TanStack Query defaults:
  - `GET`: 3 retries with backoff, but none on `4xx`;
  - mutations: no automatic retry, except the idempotent uploads;
  - `staleTime` 30 seconds; the queue refetches on window focus.
- `navigator.onLine` together with failed fetches shows a "Tidak ada sambungan" banner. A draft is never lost, because each step is saved on the server before moving on.

### `SecureFile`

1. Fetch through the client.
2. Turn the response into a blob, then into an object URL.
3. Revoke the URL when the component unmounts.

Behaviour:
- Previews load only when scrolled into view (IntersectionObserver).
- At most 4 load at once.
- They are kept in a small in-memory LRU cache (50 previews), so scrolling back does not download again.
- The full file loads only on tap.

### Photos and position

- Each album uses `<input type="file" accept="image/jpeg,image/png,image/webp" capture="environment" multiple>`. The phone's position is read with `getCurrentPosition({enableHighAccuracy: true, timeout: 15000, maximumAge: 0})` when the picker opens.
  - If the position is refused or times out, that is saved as a reading with its reason. The photo is still accepted.
- Uploads go through `XMLHttpRequest`, because `fetch` has no upload progress and families on a weak signal need to see it.
  - A failed upload is retried with the same UUID.
  - Leaving the page while an upload runs asks first.
- Limits come from `GET /periods/{id}/form`. The app stops at the limit and explains why, and the server checks again.

### `ExcelPreview`

```ts
type Column = { code: string; label: string; check: (value: unknown, row: Row) => Problem | null };
<ExcelPreview columns={columns} mode="tick-each" | "confirm-all" onSend={(rows) => …} />
```

1. The Web Worker reads the first sheet with SheetJS.
   - The columns' codes come from the hidden row 2 for visits, or from header labels for the student list.
2. It returns plain cells plus flags:
   - formula, macro, unknown column, extra sheet;
   - more than 2,000 rows or 5 MB.
3. The same `rules.ts` checks run as on the site form, so the site and the preview agree.
4. Red rows can't be ticked; yellow rows need a look. Grey rows are left out with the reason:
   - already recorded;
   - assigned to someone else;
   - a second row for the same visit.
5. Mode `tick-each` is for visits, `confirm-all` for the student list, which shows problem rows first.

The checks are tested against the seed files `visit-form-agus.wibowo.xlsx` and `students-bad-rows.xlsx` with their `.expected.json`.

### Map

- `MapPin` loads Google Maps lazily after reading `/map-config`; a failed load or a missing key shows typed coordinates instead. The assessor's view is read-only, in satellite with the map-type switch.
- The applicant drags the pin; the assessor's view is read-only.
- Swapped or impossible coordinates are refused in `rules.ts` and again by the server.
- The "Buka di Google Maps" link holds only the coordinates. The content security policy names Google's domains only when a key is set.

### Accessibility and phones

- Targets are at least 48 px, text at least 18 px on the applicant side, and the keyboard type matches the field (`inputmode=numeric` for NIK and money).
- Playwright runs the applicant flow on a small Android viewport and an iPhone viewport, with axe checks on every screen.
- The bundle budget for the applicant entry is 200 KB gzipped, checked in CI. The Google Maps script is loaded only on the map step.

## Edge cases and where they are handled

| Case | Handled in | Test |
| --- | --- | --- |
| Two applications with one NIK sent at the same moment | Unique index; code `nik_used_in_period`; message does not name the other family | Two concurrent submits in a store test |
| A student opens a second application | `one_open_application_idx` → `second_open_application` | Store test |
| Two assessors save the same case | `lock_version` → `409 stale_version`; the app shows the newer version and keeps the typed note | Service and component tests |
| Double tap on "Kirim" or "Setujui" | Button disabled while pending; idempotent ids on the server | Component test |
| Token expires during a burst of requests | One shared renewal, each request sent again once | Unit test of the middleware |
| Old renewal token used again | Session family revoked | Service test |
| Account disabled while signed in | Rights query returns nothing → `401` on the next request | Route test |
| Request outside the person's reach | `404 not_found` | Route-by-role matrix test |
| School A asks for school B's record | RLS returns no row → `404` | Isolation test |
| Upload interrupted | Retry with the same UUID; orphan objects swept | Service test and sweeper test |
| File named `.jpg` that is a PDF, HEIC or an executable | Type from bytes; refused with a code | Handler test |
| Huge image, or a photo rotated by EXIF | `DecodeConfig` limit; auto-orientation in the preview only, original untouched | Preview job test with seed placeholders |
| 11th house photo; retake | Limit from `evidence_type`; retake replaces and is not counted | Seed case `eleventh-photo` |
| Phone position refused, slow or inaccurate | Reading saved with its reason and accuracy; manual pin; hint for the assessor | Seed case `position-refused` |
| Empty NIK; NIK that differs from the list | Accepted; warning from `identity_match` | Seed cases `empty-nik`, `nik-differs` |
| Readable NIK in a log, error or snapshot | slog allow list; snapshots store last 4 only; test scans log output and tables | Log scan test |
| Excel: formula, macro, unknown column, shifted row, row of someone else, the same file twice | Worker flags; reducer; server repeats; database refuses an unchecked Excel visit; `keep_visit` refuses an overwrite | Seed visit form against browser and server |
| Excel turns NIK or NIS into a number | Cells written as text; reader refuses a number in those columns | Seed `students-bad-rows.xlsx` |
| Survey rule changed after the first decision | Trigger refuses; message code | Store test |
| Score exactly 60 | Band edges inclusive as in the formula file | Seed case at 60.00 |
| Time zones WIB, WITA, WIT | `time/tzdata`; school time zone in every date shown | Seed school B in WITA |
| Phone switches tabs or reloads mid-form | Every step saved on the server; the step list resumes at the first unfinished step | E2E test |
| A new app version deployed during use | PWA asks to reload; the API keeps old fields for one release | Manual check per release |
| Server restarted while jobs wait | River jobs are rows; they resume | River's own guarantee; one smoke test |

## Tests and coverage

| Layer | Tool | What | Gate |
| --- | --- | --- | --- |
| Go domain | `go test` | Every rule; reference score 83.75 and 68.75; status table | 90% of `domain.go` lines |
| Go stores | testcontainers-go with `postgis/postgis:16`; migrations once into a template database, then a fresh copy per test | Real SQL, real triggers, RLS | Each store method has a test |
| Go routes | `httptest` against the full middleware chain | Every route with every role compared with `rights-matrix.yaml`; bad Excel data posted straight to `/visits/checked` | All routes covered by the matrix |
| Architecture | `go list -deps` per module | No module imports another | Must pass |
| App units | Vitest + Testing Library + MSW (typed by `paths`) | `rules.ts`, `format.ts`, the preview reducer, the API middleware, each feature's screens | 70% of lines in `features` and `shared` |
| App E2E | Playwright against `docker compose --profile dev` with the seed | Applicant flow on two phone sizes; assessor flow from queue to result; Excel visit round trip; axe on each page | The flows of each milestone's "Done when" |

CI runs, in order:
1. lint: `golangci-lint`, `eslint`, `tsc`;
2. the generators, failing if the output differs from what is committed;
3. the migration lock;
4. Go tests, then app tests;
5. the image build;
6. E2E on the main branch.

## Growing later

- The server keeps nothing on its disk except temp uploads, so more copies can run behind the proxy. River already handles several workers.
- Lists use keyset pagination, ordered by score or submission time and then id, so no query grows with the offset.
- `pgxpool` size comes from config; the database/sql pool and River share it.
- Queue and case pages read prepared views, so heavy joins stay in one place.
- Keys already start with `school_id`, so splitting tables later changes no query.

## Order of work

**Step 0 (before milestone 1), done together:**
- Script 9 for the gaps in the [Development plan](development-plan.md), tested like the other eight.
- Record the choices above in the architecture document.

| Milestone | Developer A | Developer B |
| --- | --- | --- |
| 1 | `compose.yaml`, goose with scripts 1–9 and River, `platform/db` transaction middleware, `platform/crypto`, slog handler, config, error codes | OpenAPI skeleton with `x-permission`, generators for Go and TS, rights middleware and matrix test, import test, web skeleton (router, API client with renewal, `id.ts`, `format.ts`, UI kit from the design tokens), seed command reading `server/seed/data` |
| 2 | Identity: setup, sign-in, sessions, TOTP, first-login code given by an assessor at the desk (no printed list, because that would be an export) | `ExcelPreview` with worker and reducer; student import; users and approvers screens; period screen |
| 3 | Intake and its screens (NIK, household, housing, consent, review, send, withdraw, status page) | Evidence with uploads, previews, `SecureFile` and the settings screen; Location with `MapPin` on Google Maps |
| 4 | Scoring, formula command and approval, overrides | Queue view (script 10), queue and case pages, Review with identity confirmation |
| 5 | Approval, Decision, results file, reopening | Survey on the site and in Excel, random visits, Insight numbers |
| 6 | Server hardening, backup and restore drill | Trial with one class, fixes |

Each milestone ends with its "Done when" from the development plan, shown in a Playwright test where it can be.

## Still to decide

- Whether the school's internet provider gives a public address, or an outbound tunnel is needed (affects milestone 6 only).
- How a parent agrees: on the child's phone, as designed now, or on a signed paper form that is uploaded.
- Which Google Cloud project owns the key, who pays if usage ever passes the free allowance, and the HTTP referrers it is restricted to.

## What changed while building (19 December 2026)

The server was built after this plan was written. These are the differences, and why.

| Plan | Built | Why |
| --- | --- | --- |
| oapi-codegen generates typed handlers and request validation from a hand-written `openapi.yaml`, with `x-permission` on each operation | The OpenAPI file is **generated from the routes** (`server spec`): each route lists its request and answer types and its right, and the server checks the committed file against them at start | Handlers are plain Echo handlers with Go types, so the file can't drift from the code. One list of rights, in the route. Request validation is done by strict JSON binding (unknown fields refused) and each service's own checks. openapi-typescript still generates the app's types from the file |
| River with `riverpgxv5` for work and `riverdatabasesql` for inserts | Same, on one `pgxpool`; River lives in schema `river`, and the role `aid_jobs` reaches it | River's tables have no `school_id`; a separate schema keeps them out of the row-level security rules |
| Trigger errors get stable codes inside the trigger | `platform/db/errors.go` maps constraint names and the start of each message to a code | Faster, and the scripts 1 to 8 stay as tested. A store test per code is still to write |
| Application routes belong to Intake | `POST /applications`, `submit`, `status` and `history` are in Case flow | Only Case flow changes status; Intake saves the form and Case flow finishes the step |
| A module reads other modules' views only for lists | Four views from script 9 (`case_queue`, `application_access`, `declared_facts`, `approval_inbox`) | A building block can check reach without reading a step's table |
| Printed first-login codes | An assessor issues one code at a time | A printed list is an export |
| Seed in Go inside `cmd/server` | Same, using the real services; fixtures in `seed/data` from `generate_fixtures.py` | The seed is also the first test of the whole flow |

Added while finishing phase 1:

| Plan | Built | Why |
| --- | --- | --- |
| CSS Modules for styling | Tailwind 4 and shadcn/ui; one theme file; `data-layout="phone"` and `"office"` set the sizes. No theme switcher in the app | One place to change the look in development; the app has one look, red maroon |
| Client state: no global store | Unchanged: TanStack Query for the server, React context for the session. Zustand was tried for a theme switcher and removed with it | Nothing left worth a store |
| Playwright with axe in the plan | `web/e2e` runs against the container stack (`dev.ps1 e2e` or `dev.sh e2e`): sign-in, queue, case, rights of every route for both roles, bad Excel straight to the server, axe on three pages, the app shell offline | The routes-by-roles and bad-Excel tests need the real server and database |
| Orphan sweeper and attempt clean-up as River jobs | An hourly loop in `cmd/server/maintenance.go`, one transaction per school, calling `evidence.SweepOrphans` and `identity.PurgeAttempts` | Two small, idempotent tasks; no queue needed |
| Service worker | `web/public/sw.js` keeps the app shell and hashed assets; it skips `/api` and `/tiles` | Private files must never sit in a cache the server does not control |

What is not built yet: see "Not done yet" in the development plan (map file, retention job, the remaining store tests, the restore drill on the school's own server).
