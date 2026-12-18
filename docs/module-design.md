# Module design

Eleven modules on three levels make up the server. This page holds what a developer needs to build or change one module without reading the others. The tables are in [Database schema](database-schema.md), and the reasons are in [TOGAF architecture](togaf-architecture.md).

## Rules every module follows

1. **Calls go down only.** Case flow calls the steps, the steps call the building blocks, and all may call the platform.
2. **News goes up as an event.** A module that has finished something publishes an event. It never calls a module beside it or above it.
3. **One request is one transaction, for one school.** Event handlers run inside it, so either everything is saved or nothing is.
4. **A module writes only its own tables.** It gets other data from what the caller hands it, from an interface it declares, or from a prepared view.
5. **What can be a setting is not code.** Limits, captions, approvers, weights and the survey rule are read from tables.

### The four files of a module

| File | Holds | May import |
| --- | --- | --- |
| `domain.go` | Rules and types. No database, network or clock | `contract` |
| `service.go` | One function per use case, and the interfaces it needs | `domain.go`, `contract` |
| `store.go` | SQL through sqlx | `service.go` types |
| `handler.go` | Echo routes, each with the right it needs: read the request, call one service function, write the answer | `service.go` |

### Shared contract

The package `contract` is the only code all modules share. It holds types and no logic. This version compiles and passed a small test with a survey step.

```go
package contract

// Facts are what the family declared, already calculated from the household list
type Facts struct {
	IncomePerPerson           int64
	Dependents                int
	Employment, Housing       string
	ParentStatus, VillageCode string
	HasSocialAid              bool
}

type Case struct {
	ID, SchoolID, PeriodID, StudentID ID
	Status                            string
	Round, Version                    int
	SurveyRule                        string
	Facts                             Facts
}

type Step interface {
	Name() string
	Needed(c Case) bool
	Start(ctx context.Context, c Case) error
}

type Event interface{ EventName() string }

type Bus interface {
	Publish(ctx context.Context, e Event) error
	Subscribe(name string, handle func(ctx context.Context, e Event) error)
}

type StepFinished struct {
	CaseID, ActorID       ID
	Step, Outcome, Reason string
}
```

The program in `cmd/server` is the only place that knows every module. It creates them, hands each one the interfaces it declared, and gives Case flow the ordered list of steps.

> **Built on 19 December 2026.** Starting and sending an application are routes of Case flow, because only it changes status; Intake saves the form and reports `sent`. Building blocks check reach through the view `application_access`. Queue, visits and the approval inbox read `case_queue`, `declared_facts` and `approval_inbox`. See [Database schema](database-schema.md), section 9.`n`n## How one application moves

Only Case flow changes the status. Each change checks `lock_version` and adds a row to `application_event` in the same transaction.

| From | What happens | To | Reported by |
| --- | --- | --- | --- |
| DRAFT, REVISION | The applicant sends the form | SUBMITTED | Intake |
| SUBMITTED | The score is calculated | VERIFIED | Scoring |
| VERIFIED | A correction is needed | REVISION | Review |
| VERIFIED | The assessor says go on, and a visit is needed | SURVEY | Review |
| VERIFIED | The assessor says go on without a visit, or recommends rejection | VERIFIED; Decision starts | Review |
| SURVEY | The visit is recorded | SURVEYED | Survey |
| VERIFIED, SURVEYED | A result is proposed | DECIDING | Decision |
| DECIDING | Approvers return it, or the proposer cancels | SURVEYED if visited in this round, otherwise VERIFIED | Decision |
| DECIDING | Approvers agree | APPROVED or REJECTED | Decision |
| REJECTED | Reopening is agreed | REVISION, next round | Approval |
| Any open status before DECIDING | The applicant withdraws | WITHDRAWN | Intake |

This path was run on the tested database scripts, from first registration to the results page, with one correction and one returned proposal. No table had to change.

## What modules tell each other

### Events, sent up

