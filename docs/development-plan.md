# Development plan

This plan covers phase 1 only: the smallest version that runs one aid period from form to signed result without Excel in between. The data design is complete from its first day. The modules are described in [Module design](module-design.md), and the tables in [ERD](erd.md) and [Database schema](database-schema.md).

## What is in, and what is not

| Part | In phase 1 | Not in phase 1 |
| --- | --- | --- |
| Score | Automatic, with overrides of one criterion or the total, approved in the app | Formula editor with preview; the formula is loaded from a file |
| Rejected students | Reopening with approval, as a new round | Families asking for it themselves in the app |
| Evidence and captions | Albums, captions, quick captions, retakes, and a settings screen for new kinds, limits and captions | HEIC files, uploads that continue after a break |
| Home visit | The form on the site, and the same form as an Excel file to download, fill in and upload | The site without a connection; visit days planned on a map |
| Approval and rights | One step per action, with chosen approvers; two fixed roles, Applicant and Assessor, to pick from when adding a user | Several steps, minimum numbers; more roles, and a screen to change their rights; the tables are ready |
| Map | A pin on a Google map; satellite view on the case page, both from one component | Road distance, village borders, area need |
| Distance | Straight line from home to school | Road distance |
| Form | Needs a connection; the draft is kept on the server | Filling in without a connection |
| News for families | Status page | Email or WhatsApp notices |
| Hosting | The school’s server | Firebase for applicants |
| Numbers | Aid given wrongly, students missed, quota used | Charts, maps, past years |

**Never left out:** consent, HTTPS, a second factor for staff, private files, the history of views, and a tested backup. The app holds data about children.

## Data design: finished before the first screen

All 46 tables are created on day one from the ten scripts (the eight tested ones, the gaps script and River), also the ones phase 1 does not fill. Adding a screen later then never means moving old data.

| Tables | In phase 1 |
| --- | --- |
| 35 tables for schools, rights, encryption keys, forms, evidence, location, scoring, overrides, home visits, approval and decision | Created and filled |
| `case_feature`, `case_outcome` | Created and filled without names, ready for analytics |
| `area_index`, `import_batch`, `import_row`, `suggestion_model`, `suggestion` | Created, left empty |

The phase 1 path was run on these scripts with made-up data, from first registration to the results page. Overrides, reopening and the answers of the home visit form were tested on them as well.

## Milestone 1: foundation

- [x] Repository with the folders from [Module design](module-design.md), and CLAUDE.md
- [x] `docker compose --profile stack up` starts the database, file store, server and web app
- [x] The scripts run as migrations (goose, embedded in the binary); the Go tests that need the seeded database exercise them; there is no CI pipeline yet
- [x] Platform: transaction per request with the school set, file store, events, sign-in check, check of the right each route names, encryption with the master key from a file
- [x] API client that sends the Authorization header with every call and renews the token
- [x] OpenAPI file, generated from the server's typed routes, that generates the TypeScript types (see Implementation plan)
- [x] One file with all Indonesian texts of the app; the server sends error codes, not messages (server side done)
- [x] A command that fills the database with our own mock data: two schools and the special cases listed in CLAUDE.md
- [x] A test that fails when one module imports another, and one that calls every route with every role and compares the answers with the matrix

**Done when** a new developer can start everything with one command, and school A cannot read school B in a test.

## Milestone 2: people

- [x] Identity: first setup with the one-time code, the school’s encryption keys, sign in, second factor for staff
- [x] Shared Excel preview: the browser reads the file, checks every cell and shows each row before anything is sent; first used for the student list
- [x] Users with one of the two seeded roles, and approvers; students get the Applicant role when the list is loaded
- [x] Aid period: dates, quota, survey rule, required evidence

**Done when** an empty server becomes a working school without touching the database by hand.

## Milestone 3: the application

- [x] Intake: NIK (may stay empty), stored encrypted and refused when already used in this period; household, housing, draft, consent, send, withdraw
- [x] Evidence: outside and inside albums, captions, quick captions, limits, optional SKTM
- [x] File endpoint: the server checks the Authorization header and streams the file from storage; one shared component shows it
- [x] Settings screen: add or switch off a kind of photo or file, and set its limit, caption rule and quick captions
- [x] Location: ask for the position, pin on the map, village list, straight-line distance (Google Maps; typed coordinates when there is no key or no internet)
- [x] Status page for the applicant
- [ ] (not done: only desktop Chromium at phone size) Try it on cheap Android phones and an iPhone, and check which photo format each one sends

**Done when** five people outside the team can apply on their own phones without help, and a new kind of photo added in the settings appears in the form without a new version.

