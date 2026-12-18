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
| Map | A pin on a simple OpenStreetMap map | Google Maps and satellite views, map file on the server |
| Distance | Straight line from home to school | Road distance |
| Form | Needs a connection; the draft is kept on the server | Filling in without a connection |
| News for families | Status page | Email or WhatsApp notices |
| Hosting | The school’s server | Firebase for applicants |
| Numbers | Aid given wrongly, students missed, quota used | Charts, maps, past years |

**Never left out:** consent, HTTPS, a second factor for staff, private files, the history of views, and a tested backup. The app holds data about children.

## Data design: finished before the first screen

All 42 tables are created on day one from the eight tested scripts, also the ones phase 1 does not fill. Adding a screen later then never means moving old data.

| Tables | In phase 1 |
| --- | --- |
| 35 tables for schools, rights, encryption keys, forms, evidence, location, scoring, overrides, home visits, approval and decision | Created and filled |
| `case_feature`, `case_outcome` | Created and filled without names, ready for analytics |
| `area_index`, `import_batch`, `import_row`, `suggestion_model`, `suggestion` | Created, left empty |

The phase 1 path was run on these scripts with made-up data, from first registration to the results page. Overrides, reopening and the answers of the home visit form were tested on them as well.

## Milestone 1: foundation

- [ ] Repository with the folders from [Module design](module-design.md), and CLAUDE.md
- [ ] `docker compose up` starts the database, file store, server and web app
- [ ] The eight scripts run as migrations, and their tests run in the pipeline
- [ ] Platform: transaction per request with the school set, file store, events, sign-in check, check of the right each route names, encryption with the master key from a file
- [ ] API client that sends the Authorization header with every call and renews the token
- [ ] OpenAPI file that generates the Go and TypeScript types
- [ ] One file with all Indonesian texts of the app; the server sends error codes, not messages
- [ ] A command that fills the database with our own mock data: two schools and the special cases listed in CLAUDE.md
- [ ] A test that fails when one module imports another, and one that calls every route with every role and compares the answers with the matrix

**Done when** a new developer can start everything with one command, and school A cannot read school B in a test.

## Milestone 2: people

- [ ] Identity: first setup with the one-time code, the school’s encryption keys, sign in, second factor for staff
- [ ] Shared Excel preview: the browser reads the file, checks every cell and shows each row before anything is sent; first used for the student list
- [ ] Users with one of the two seeded roles, and approvers; students get the Applicant role when the list is loaded
- [ ] Aid period: dates, quota, survey rule, required evidence

**Done when** an empty server becomes a working school without touching the database by hand.

## Milestone 3: the application

- [ ] Intake: NIK (may stay empty), stored encrypted and refused when already used in this period; household, housing, draft, consent, send, withdraw
- [ ] Evidence: outside and inside albums, captions, quick captions, limits, optional SKTM
- [ ] File endpoint: the server checks the Authorization header and streams the file from storage; one shared component shows it
- [ ] Settings screen: add or switch off a kind of photo or file, and set its limit, caption rule and quick captions
- [ ] Location: ask for the position, pin on the map, village list, straight-line distance
- [ ] Status page for the applicant
- [ ] Try it on cheap Android phones and an iPhone, and check which photo format each one sends

**Done when** five people outside the team can apply on their own phones without help, and a new kind of photo added in the settings appears in the form without a new version.

## Milestone 4: scoring and checking

- [ ] Scoring: the six criteria, formula from a file, approval of the formula
- [ ] A view for the queue, as a ninth script
- [ ] Queue by status and score; case page with albums, map, score and history
- [ ] Review: confirm who the applicant is from student number, name, NIK and family card; checks, correction request, recommendation with a reason
- [ ] A command that scores last year’s list, saved from Excel as CSV, and compares it with last year’s decisions, built and tested with a mock list

**Done when** the worked example gives 83.75, and the approvers accept the formula after seeing the comparison with last year.

## Milestone 5: visit, decision, result

- [ ] Survey on the site: visit list, visit form with photos, random low-scoring families, settings for the questions
- [ ] Survey in Excel: download the own visits as a form; the preview shows declared and found side by side, and only visits the assessor has ticked are sent; the server checks them again
- [ ] Approval: waiting list, agree, return with a note
- [ ] Overriding a score: one criterion or the total, with a reason and approval; the calculated score stays visible
- [ ] Reopening a rejected application: a reason, approval, and a new round that keeps the first one on record
- [ ] Decision: proposals against the quota, one or many at once
- [ ] Results page with its Excel file, and a history row per download
- [ ] Insight: save each case without names; show aid given wrongly and students missed

**Done when** a case can go from form to result in the app, also with the survey rule set to None, a rejected case can be reopened and decided again, and a visit filled in through Excel gives the same record as one filled in on the site.

## Milestone 6: going live

- [ ] School server: HTTPS address, encrypted disk, UPS, nightly backup, master key file with a sealed copy kept apart
- [ ] Restore a backup on another machine with the sealed master key, and open one NIK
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

## Gaps to close before the first migration

Found in a review on 18 December 2026. Each is a change to the scripts in [Database schema](database-schema.md), made as script 9 and tested like the others, or a decision to record in [TOGAF architecture](togaf-architecture.md).

| Gap | Proposed answer |
| --- | --- |
| Consent wording has no table, and the optional choice for longer use of photos has no column | `consent_text (school_id, version, summary, body, published_at)`; `consent.text_version` refers to it; `consent.allow_training_use boolean NOT NULL` |
| The school has no time zone or phone number, but screens show `14.30 WIB` and a call button | `school.time_zone` (`Asia/Jakarta`, `Asia/Makassar`, `Asia/Jayapura`) and `school.phone` |
| Second factor for staff has a key purpose but nowhere to keep each person's secret | Columns on `user_account` for the sealed TOTP secret and when it was set up, plus sealed recovery codes |
| Sign-in renewal has no session record, so signing out can't end a session | `user_session (school_id, id, user_id, token_hash, expires_at, revoked_at)` |
| A student's first sign-in and a forgotten password have no flow | The school prints a one-time code per student, valid a few days; the student sets a password with it. Stored as a hash with its expiry |
| Limits on tries (sign-in, the NIK check) have nowhere to count | A small table of attempts per person and action, cleared by a River job |
| A download covers many applications, but `application_event` needs one | Either one EXPORT row per application in the file, or a school-level event table for downloads, settings and role changes |
| Changes to users' roles and to settings leave no history | The same school-level event table |
| Errors raised by triggers are English sentences | Each `RAISE` gets a stable code (`USING ERRCODE` or `HINT`), which the server turns into its error code |
| River's tables have no `school_id`, and a job runs outside a request | Each job carries its school; the job opens its own transaction with `SET LOCAL ROLE aid_app` and that school |
| Where a small preview is kept | A second storage key beside the original, made by a River job; PDF previews from the first page |
| Map tiles for the pin map | A small tile file for the school's districts served by the Go server, so no address leaves the school |
| Tools not yet chosen | Chosen in the [Implementation plan](implementation-plan.md): goose, oapi-codegen and openapi-typescript, SheetJS, excelize, pquerna/otp, PMTiles |