| Event | Sent by | Heard by, and what it does |
| --- | --- | --- |
| `FormSent` | Intake | Case flow starts the first step |
| `StepFinished` | Every step | Case flow changes the status and starts the next step |
| `Scored` | Scoring | Insight saves the case without names |
| `Recommended` | Review | Scoring stores the assessor’s choice beside the system’s |
| `VisitRecorded` | Survey | Insight saves what the visit found |
| `Requested`, `Agreed`, `Returned` | Approval | Decision handles results, Scoring handles formulas and overrides, Case flow handles reopening |
| `Decided` | Decision | Insight saves the result |
| `Noted` | Any module | Case flow writes views, edits and downloads to the history |

### Interfaces, called down

| What is needed | Given by | Used by |
| --- | --- | --- |
| `Facts(case)` and `SetStatus(case, from, to)` | Intake | Case flow, which hands the facts to each step |
| `User(id)`, `Rights(user)`, `SealNIK(nik)` and `OpenNIK(value)` | Identity | The sign-in check, Approval, Intake |
| `Missing(case)` and `Album(case, kind)` | Evidence | Intake, Review, Survey |
| `Home(case)` and `KmToSchool(case)` | Location | Intake, Scoring, Review, Survey |
| `Open(action, subject, proposal, reason)` | Approval | Decision, Scoring |

## Case flow

|  |  |
| --- | --- |
| **Job** | Knows the order of the steps and the aid periods |
| **Owns** | `aid_period`, `application_event`, `school_event` |
| **Functions** | `OpenPeriod`, `ClosePeriod`, `Form` (what the app must ask in this period), `Finish`, `Reopen`, `Queue` |
| **Routes** | `GET/POST /periods`, `PATCH /periods/{id}`, `GET /periods/current`, `GET /periods/{id}/form`, `GET /queue`, `POST /applications` (start), `POST /applications/{id}/submit`, `GET /applications/{id}/status`, `GET /applications/{id}/history` |
| **Screens** | Periods, queue |
| **Phase 1** | All |
| **Later** | Reminders for cases that wait too long |
| **Key tests** | Every row of the status table above, and every move that is not in it is refused |

## Steps

### Intake

|  |  |
| --- | --- |
| **Job** | The family’s own form, from draft to sent |
| **Owns** | `application`, `household_member`, `consent`, `consent_text`, `application_snapshot` |
| **Functions** | `StartDraft`, `SaveDraft`, `NIKUsed`, `SetNIK`, `ShowNIK`, `GiveConsent`, `Send`, `Withdraw`, `Facts`, `SetStatus` |
| **Needs** | Evidence for what is missing, Location for the home position |
| **Sends** | `FormSent` |
| **Routes** | `POST /applications`, `GET/PUT /applications/{id}`, `POST /applications/{id}/nik-check`, `PUT /applications/{id}/consent`, `POST /applications/{id}/submit`, `POST /applications/{id}/withdraw`; for assessors `PUT /applications/{id}/nik` and `POST /applications/{id}/nik/open` |
| **Screens** | Start with the NIK, household, housing, review and send |
| **Phase 1** | All, with the draft kept on the server |
| **Later** | Drafts without a connection |
| **Key tests** | Income per person uses parents’ income only; a second open application is refused; a missing item is named; a form without an SKTM or NIK is accepted; no readable NIK is in a table, a saved form or a log; of two applications with one NIK sent at the same moment, one is refused; the check is limited to a few tries per person; opening a full NIK needs a reason and leaves a history row |

### Scoring