## Milestone 4: scoring and checking

- [x] Scoring: the six criteria, formula from a file, approval of the formula
- [x] A view for the queue, as a ninth script
- [x] Queue by status and score; case page with albums, map, score and history
- [x] Review: confirm who the applicant is from student number, name, NIK and family card; checks, correction request, recommendation with a reason
- [ ] (not built: only server formula exists) A command that scores last year’s list, saved from Excel as CSV, and compares it with last year’s decisions, built and tested with a mock list

**Done when** the worked example gives 83.75, and the approvers accept the formula after seeing the comparison with last year.

## Milestone 5: visit, decision, result

- [x] Survey on the site: visit list, visit form with photos, random low-scoring families, settings for the questions
- [x] Survey in Excel: download the own visits as a form; the preview shows declared and found side by side, and only visits the assessor has ticked are sent; the server checks them again
- [x] Approval: waiting list, agree, return with a note
- [x] Overriding a score: one criterion or the total, with a reason and approval; the calculated score stays visible
- [x] Reopening a rejected application: a reason, approval, and a new round that keeps the first one on record
- [x] Decision: proposals against the quota, one or many at once (row checkboxes, select all, "Terima yang dipilih" and "Tolak yang dipilih", then one send; the approval list has select all too)
- [x] Results page with its Excel file, and a history row per download
- [ ] (not built; the tables exist, there are no routes or screens) Insight: save each case without names; show aid given wrongly and students missed

**Done when** a case can go from form to result in the app, also with the survey rule set to None, a rejected case can be reopened and decided again, and a visit filled in through Excel gives the same record as one filled in on the site.

## Milestone 6: going live

- [ ] (proxy and backup service ran locally; the real server, disk, UPS and sealed key copy are not set up) School server: HTTPS address, encrypted disk, UPS, nightly backup, master key file with a sealed copy kept apart
- [ ] (drill passed on the development machine, see What is built) Restore a backup on another machine with the sealed master key, and open one NIK
- [ ] One class uses the app beside the old process
- [ ] Fix what that class finds, then open the period to everyone

**Phase 1 is finished when** one full period is decided in the app, and no Excel sheet was used between the student list and the results file, except the home visit form.

## Who works on what

Milestones 1 and 2 are done together. From milestone 3, the two developers can work apart, because the modules meet only through the contract.

| Milestone | Developer A | Developer B |
| --- | --- | --- |
| 3 | Intake, status page | Evidence with its settings screen, Location |
| 4 | Scoring, formula command | Queue, case page, Review |
| 5 | Approval, Decision, results, reopening | Survey, overrides, Insight |

## Needed from the school

| Before | Decision or item |
| --- | --- |
| Milestone 2 | Student list in Excel, with the NIK if the school has it; names of assessors and approvers |
| Milestone 3 | Consent wording, list of villages served, whether a bathroom photo is compulsory |
| Milestone 4 | Weights and thresholds, which poverty line, last year’s results |
| Milestone 5 | Quota, survey rule, questions of the home visit form |
| Milestone 6 | Public address for the server, UPS, the person who looks after it, the person who keeps the sealed master key |

No milestone waits for these. Until each arrives, development uses a mock of it from `server/seed/data`, and the real one later enters through the same screen or command with the same checks. The table of mocks and their doors is in [server/seed/README.md](../server/seed/README.md). The consent wording is drafted in [Consent text](consent.md).

Real student data never goes onto a development machine. The people who try the form in milestone 3 use mock accounts and made-up families.

## Gaps closed before the first migration

Found in a review on 18 December 2026 and closed on 19 December in script 9 ([Database schema](database-schema.md), section 9), except where the last column says otherwise.