|  |  |
| --- | --- |
| **Job** | Turns facts into points with the approved formula |
| **Owns** | `rubric`, `rubric_criterion`, `criterion_band`, `assessment`, `assessment_score`, `score_override` |
| **Functions** | `Start` (scores a case), `LoadFormula`, `ActivateFormula`, `StoreRecommendation`, `Override`, `Revoke`; later `Preview` |
| **Needs** | Location for kilometres and area need, Approval for formulas and overrides |
| **Sends** | `Scored`, `StepFinished` |
| **Hears** | `Recommended`, `Agreed` for FORMULA and SCORE\_OVERRIDE |
| **Routes** | `GET /applications/{id}/score`, `POST /applications/{id}/overrides`, `POST /overrides/{id}/revoke`; later `/rubrics`, `/rubrics/{id}/preview` |
| **Screens** | Score panel with override on the case page; later the formula editor |
| **Phase 1** | One formula, loaded from a file by command and approved on the approvals page; overriding one criterion or the total, with a reason and approval |
| **Later** | Formula editor with preview |
| **Key tests** | The worked example gives 83.75, and 68.75 with the housing points overridden to 0; each criterion is one strategy with its own test |

### Review

|  |  |
| --- | --- |
| **Job** | Confirms who the applicant is and checks the evidence, by a person now and by a machine later |
| **Owns** | `check_result`, `step_policy` |
| **Functions** | `Start`, `SaveCheck`, `RequestCorrection`, `Recommend` |
| **Needs** | Evidence for the albums, Location for hints |
| **Sends** | `Recommended`, `StepFinished` |
| **Routes** | `GET/POST /applications/{id}/checks`, `POST /applications/{id}/request-revision`, `POST /applications/{id}/recommendation` |
| **Screens** | Case page with identity clues from the view `identity_match`, albums, checks and hints |
| **Phase 1** | Checks by people, with the hints the database already gives as plain text |
| **Later** | One strategy per automatic check, first in assist mode |
| **Key tests** | Going against the system needs a reason; a new check never replaces an old one; no recommendation without a confirmed identity; a NIK that differs from the student list warns and never rejects |

### Survey

|  |  |
| --- | --- |
| **Job** | The home visit and its form, if the period needs one |
| **Owns** | `survey`, `survey_question` |
| **Functions** | `Needed`, `Start`, `Assign`, `Record`, `RecordChecked`, `Correct`, `PickRandom`, `Questions`, `SaveQuestion`, `WriteSheet` |
| **Needs** | Evidence for visit photos, Location for the address and the assessor’s position, the `sheets` tool of the platform |
| **Sends** | `VisitRecorded`, `StepFinished`, `Noted` for each download, each visit from Excel and each correction |
| **Routes** | `GET /visits`, `POST /visits/random`, `POST /applications/{id}/survey`, `GET /visits/form.xlsx`, `POST /visits/checked`, `GET/POST /survey-questions`, `PATCH /survey-questions/{code}` |
| **Screens** | Visit list, visit form, Excel preview with declared and found side by side, settings for the questions |
| **Phase 1** | All of it, on the site and in Excel, and a button that picks about 10 random low-scoring families |
| **Later** | Visits on the site without a connection, visit days planned on a map |
| **Key tests** | The site and Excel give the same record; a visit that was not ticked is never sent; the server refuses a wrong choice, an unknown question and a visit of someone else even when the browser check is skipped; the same file used twice changes nothing; `Needed` is false when the rule is None |

### Decision

|  |  |
| --- | --- |
| **Job** | The result, the quota and the results page |
| **Owns** | `decision` |
| **Functions** | `Start`, `Propose`, `ProposeMany`, `Apply`, `Results`, `ResultsFile` |
| **Needs** | Approval to open a request |
| **Sends** | `Decided`, `Noted` for each download, `StepFinished` |
| **Hears** | `Requested`, `Agreed`, `Returned` for DECISION |
| **Routes** | `GET /periods/{id}/proposals`, `GET /periods/{id}/results`, `GET /periods/{id}/results.xlsx` |
| **Screens** | Proposals with the quota used, results page |
| **Phase 1** | All. The Excel file with the results is made here, only from `result_list` |
| **Later** | Letters or notices with the result |
| **Key tests** | An undecided case never appears in the file; a proposal over the quota shows a warning |

## Building blocks

A building block does not know which step uses it. It could serve another school process unchanged.

### Identity

|  |  |
| --- | --- |
| **Job** | The school, its users and their rights, its students and its encryption keys |
| **Owns** | `school`, `user_account`, `role`, `role_permission`, `user_role`, `user_session`, `attempt`, `student`, `installation`, `encryption_key` |
| **Functions** | `RegisterSchool`, `SignIn`, `SetPassword`, `Rights`, `GiveRole`, `TakeRole`, `ImportStudents`, `AddUser`, `DisableUser`, `SealNIK`, `OpenNIK`; a command on the server for `RelockKeys` |
| **Routes** | `POST /setup`, `POST /login`, `POST /logout`, `POST /password`, `GET /me` (with the person’s rights), `POST /students/import`, `GET/POST /users`, `PATCH /users/{id}`, `PUT /users/{id}/roles`, `GET /roles` |
| **Screens** | First setup, sign in, users with one of the two roles, student import |
| **Phase 1** | All, with a second factor for staff |
| **Later** | Moving a school between servers; a screen for new roles and their rights |
| **Key tests** | The setup code works once; a bad row in the student file is named and nothing is half loaded; a list without NIKs loads, and one NIK on two students is refused; a NIK copied to another row does not open; after a new master key every NIK still opens; every route with every role gives what the matrix says; a removed role stops at the next request; a role outside the two is refused; the last assessor cannot be switched off |

### Evidence

|  |  |
| --- | --- |
| **Job** | Kinds of files, albums, captions and limits |
| **Owns** | `evidence_type`, `document` |
| **Functions** | `Kinds`, `Add`, `Retake`, `SetCaption`, `Reorder`, `Remove`, `Album`, `Missing`, `Open`, `SaveKind` |
| **Needs** | The file store of the platform |
| **Routes** | `GET/POST /applications/{id}/documents`, `PATCH /documents/{id}`, `GET /files/{id}`, `GET/POST /evidence-types`, `PATCH /evidence-types/{code}` |
| **Screens** | Photo picker with captions and quick captions, album viewer. Intake, Review and Survey all use the same two. A settings screen for kinds, limits and captions |
| **Phase 1** | JPEG, PNG, WebP and PDF; new kinds, limits, caption rules and quick captions are set on the settings screen |
| **Later** | HEIC files, uploads that continue after a break |
| **Key tests** | The 11th house photo is refused, a retake is not counted, the stored file equals the sent file byte for byte, and a file is refused without the Authorization header or to another applicant |

### Location

|  |  |
| --- | --- |
| **Job** | Where the home is, and how far from school |
| **Owns** | `region`, `home_location`, `location_reading`, `area_index` |
| **Functions** | `SaveReading`, `SetHome`, `Home`, `KmToSchool`, `Hints`, `LoadRegions` |
| **Routes** | `GET/POST /applications/{id}/locations`, `GET /regions` |
| **Screens** | One map component: the applicant places the pin, the assessor looks at it |
| **Phase 1** | Phone position, a pin on a Google map (satellite on the case page), straight-line distance; typed coordinates without a key |
| **Later** | Road distance, village borders, area need |
| **Key tests** | A refused position is saved with its reason; swapped coordinates are refused |

### Approval

|  |  |
| --- | --- |
| **Job** | Who must agree to what |
| **Owns** | `approval_workflow`, `approval_step`, `approval_step_user`, `approval_request`, `approval_vote` |
| **Functions** | `Open`, `Vote`, `Cancel`, `Waiting` (requests for one user); later `NewWorkflow` |
| **Sends** | `Requested`, `Agreed`, `Returned` |
| **Routes** | `GET/POST /approval-requests`, `POST /approval-requests/{id}/votes`; later `/workflows` |
| **Screens** | Approvals page; later the workflow editor |
| **Phase 1** | One step per action, with a screen to choose its approvers |
| **Later** | Several steps, minimum numbers, versions |
| **Key tests** | The database already refuses forged votes; the module turns each refusal into a clear message |

## Insight