| Gap | What was done | Left |
| --- | --- | --- |
| Consent wording had no table | `consent_text (school_id, version, summary, body, published_at)`; `consent` refers to it. The optional choice already existed as `consent.allows_training`. The wording of [Consent text](consent.md) is loaded for every new school as version `2027-01-v1` | A screen to publish a new version (the route `POST /consent-texts` exists) |
| No time zone or phone on the school | `school.time_zone` (WIB, WITA, WIT) and `school.phone`; set at first setup | — |
| Second factor had nowhere to keep a secret | Sealed TOTP secret, set-up time, last used step and hashed recovery codes on `user_account`; the code can't be used twice | Screens |
| No session record | `user_session`: renewal token stored hashed, rotated on each use; reuse ends the whole sign-in | — |
| First sign-in and forgotten password | An assessor issues a one-time code for one person at a time, shown once, valid 7 days (`POST /users/{id}/first-code`). A printed list of codes was dropped: it would be an export | Screen |
| Limits on tries | Table `attempt`, counted in its own transaction so a refused try still counts. Sign-in 5 per 15 minutes per login and 30 per address; NIK check 10 per hour per application | The River job that clears old rows |
| Downloads cover many applications | One EXPORT row per application in the file, and one row in the new `school_event` for the file | — |
| No history for roles and settings | `school_event` takes user, role, setting, key and upload changes | A screen to read it |
| Trigger errors are English sentences | `platform/db/errors.go` matches the start of each message and the constraint names, and returns a code | Move to stable codes inside the triggers; a store test per code |
| River has no `school_id` | River lives in its own schema `river`; a job carries its school and opens its own transaction as `aid_app` | — |
| Where a small preview is kept | `document.preview_key`, made by a River job, 640 px JPEG; PDFs get none in phase 1 | — |
| Map | Google Maps JavaScript API loaded in the browser with `AID_GOOGLE_MAPS_KEY`; the key reaches the app only through `GET /map-config` after sign-in, and the content security policy allows Google only when a key is set. **Replaces the planned local PMTiles file** | Without a key, or without internet, the map step takes typed coordinates |
| Tools not chosen | goose (migrations), excelize, pquerna/otp, shopspring/decimal, River with a pgx pool and a `database/sql` insert client. **The OpenAPI file is generated from the server's routes instead of from oapi-codegen** (see [Implementation plan](implementation-plan.md), "What changed while building") | openapi-typescript, SheetJS and Google Maps (replacing MapLibre and PMTiles) in the app |

## What is built (19 December 2026)

| Part | State |
| --- | --- |
| Migrations 1 to 10 | Apply cleanly on PostGIS 16 as the owner |
| Server: all eleven modules, platform, seed, commands | Built, runs, and answers over HTTP: sign-in, rights, reach, queue, score, files, Excel forms. Domain unit tests pass |
| OpenAPI file | Generated from typed routes (`server spec`); a test fails when it is out of date or a route has no right |
| Seed | Two schools, every special case of CLAUDE.md; scores match (83.75, override 62.50, reopened case in round 2) |
| Web app | Built with Tailwind 4 and shadcn/ui on one theme file (`web/src/theme/theme.css`); sign-in, setup, second factor; the six family steps with photos, position and consent; status page; backoffice with queue, case page, visits (site and Excel preview), approvals, results, settings. Entry bundle 114 KB gzipped; map code loads only on the map step |
| Tests | Go: scoring (83.75, 68.75, band edges, thresholds), the status table (every move and every refusal), no module imports another, every route names a known right, only setup and sign-in are open, school A cannot read or write school B, the server login cannot write roles. Database: the append-only and keep-the-original refusals (grant or trigger). Web: format, rules, Excel reading and the preview rules against the mock files. End to end (Playwright against the container stack, `npm run e2e`): sign-in and sign-out, queue, case, an applicant kept out of the backoffice, every route with both seeded roles against the rights in the OpenAPI file, bad Excel data posted straight to `/visits/checked`, axe checks (WCAG A and AA, serious and critical) on three pages, the app shell opening offline, a screenshot of every screen with a check for touching blocks and page overflow, bulk accept and reject of proposals, and performance budgets (entry bundle 146 KB of 200 gzipped; queue answer p95 12 ms of 300; sign-in to a usable queue 0.9 s of 3 s) |
| Docker | `compose.yaml`; the image builds and the `stack` profile runs. The `school` profile was run once on this machine: Caddy answers over HTTPS with the security header and the backup service wrote a dump. A dump restored into a scratch database matched row counts, and the server image booted on it with the same master key and opened NIKs |
| Upkeep | An hourly loop in `cmd/server` removes `attempt` rows older than a day and files in storage that no document points to (older than 24 hours; previews follow their original) |
| Offline and fonts | `web/public/sw.js` keeps the app shell and the hashed assets; it never touches `/api` or `/tiles`. Lexend is bundled with the app |

Not done yet:

- Restrict the Google key in Google Cloud (HTTP referrers of the school domain and `localhost`, Maps JavaScript API only) before it is used outside development. No Map ID is set, so the classic marker is used.
- The retention job (2 and 5 years): the periods are still marked as proposed in the architecture document, and deleting originals is the one exception to the append-only rule, so it waits for that decision.
- One store test per refusal code beyond the append-only and keep-the-original ones, and the same restore drill on the school's own server with the sealed master key (milestone 6).
- Separate applicant screens for consent, income, house status, house position and the step list are still folded into the family steps.