|  |  |
| --- | --- |
| **Job** | Numbers, history and, later, charts and suggestions |
| **Owns** | `import_batch`, `import_row`, `case_feature`, `case_outcome`, `suggestion_model`, `suggestion` |
| **Functions** | `SaveCase`, `SaveOutcome`, `Targeting`; later `Trend`, `ImportPast`, `Suggest` |
| **Hears** | `Scored`, `VisitRecorded`, `Decided` |
| **Routes** | `GET /periods/{id}/numbers`; later `/trends`, `/past-results` |
| **Screens** | Numbers on the period page; later charts and maps |
| **Phase 1** | Saves one row per case without names, and shows aid given wrongly and students missed |
| **Later** | Charts by household and area, past results, suggestions |
| **Key tests** | Scoring a case again replaces its row; no name or address is ever stored here |

## Platform

The platform holds tools with no knowledge of financial aid. Besides the parts below, `crypto` reads the master key from its file when the server starts, and locks, opens and hashes values with AES-256-GCM and HMAC-SHA-256 from Go’s standard library. With a missing or wrong master key the server does not start.

| Part | What it gives | Phase 1 |
| --- | --- | --- |
| `db` | One transaction per request, with the school and the role `aid_app` set | yes |
| `files` | Save a file and stream it back; SeaweedFS behind it, never reached by the browser | yes |
| `sheets` | Write Excel files for Survey and Decision. The server never reads one | yes |
| `events` | The `Bus`, inside the transaction | yes |
| `web` | Echo setup, check of the Authorization header and of the right each route names, errors as clear messages. A route that names no right stops the server from starting | yes |
| `jobs` | River, for work after the request | small previews only |
| `messages` | Email first, WhatsApp later | no |

## Web app

Each module has a folder in `src/features` with its screens and API calls. A page in `src/applicant` or `src/backoffice` only places features beside each other. The case page, for example, shows six features that each load their own data, so one can change or fail without the others.

Types for the API are generated from the OpenAPI file and never written by hand.

One API client adds the Authorization header to every call and renews the token when it runs out. One shared component, `SecureFile`, uses that client to load photos and PDFs, shows them from memory and clears them afterwards. No feature builds a file address for an ordinary image tag, because that tag cannot send the header.

Excel files are read only in the browser, by one shared component, `ExcelPreview`. It takes the list of expected columns with their rules, reads the first sheet of an `.xlsx` file, checks every cell, and shows a preview. It hands over plain data, never the file. For visits, every row needs its own tick. For the student list, which can have a thousand rows, it lists the rows with a problem first and asks for one confirmation of the whole list. It treats formulas, macros and unknown columns as problems and never runs them.

## Adding a new step

1. Create the folder under `steps/` with the four files.
2. Fulfil the `Step` interface, and publish `StepFinished` with an outcome.
3. Add its tables in a new migration, with `school_id` first in every key.
4. Add its name to the ordered list in Case flow, and its new statuses to the status table.
5. Add its folder in `src/features` and place it on the case page.

No other step is opened for this. If one has to be, the boundary is wrong and should be discussed first.

## Where the key tests live (19 December 2026)

| Kind | Where | Covers |
| --- | --- | --- |
| Domain rules | `server/internal/*/domain_test.go` | Scoring (83.75, band edges), the status table, the orphan rule of the file sweeper |
| Architecture | `server/internal/modules_test.go`, `server/cmd/server/routes_test.go` | No module imports another; every route names a known right; only setup and sign-in are open |
| Database | `server/cmd/server/isolation_test.go`, `refusals_test.go` (need the seeded database through `AID_DATABASE_URL`) | School A cannot see school B; the server login cannot write roles; events, originals, overrides and case features refuse change |
| Browser units | `web/src/shared/**/*.test.ts` | Format, rules, Excel reading and the preview against the mock files |
| End to end | `web/e2e/*.e2e.ts`, run against the container stack with `dev.ps1 e2e` or `dev.sh e2e` | Sign-in and sign-out, queue and case, every route with both seeded roles against the rights in the OpenAPI file, bad Excel posted straight to `/visits/checked`, axe checks, the app shell offline |

Not covered yet: a store test for every refusal code, Insight (not built), and a run on real phones.
