# School financial aid system: TOGAF architecture design

18 December 2026

## Summary

The school should replace the paper, Excel and manual scoring steps with one web application on one PostgreSQL database. Applicants enter their data once and upload their own proof. The system checks that it is complete and scores it, assessors work through one queue, and people make every decision.

**The aim is that aid reaches the right students.** Excel files can be loaded into the system, but none comes out before the results page, except the form for home visits. Charts of how households and areas improve over the years come later, and the data they need is saved from the first day.

The first release runs on one server at the school, which is ample for about 1,000 students. It can move to the cloud later without changing the data: every school owns its own rows, every record has a UUID v4 key, and files use the common S3 protocol.

| TOGAF phase | What this design settles |
| --- | --- |
| Preliminary, A: Vision | Automate intake, data processing and first scoring; home surveys and final decisions stay human |
| B: Business | Two types of user, one queue for assessors, and approvals the school sets up itself |
| C: Data | 46 tables that can hold many schools (42 from the first design, 4 added while building); original files, answers and GPS readings are never changed |
| C: Application | A Go server with separate modules on three levels, and a React PWA that keeps working offline |
| D: Technology | The school’s own server first; the cloud when several schools join |
| E, F: Roadmap | Three releases, plus a four-stage plan for suggestions based on history |
| G, H: Governance | Formula changes, score overrides and decisions all pass an approval workflow |

## Architecture vision (Preliminary and Phase A)

A student applies once, online, and the school can show exactly why that student was or was not recommended. Today neither is true, because data is retyped into Excel and each assessor judges by hand.

The school charges no tuition. The aid helps with transport, uniforms, books and living costs. This system decides only whether a student receives it, not how much.

### Goals and measures

| Goal | Measure of success |
| --- | --- |
| Main aim. Aid reaches the right students | Students given aid wrongly and students missed, counted each period and falling year by year |
| G1. Remove retyping | Applicants enter all of their own data |
| G2. Score consistently | The same data and rubric version always give the same score |
| G3. Shorten the cycle | Days from submission to survey list, compared with last year |
| G4. Make decisions traceable | Every status change has an actor, a time and a reason |
| G5. Protect family data | Only staff assigned to the program can open an application |

### Scope

**In scope:** application intake, document upload, home location, automatic checks and first scoring, evidence review, home survey records, approval workflow, final decision, reporting, and suggestions from past cases.

**Out of scope for now:** the amount of aid and its payment, linking to government databases, charts of improvement over the years, and automatic reading of SKTM scans and photos. The design leaves room for each.

### Principles

1. **The system recommends and people decide.** No student is rejected by a score alone.
2. **Enter once, at the source.** Families enter their own data; staff correct it through a revision request.
3. **Derive, don’t ask.** Income per person and number of dependents are calculated from the household list.
4. **Rules are data.** Weights and thresholds sit in a versioned rubric, so changing them needs no new code.
5. **Start with one of everything.** A second server, service or database is added only when a measured limit is reached.
6. **Keep the original.** Files, form answers and GPS readings are stored as received. Corrections and checks are added beside them.
7. **Automation may pass a case forward; only a person may stop it.** Every step can become automatic, but a person signs each rejection and the final list.
8. **Excel goes in, and comes out only as the result.** Every step between is done in the system, so the rules and the history cannot be bypassed. The form for home visits is the one exception.

### Stakeholders

| Stakeholder | What they need from the system |
| --- | --- |
| Applicant: the student with a parent or guardian | A simple phone form, clear status, a reason for the result |
| Assessor | One queue, with evidence, score and hints on one page |
| Approver: an assessor named in the workflow | A list ready to sign, with a defensible record |
| School IT | One thing to deploy, back up and monitor |

## Business architecture (Phase B)

Applicants submit all the proof themselves, and assessors handle everything after that in one backoffice. Nobody at the school retypes a paper form.

![Applicants send all the proof; assessors work it through one queue](images/process.png)

*Target process · 2 types of user, with the application status after each step*

An application with unclear evidence goes back to the applicant with a note. A family can also withdraw at any point before the decision.

### Users

There are two types of user. **Applicants** use the phone app. **Assessors** use the backoffice page, where they check evidence, visit homes, propose results and, if the workflow names them, approve.

In release 1 every assessor also manages users, settings and the approval workflow. Help for families without a phone is a task an assessor does at the school, not a separate role.

### Roles and rights

A role alone gives nothing. A person has one or more roles, a role has rights, and each right has a **reach**: only their own application, only the visits assigned to them, or the whole school. All of this is stored as rows, so the program asks for a right and never for the name of a role.

**Release 1 has two roles, Applicant and Assessor.** They are created with the school, and whoever adds a user can only pick one of them. Nobody can add a role or change its rights, not even through a fault in the app, because the database refuses it. Both roles start with this matrix:

| Right | Applicant | Assessor |
| --- | --- | --- |
| Fill in and send an application | Own | no |
| See an application and its files | Own | School |
| Check evidence, ask for a correction, recommend | no | School |
| Open a full NIK, with a reason | no | School |
| Record a home visit | no | Assigned |
| Choose who visits | no | School |
| Ask for a score override | no | School |
| Propose a formula | no | School |
| Propose a result or a reopening | no | School |
| Download the results | no | School |
| See the numbers of a period | no | School |
| Load the student list | no | School |
| Open and change aid periods | no | School |
| Change kinds of evidence and visit questions | no | School |
| Change the approval workflow | no | School |
| Add users and give them a role | no | School |

**Approving is not in the matrix**, because the approval workflow names the people who may agree.

**Ready for more roles.** The rights are already separate, so a later release can split the assessor’s work, for example into an admin who manages users and a principal who only reads. That takes a few new rows, one database permission and a screen; no table has to change. Someone with two roles will have the rights of both, with the widest reach. This was tried on the test database.

**What two roles mean for control.** Any assessor can add users and change who approves. Every change of the workflow is kept as a new version, so it can be seen afterwards but is not prevented. Give the role to few people in release 1.

Each request passes three checks, and anything not allowed is refused:

1. **May this person do this at all?** Every route names the right it needs. The server reads the person’s rights from the database on each request, so a removed role stops working at once.
2. **May they do it to this record?** The reach limits the rows that are read or changed. A record outside the reach looks as if it does not exist.
3. **Is it allowed now?** The status of the case and the approval workflow decide, as described in this document.

Some rules hold whatever the matrix says, because the database enforces them:

- A family’s account can only ever reach its own application, and can hold no other right.
- One account is never both applicant and staff. A staff member who is also a parent uses a second account.
- Nobody reaches another school.

The app hides buttons a person cannot use, but that is only for comfort; the server decides. The server also refuses to switch off the last assessor. Before each release, an automatic test calls every route with every role, and compares the answers with the matrix.

### Application status

| Status | What the applicant sees | What the assessor does next |
| --- | --- | --- |
| DRAFT | Not sent yet | Nothing |
| SUBMITTED | Received | Nothing; the system checks and scores it |
| REVISION | Please correct, with a note | Waits for the applicant |
| VERIFIED | Being reviewed | Checks the evidence |
| SURVEY | Home visit planned | Visits the home and records the result; skipped if the period needs no visit |
| SURVEYED | Being reviewed | Proposes a result |
| DECIDING | Being decided | Approvers agree, or return it with a note |
| APPROVED | Aid granted | Nothing |
| REJECTED | Not granted, with the reason | Reopens it if there is good reason |
| WITHDRAWN | Withdrawn | Nothing |

**One open application at a time.** While an application is open, the student cannot start another, in any aid period. The app shows the open one and its status instead, and the open one is not cancelled.

**After a rejection,** only an assessor can reopen the application, with a reason and approval. It returns to the applicant for correction and starts a second round. The evidence, survey and decision of the first round stay on record. Without reopening, the student can apply again in the next aid period.

### Gaps from today to target

| ID | Today | Problem | Target | Release |
| --- | --- | --- | --- | --- |
| R1 | Students hand in paper forms and SKTM | Missing files are found late | Online form that accepts an application only with house photos, home position and consent; the SKTM can be added | 1 |
| R2 | Operator types each student into Excel | Slow, with input errors | Family enters the data; the system checks it, and an assessor asks for a correction if needed | 1 |
| R3 | Assessor scores by hand | Inconsistent between assessors | Automatic score from one versioned rubric, shown criterion by criterion | 1 |
| R4 | Assessor builds the survey list | No visible reason for the order | Ranked list; overriding the system requires a written reason | 1 |
| R5 | Shortlisted students get a home survey | No standard record is described, so visits may not be comparable | One form, on the site or in Excel, stored with the application; photos on the site | 1 |
| R6 | School decides from the survey result | Weak record if a family appeals | One decision page with quota, evidence, score and survey, signed through the workflow | 1 |
| R7 | No status channel is described (assumed: families ask the operator) | Families wait without knowing where they stand | Status page, plus a notice at each change | 1; notices in 2 |
| R8 | No home location record is described | Visits are hard to plan, and need by area is unknown | Village, address and map pin, checked on Google Maps and confirmed at the visit | 1 |
| R9 | Past results stay in old Excel files | Experience is not reused when scoring | Suggestions from similar past cases, shown beside the score | 3 |
| R10 | Excel carries the data between steps | Copies differ, and nobody can see who changed what | Excel is accepted as input; only the results and the home visit form come out | 1 |

### Excel goes in, and comes out only as the result

Data copied into a spreadsheet loses its rules and its history. Each thing Excel does today therefore has a page in the system.

| Done in Excel today | Done in the system |
| --- | --- |
| Typing in applicants | The applicant’s own form |
| Sorting and filtering the list | The assessors’ queue, ranked by score |
| Notes and coloured cells | Checks and written reasons on each case |
| Sending a list for agreement | The approval workflow |
| Counting per period | The period page |

**In:** the student list and the results of past years. Each file is checked row by row before it is accepted. Families without a phone are entered through the same form, with an assessor’s help.

**Out:** one Excel file, from the results page. It holds decided cases only, with student number, name, class, result, reason and date. It leaves out income, addresses and photos. The file is made from one database view, `result_list`, which cannot show an undecided case. Every download is written to the history.

Only one other page has a download: the form for home visits, which comes back into the same records. A person can still retype or photograph a screen, so the rule works because Excel is no longer needed, not because copying is impossible.

### Checking that aid reaches the right students

Two mistakes are possible, and the system counts both for every aid period.

| Mistake | How it is found |
| --- | --- |
| Given wrongly: the student received aid, but the family was not eligible | The home visit, or a random visit after the decision |
| Missed: the student was rejected, but the family was eligible | Random visits to about 10 low-scoring families |

Release 1 shows them as plain numbers on the period page, from the view `analytics.targeting`. Without any home visits neither mistake can be seen, so the random visits should stay even if the survey becomes optional.

## Data architecture (Phase C)

The data model separates three things that Excel mixes together: what the family declared, the rules used to score it, and what people decided. Each can then be checked, repeated or corrected without touching the others.

![Everything about one request hangs off the application record](images/data-model.png)

*Logical data model · 21 tables*

These are the 21 core tables. The [ERD](erd.md) shows all 42, with every column and link. The other 21 are described in their own sections: 2 for roles and rights, 1 for encryption keys, 5 for evidence, 1 for the home visit form, 1 for area need, 5 for approvals and 6 for history. All scripts are in [Database schema](database-schema.md).

### Design decisions

| Decision | Why |
| --- | --- |
| Household data belongs to the application, not the student | A family’s situation changes each year; last year’s record must not change with it |
| Household members are rows, not totals | Income per person and dependents are calculated, so they cannot contradict the list |
| Each score keeps its raw value, points and rubric version | Any past result can be explained and recalculated |
| System and assessor recommendations are separate columns | Overrides stay visible and can be used to improve the rubric |
| Files sit in object storage; the table keeps a key and a SHA-256 hash | The database stays small, and a changed file is detected |
| The NIK is stored encrypted with a keyed hash beside it; the family card (KK) number is stored only as a keyed hash | The school can read a NIK back when it must, and the same person and siblings are found without opening anything |
| `school_id` is on every table a school owns, and starts every key and link | Many schools can share one database without mixing records, and large tables can later be split by school |
| Every record key is a random UUID v4 | Data from different servers can be combined without renumbering, and phones can create records offline |
| A score override is its own row beside the calculated score | The original score is never lost |

### Rules the database enforces

These hold even if the application code has a bug. The refusals were tested on PostgreSQL 16.

- One application per student per aid period, and only one open application at a time. A NIK can be in only one sent application per period.
- A submitted application must have its housing, parent and social-aid answers filled in.
- Score bands cannot overlap, and criterion weights must add up to 100 before a rubric goes live.
- A live rubric cannot be edited; a change means a new version.
- Rejecting a student, or going against the system’s recommendation, requires a written reason.
- An application is accepted only with outside and inside house photos, a home position and consent, with any other file the period requires, and within the file limits.
- The history table accepts new rows only; updates and deletes are refused.
- A decision, score override, new formula or reopening takes effect only after its workflow has agreed. If the period requires a home visit, aid cannot be proposed before it.
- A period cannot switch formula after its first decision.
- The server working for one school cannot read or change the rows of another.
- Original files, form answers, GPS readings and checks cannot be changed or deleted by the app.

Allowed status changes are checked in one place in the application code, inside the same transaction that writes the history row.

### Who is the applicant

No single number decides who an applicant is. The system puts several clues beside each other, and an assessor confirms the person before recommending a result.

| Clue | Where it comes from | What the system does |
| --- | --- | --- |
| Student number (NIS) | The sign-in, from the school’s student list | Links the request to one student |
| Name | The form and the student list | Shows whether they are the same |
| NIK | The form, and the student list if the school has it | Refuses a NIK already used in this period; compares it and the birth date inside it with the student list, and warns about a difference |
| Family card (KK) number | The form | Finds siblings and the same household |

- **The form asks for the NIK but accepts an empty field.** The assessor then confirms the person another way, for example from the family card or at the home visit.
- **A NIK that differs from the student list never rejects anyone.** It marks the case for the assessor, because a family can easily type a parent’s NIK by mistake.
- **A NIK can be used once per period.** A second application with the same NIK cannot be sent until the mistake is corrected.

### Storing the NIK

The full NIK is stored encrypted, so the school can read it back when it must, for example for an official report. Encrypted values cannot be compared or searched, so a keyed hash is saved beside each one.

| Saved | Used for | Who sees it |
| --- | --- | --- |
| Full NIK, encrypted (AES-256-GCM) | Reading the number back | Someone with the right to open it, who gives a reason; each opening is written to the history |
| Keyed hash (HMAC-SHA-256) | Finding the same NIK in the period, and comparing it with the student list | Nobody |
| Last 4 digits | Checking against a card on the case page | Assessors |

**The key table.** Every deployment has its own table, `encryption_key`, with separate keys for each school it serves. The keys in it are locked by a master key that belongs to that deployment and stays outside the database: a protected file on the school’s server, or the provider’s key service in the cloud. With the master key in the database as well, one stolen backup would open every NIK.

- **A lost master key means the NIKs are lost.** The head of the school keeps a sealed copy, apart from the backups.
- **Changing the master key is quick.** Only the few keys in the table are locked again; no NIK has to change.
- **Each encrypted NIK is tied to its own row.** Copied to another student, it no longer opens.
- **This protects a stolen database or backup.** It does not stop someone who controls the running server, so access to that server stays limited.

**One NIK, one sent application per period.** The form checks the NIK as soon as it is filled in, and the database refuses the second application when it is sent, even if two arrive at the same moment. The family reads that this NIK is already used and that they should contact the school, but not who used it. Assessors see both applications. Once the family with the wrong NIK has corrected it, the other can send theirs. A NIK left empty cannot be checked, so the assessor adds it when the family can show a card, and the same check runs.

**Why a hash and not a Bloom filter**

| Question | Keyed hash with a unique index | Bloom filter |
| --- | --- | --- |
| Is this NIK used? | An exact yes or no | “No” or “perhaps”, so a family could be stopped by mistake unless a second check follows |
| Two sent at the same moment | The database refuses one | It cannot refuse anything |
| Withdrawn or corrected | Free again at once | An entry cannot be removed without rebuilding the filter |
| Speed | 0.04 ms among 1,000,000 applications in one period, in a test | Also fast, with no gain a person would notice |

The hash needs a secret key because a NIK follows a known pattern. Without one, somebody could try every possible number until the hash matches.

Encryption, opening, a wrong master key, a copied value, a new master key and two applications sent together were all tried on the test database with made-up numbers. A full copy of that database contained no readable NIK or key.

### Evidence from the applicant

The applicant submits all the proof, so an assessor can judge the case without asking for more.

| Evidence | What it shows | What the assessor checks |
| --- | --- | --- |
| SKTM, if the family has one, as 1 photo or 1 PDF | The village office confirms the family cannot afford the costs | Name, number, date, issuing village and stamp |
| House photos, outside | The home exists, and its outer condition | Whole front visible in one of them; roof and walls; taken at the home |
| House photos, inside | Living conditions | Every room, including the bathroom; floor, walls and furniture |
| Home position | Where the family lives | Pin matches the photos, the village and the satellite view |
| Consent | A parent or guardian agrees | Name and relation |

The list of required files is a setting of each aid period. It starts with the house photos only. The SKTM is optional; a period can require it, or the family card, income proof and KIP, PKH or KKS card. The form asks families to keep people out of the photos.

The assessor records floor, wall and roof material as fixed choices, not free text. These answers do not change the score now, but they are ready to train automatic photo checks later.

### Adding photos, and new kinds later

Sending photos works like a chat app. House photos form two albums, outside and inside, with up to 10 photos between them.

1. The applicant takes photos, or picks several at once.
2. Each photo has a caption line below it. Quick captions such as Kamar tidur or Kamar mandi fill it with one tap, and the applicant can type instead.
3. Photos can be removed, retaken or put in another order until the form is sent. Before sending, the app asks whether every room is there, including the bathroom.
4. The assessor sees both albums in that order, with the captions, and can ask for one photo again with a note.

| Kind | Files per applicant | Caption |
| --- | --- | --- |
| SKTM | 1 photo or 1 PDF; several pages go in as one PDF | None |
| House photos | 10 in total, with at least 1 outside and 1 inside | Optional |
| Family card, if the period asks for it | 1 | None |
| Income proof, if asked for | 3 | Optional |
| KIP, PKH or KKS card, if asked for | 3 | Optional |
| Other | 3 | Required |

A retake replaces the earlier photo in the album and does not count. Captions are fixed once the form is sent, unless it is returned for correction.

**A new kind is a setting, not a new version of the app.** Each kind is one row in `evidence_type`: its label and instructions, photo or file, the smallest and largest number, the caption rule, the quick captions, and whether the phone’s position is saved. The app builds its upload screen from these rows. In a test, a new kind named water source, with two photos and required captions, was added as one row, and the database applied it at once.

A behaviour the app has never had, such as video, still needs programming.

### Keeping the data lossless

The system stores what it receives, byte for byte, and adds everything else beside it.

![Originals stay untouched; every check is added beside them](images/evidence.png)

*Evidence · 3 tables of originals, with checks and automation settings beside them*

- Photos and documents are not resized or compressed. Small previews are separate copies.
- A retaken photo is a new file linked to the old one.
- A position is recorded even when the phone refuses, with the reason.
- Each check keeps its full output and the version of the rule or model that made it.

**Photos arrive without their location.** Phones remove the position from a photo before a website receives it, on [Android](https://www.androidauthority.com/android-photo-picker-location-3683074/) and, for new camera photos, on [iPhone](https://bugs.webkit.org/show_bug.cgi?id=263192). The app therefore records the phone’s position itself at the moment the photo is taken.

**Lossless does not mean forever.** These are photos of children’s homes. Originals are deleted 2 years after the decision, unless the family agreed to longer use for training automatic checks. That is a separate choice on the consent form, and refusing it does not affect the application.

### Home location (GIS)

The home position is evidence for the assessor and a source of maps. It does not change the score in release 1, but the data needed to let it do so later is saved from the first day.

**How it is captured**

1. The first screen explains why location is needed. When the applicant taps Start, the phone asks for permission and the app records the position. A website cannot switch location on by itself.
2. The app records the position again with each photo.
3. The applicant confirms the home on a map and adds the village and address. If the position is refused or wrong, the applicant places the pin by hand. A home position is required.
4. The assessor’s phone records the position at the home visit.

| Use | Detail shown | Who sees it | Release |
| --- | --- | --- | --- |
| Check that the pin is right | Exact pin, photo positions, Google satellite view | Assessor | 1; Google views in 2 |
| Hint beside the score | Kilometres to school and level of need in the area | Assessor | 1 |
| Plan visits by grouping nearby homes | Exact pin | Assessor | 2 |
| See need by village | Totals; villages with fewer than 5 applications are hidden | Assessors, approvers | 3 |
| Compare years | District totals | Assessors, approvers | 3 |

**Checking the place on Google Maps.** Each case page has two ways to check a pin:

- **Open in Google Maps** shows the pin, the satellite view or Street View in a new tab. These are [plain links that need no key and cost nothing](https://developers.google.com/maps/documentation/urls/get-started).
- **A satellite map inside the page** uses the Maps JavaScript API with the school's key (`AID_GOOGLE_MAPS_KEY`). Leaving the key empty switches it off, and the page then shows only the coordinates.

The satellite view is the same kind of picture Google Earth shows, so a separate Earth connection is not needed. The assessor then records the place as right, unclear or wrong, and that answer is saved as a check.

The same map component lets a family place the pin on their phone. Google then receives the map area being viewed and the device's internet address, never a name, NIK or any other data. The consent wording says so. It needs an internet connection; without one, the pin step takes typed coordinates.

**How distance is measured.** The server measures a straight line from home to school, with no outside map service. Where the road is much longer, for example around a river, an assessor can enter the road distance and that figure is shown. Home means where the student lives during term.

**Checks that only raise a hint**

- The pin lies outside the chosen village.
- GPS accuracy is worse than 100 metres.
- The applicant’s pin is far from the photos or from the home visit; 200 metres is the proposed limit.
- A photo was not taken in the app, or the same file appears in another application.

The first check must stay a hint because village boundaries are often approximate. A November 2026 report put formally settled boundaries at [12,622 of 75,266 villages, or 16.77%](https://www.metrotvnews.com/read/N4ECvmGV-akurasi-peta-batas-desa-diperkuat-lewat-ilaspp).

**Reference data.** Villages use the Ministry of Home Affairs region codes; the latest version found is [decree 300.2.2-2430 of 2025](https://github.com/cahyadsn/wilayah). Boundaries come from the Geospatial Information Agency (BIG), loaded only for the districts the school serves.

**Finding poor areas.** Each home visit adds to a picture of need by village: how many homes were visited and what share was found eligible. It covers only families who applied, so it should be read beside official statistics before an area is called poor.

### Letting areas affect the score later

This can be switched on from the settings screen, without new software, because three parts are ready from the start:

1. **The value.** The table `area_index` holds a level of need from 0 to 1 for a village, district or regency, with its source: the school’s own visits, official statistics or a manual entry. A village without a value uses its district, then its regency.
2. **The history.** Every scored case saves its area need and distance, even though neither counts yet. The effect can therefore be tested on past cases first.
3. **The formula.** Area need and distance are criteria that already exist but carry no weight. An assessor gives one a weight in a draft formula, previews who would move up or down, and sends it for approval.

The preview matters here, because scoring by area can put a better-off family in a poor village ahead of a poor family elsewhere. A small weight, such as 10, limits that effect.

### Many schools in one database

The first server holds one school, but the data is stored as if there were many. Nothing has to be redesigned when the second school joins.

| Layer | How schools are kept apart |
| --- | --- |
| Rows | All 39 tables a school owns carry its `school_id` |
| Links | A record can only point to records of the same school |
| Access | The server names one school at the start of each transaction, and PostgreSQL shows only that school’s rows; with no school named, it shows none |
| Files | Each school has its own folder, named by its UUID |
| Settings | Each school has its own users, aid periods, quota, formula, approval workflow and automation levels |
| Shared by all | Only the official region list and the server’s own setup record |

This was tested with two schools: reading, changing and linking across schools were all refused or returned nothing.

### First-time school registration

1. On first start the database is empty, and the server offers only a setup page.
2. The server prints a one-time code on its own console, valid for 24 hours. Only someone with access to the server can register the school.
3. The first assessor enters the code, the national school number (NPSN), the school’s name, web address and map position, and their own account.
4. The system creates the school with a UUID v4 that never changes, and makes its encryption keys. The code stops working, and a one-school server refuses a second registration.
5. The first assessor loads the regions, imports students and adds the other assessors. One of them proposes the first formula, and the first assessor approves it.

In the cloud, the platform operator issues the same kind of code to each new school. The NPSN is unique, so one school cannot be registered twice.

### Moving a school to another server

1. Update both servers to the same version, then switch the old one to read-only and take a backup.
2. Export that school’s rows and its file folder.
3. Load both into the new server. Every UUID and file path stays the same.
4. Compare the row count and checksum of every table.
5. Point the same web address to the new server. Keeping the address matters, because phones store offline drafts per address.

The move was tested on a small sample: one school was loaded into a database that already held another, and all 40 tables matched. The school’s keys travel with its rows, locked by a one-time transfer key that is sent by a separate route. The new server locks them again with its own master key, so no NIK or hash has to change.

### Personal data

Indonesia’s data protection law (UU 27/2022) lists [children’s data and personal financial data](https://perpajakan.ddtc.co.id/sumber-hukum/peraturan-pusat/undang-undang-27-tahun-2022) as specific personal data. This system holds both, so the rules below are part of the first release.

| Requirement | How the design meets it |
| --- | --- |
| Parent or guardian consent for children’s data (Article 25) | A `consent` row with the wording version; submission is blocked without it |
| Right to object to decisions made only by automation (Article 10) | An assessor reviews every application and a person signs every decision |
| Only necessary data | The NIK is encrypted and shown as its last 4 digits; the KK number is never stored in full; scans, addresses and exact pins are visible only to assigned staff, and the results file carries no address or income |
| Limited retention | Scans, photos, GPS readings, home addresses and map pins deleted 2 years after the decision, all other personal records after 5 years (proposed periods); a controlled yearly clean-up is the only exception to the append-only history |

### Size

Assuming 500 applications per period with 8 original files of about 5 MB each, one period adds about 20 GB of files. If every family used the full limit of 1 SKTM and 10 house photos, it would be about 28 GB. The database grows by about 28,000 small rows (13 MB), far below what one PostgreSQL server handles. Growing to billions of rows covers the long term.

## Application architecture (Phase C)

One modular application is enough. Splitting it into services now would add deployment and monitoring work without solving any problem the school has.

![One flow orders the steps, and the steps share separate building blocks](images/application.png)

*Application components · 3 levels, with the number of tables each module owns*

Calls go down only: Case flow calls the steps, and the steps call the building blocks. No module calls another on its own level or above it. Each writes only to the tables it owns, so it can be changed, replaced or moved out without touching the rest.

| If this changes | Change only this |
| --- | --- |
| A new kind of photo or file, its limit or its captions | Settings of Evidence; no code |
| Who approves, in what order, and how many levels | Settings of Approval; no code |
| Weights and thresholds | A new formula version in Scoring; no code |
| The home survey is dropped | The survey rule of the aid period; no code |
| The order of the steps, or a whole new step | The list in Case flow, plus the new step’s own folder |
| A check becomes automatic | One new check in Review, then its level in the settings |
| Another map, file storage or message provider | One adapter |
| What an applicant or assessor sees | The page in the web app; the server stays the same |

The database keeps links between tables of different modules, because a broken link would be worse than a shared database. Only code is forbidden to cross.

### How the code is organised

Each module is a folder that can be changed, tested or moved out without touching the others. The pattern is a modular monolith with ports and adapters.

| Part of a module | What it holds | May use |
| --- | --- | --- |
| Domain | Rules and types, such as status changes and scoring | Nothing else |
| Service | One function per use case, and the interfaces (ports) it needs | Domain |
| Store | SQL through sqlx | Service interfaces |
| Handler | Echo routes; turns requests into service calls | Service |

Five smaller patterns carry the parts most likely to change:

- **Pipeline** for the order of the steps. Every step has the same small interface, so one can be added, moved or skipped.
- **State machine** for the application status, in Case flow only, so no screen or step can invent a status change.
- **Strategy** for score criteria and evidence checks. A rule, a trained model or a person can answer the same check, which is how a step becomes automatic.
- **Unit of work** for each request: one transaction, limited to one school.
- **Adapter** for files, maps and messages, so one provider can be swapped for another by configuration.

A module never reads another module’s tables; lists that combine modules, such as the queue, read prepared read-only views. It declares a small interface for what it needs, and the main program connects the two. An automated test fails the build if a module imports another one directly. A step only reports that it has finished and with what outcome; Case flow decides what comes next.

**Planned project layout**

```text
aid/
  CLAUDE.md              rules for anyone, or any assistant, writing code here
  compose.yaml           development and school server setup
  docs/                  this document and the database schema
  server/
    cmd/server/          starts the program and connects the modules
    migrations/          the database scripts, in order
    internal/
      platform/          database, files, messages, web
      contract/          small shared types, no logic
      caseflow/          order of the steps, status, aid periods
      steps/
        intake/          form, household, consent
        scoring/         formula, score, override
        review/          checks by people, rules or models
        survey/          home visits
        decision/        quota, final list, result
      blocks/
        identity/        school setup, users, students
        evidence/        kinds, files, albums, captions
        location/        pins, regions, maps
        approval/        workflows, requests, votes
      insight/           reports, need maps, suggestions
  web/
    src/applicant/       phone pages
    src/backoffice/      assessor pages
    src/features/        one folder per module, used by both
    src/shared/          API client, common parts
```

**The order of the steps is one list.** This is the planned shape in Go:

```go
type Step interface {
	Name() string
	Needed(c Case) bool
	Start(ctx context.Context, c Case) error
}

flow := caseflow.New(scoring, review, survey, decision)
```

Intake hands over a sent form, and the flow starts the first step. Moving a step means moving a word in that line. A survey that is not needed answers no to `Needed`, and the flow goes on to the next step.

**Coding rules**

- Names carry the meaning, and comments are rare: only for a reason the code cannot show.
- A function does one thing. A handler holds no rules, and a store holds no decisions.
- A change to one module should not need a change in another.
- Every rule in a domain has a test. Every store is tested against a real PostgreSQL.

### Development with Docker Compose

One command, `docker compose up`, starts everything a developer needs. The same file runs the school’s server, so both behave alike.

| Service | What it runs | Development | School server |
| --- | --- | --- | --- |
| `db` | PostgreSQL with PostGIS | yes | yes |
| `files` | SeaweedFS, S3 protocol | yes | yes |
| `server` | The Go program; applies new database scripts at start | yes, restarts on change | yes, fixed version |
| `web` | The React app | yes, updates on save | no; built files are served by `server` or Firebase |
| `proxy` | Caddy with HTTPS | no | yes |
| `backup` | Nightly and hourly copies | no | yes |

Compose profiles named `dev` and `school` select the services. Passwords come from an `.env` file that is never committed. The master key is a separate file that only the server container can read.

On the school server, only `proxy` is open to the network. The database and the file storage can be reached only by the other containers.

### How the first score is calculated

Scoring is a weighted sum of six criteria, and parents’ income weighs most. Each criterion earns 0 to 4 points, so the total always falls between 0 and 100.

```latex
\text{score} = \sum_{i=1}^{6} w_i \times \frac{p_i}{4}, \qquad \sum_{i=1}^{6} w_i = 100
```

| Criterion | Weight | 4 points | 3 points | 2 points | 1 point | 0 points |
| --- | --- | --- | --- | --- | --- | --- |
| Parents’ income per household member ÷ poverty line | 40 | up to 1.0 | up to 1.5 | up to 2.0 | up to 3.0 | above 3.0 |
| Household members in education | 15 | 4 or more | 3 | 2 | 0 or 1 |  |
| Work of the parent who earns most | 15 | none | informal |  | contract | permanent |
| Housing | 15 | rented | shared with relatives |  |  | owned |
| Holds KIP, PKH or KKS | 10 | yes |  |  |  | no |
| Parents living | 5 | neither | one |  |  | both |
| Area need | not used yet |  |  |  |  |  |
| Distance to school | not used yet |  |  |  |  |  |

Parents’ income means the income of the father and mother, or of the guardian. Income of other household members is recorded and shown to the assessor, but not counted.

The weights, bands and thresholds are a proposed starting point. The school should run last year’s Excel data through them and adjust before going live.

The poverty line is stored in each rubric version. The national figure for March 2026 is [Rp 669,235 per person per month](https://finance.detik.com/berita-ekonomi-bisnis/d-8605271/batas-garis-kemiskinan-naik-jadi-rp-669-235-per-kapita); the school may prefer its provincial figure.

The SKTM is optional and not a criterion. Assessors see it when a family sends one, and a family without one does not lose points.

| Score | System recommendation | What the assessor does |
| --- | --- | --- |
| 60 and above | Survey | Confirm, or reject with a reason; without a visit, propose approval |
| 40 to below 60 | Review | Read the case and choose, with a reason |
| Below 40 | Low priority | Reject or send to survey, either with a reason |

**Worked example.** The parents of a family of five earn Rp 2,400,000 a month, or Rp 480,000 per person, which is 0.72 of the poverty line. The father’s work is informal, two children are in school, the house is rented, the family holds a KIP and both parents are living.

The score is 40 + 7.5 + 11.25 + 15 + 10 + 0 = **83.75**, so the system recommends a survey.

### Adjusting the formula

The school changes the formula on a settings screen, without new software. It can change the weights, the bands behind each 0 to 4 points, the poverty line and both thresholds, leave a criterion out, and bring in one that is not used yet, such as area need.

1. An assessor copies the current formula into a draft and edits it. The weights must still add up to 100.
2. A preview scores the current applicants with the draft and lists who would move above or below a threshold.
3. The approvers in the formula workflow agree, with a note saying why.
4. The approved version is frozen. A later change starts a new draft.

A change normally applies from the next period. During an open period, everyone is scored again with the new version, and only before the first decision, so no two applicants are judged by different formulas.

A question the form does not ask yet still needs a software update, because the form has to collect it.

### Overriding one student’s score

Staff can override the points of one criterion or the whole score when the formula misses something real, such as a recent house fire.

1. The assessor enters the new value and a written reason.
2. The approvers in the override workflow agree. Until then, the calculated score counts.
3. The list ranks by the final score, marks it as overridden and still shows the calculated score.

In the worked example, changing the housing points from 4 to 0 lowers the final score from 83.75 to 68.75. The calculated 83.75 stays visible.

An override can be revoked, but not edited or deleted, and none is accepted after the decision. If the family’s data is wrong, staff correct the data instead, and the score is calculated again.

If more than about 10% of scores in a period are overridden, the formula itself needs a review. Suggestions from history are not affected, because they learn from family data and survey results, not from scores.

### Backoffice for assessors

Assessors work from one queue that always shows what needs action next.

- **Queue:** grouped by status with counts, sorted by score or by waiting time, and filtered to an assessor’s own cases.
- **Case page:** Both photo albums with captions, SKTM if there is one, and map on the left; identity clues, family data, score per criterion, hints and history on the right. Nothing opens in another system except the optional Google view.
- **Next case:** one action records the answer and opens the next case. Common actions have a keyboard shortcut.
- **Bulk actions:** assign home visits, and sign a list of proposals at once.
- **No double work:** a case shows who has it open, and a saved change is never overwritten.

This works the same on the school’s own server. Assessors inside the school network can continue even when the internet is down; new applications, messages and Google views then wait for the connection.

### Approval workflow

Each school decides who approves what on a settings screen, without new software.

| What needs approval | Set at registration |
| --- | --- |
| Final decision: aid given or not given | One step, approved by the first assessor |
| Score override | One step, approved by the first assessor |
| New formula version | One step, approved by the first assessor |
| Reopening a rejected application | One step, approved by the first assessor |

For each step, the school chooses the assessors who may approve, how many of them must agree, and whether someone may approve their own proposal. For example, a decision could need one of two senior assessors first, and then the principal.

- An approver agrees, or returns the proposal with a note. Only the proposer can cancel it.
- A workflow that has been used is not edited. A change creates a new version for later proposals.
- The database itself refuses a decision, override, formula or reopening that its workflow has not agreed.

A school with a single assessor must allow people to approve their own proposals, which removes the second check. The settings screen warns about this.

### Automating each step

Any step can move from manual to automatic without changing the data model, because people and machines record their answers in the same form.

| Step | Release 1 | Possible automation later |
| --- | --- | --- |
| Completeness | Automatic | Ask for a new photo at once if one is dark or blurred |
| SKTM, when sent | Assessor | Read the text and compare name, date and village with the form |
| House photos | Assessor, with hints | Recognise outside, inside and the room; suggest floor, wall and roof |
| Location | Assessor, with hints | Compare pin, photo positions and village |
| Score | Automatic |  |
| Selection for a home visit | Assessor | High scores with every check passed go straight to the visit list |
| Visit planning | Assessor | Group nearby homes into visit days |
| Final decision | Approvers | Prepare the full list within the quota, for approvers to sign |

Each school sets a level per step. **Manual** means a person checks. **Assist** means the machine’s answer appears beside the question. **Auto** means a clear pass goes on by itself, while anything doubtful still goes to a person.

A step moves to Auto only with a named approver. The proposed test is at least 200 cases answered by both, 95% agreement, and no more than 1% wrongly passed. The view `analytics.check_agreement` reports these figures.

A person always signs rejections and the final list, because the law gives people the right to object to decisions made only by a machine.

### The home visit form

An assessor fills in the visit on the site, on a phone or a computer. Where there is no signal, or where paper is easier, the same form can be downloaded as an Excel file, filled in, and uploaded again.

**The questions are settings**, like the kinds of evidence. The school can add, change or switch off a question, and both the site and the Excel file follow. The form starts with these:

| Question | Answer |
| --- | --- |
| Alamat sesuai dengan data? | Ya or Tidak |
| Jumlah orang yang tinggal di rumah | Number |
| Penghasilan orang tua per bulan (Rp) | Number |
| Pekerjaan orang tua | Text |
| Status rumah | Sewa, Menumpang, Milik sendiri |
| Jenis lantai, dinding, atap | One choice each |
| Kamar mandi | Sendiri, Bersama, Tidak ada |
| Catatan lain | Text, may stay empty |

Three parts are always there: whether the family’s data is right, what was found, and whether the family is eligible.

**An Excel file is never trusted.** A cell can hold a typing error, a shifted row or an old copy. So a person sees every answer beside what the family declared before it counts.

**The Excel way**

1. The assessor downloads a file with the visits assigned to them, one row per visit, with drop-down lists for the choices.
2. The file is filled in on a laptop, or printed and copied over later.
3. The assessor chooses the file on the site. The browser reads it, and nothing has been sent or saved yet.
4. The site checks every cell and opens the preview described below.
5. The assessor looks at each visit, corrects it where needed, and ticks “Sudah saya periksa”.
6. Only ticked visits are sent. The server checks them again and answers per visit: saved, or refused with the reason.

**The preview**

| The assessor sees | What it does |
| --- | --- |
| One card per visit, with the student’s name and address first | Shows at once when a row belongs to another family |
| Declared and found side by side, for example income, people at home and house status | Differences are highlighted |
| Red: missing answer, wrong choice, text instead of a number, visit date in the future, unknown column, formula in a cell | The visit cannot be ticked until it is corrected in the preview |
| Yellow: possible but unusual, such as an income ten times the declared one, or far more people than declared | The assessor confirms it or corrects it |
| Grey: already recorded, or assigned to someone else | Left out, with the reason |
| A tick box on each visit | There is no button to tick all. Changing an answer removes the tick |

The send button stays off until at least one visit is ticked, and shows how many are sent and how many stay behind.

| Rule | Why |
| --- | --- |
| Each row carries the number of its visit | An answer cannot land on another family |
| A visit from Excel is refused without the name and time of the person who checked it | Unreviewed data cannot enter, even through a fault in the app |
| The server repeats every check, and the database refuses missing, unknown or wrong answers, on the site and in Excel | The browser check helps the assessor, but it can be bypassed; these two cannot |
| Excel never overwrites a recorded visit | Uploading an old file twice does no harm |
| Corrections are made on the site, until the decision | Each change has a name and a time |
| Photos and the assessor’s position are added on the site | A spreadsheet is a poor place for them; approvers see when they are missing |

This is the one exception to the Excel rule, because the data comes back into the same record. The file contains names, addresses and declared income to compare, so it holds only the assessor’s own visits, and no scores or family card numbers. Every download and upload is written to the history. Assessors should delete the file after the upload.

The database rules were tested with made-up answers. Reading the file and the preview are part of the development. The filled-in file itself never reaches the server, so a harmful file cannot do damage there. A student list is loaded through the same kind of preview.

### Running without a home survey

Each aid period has its own survey rule, so the school can drop the home visit by changing a setting.

| Survey rule | What happens |
| --- | --- |
| Required (the starting value) | Aid can be proposed only after a completed visit in the same round |
| Optional | The assessor may go straight from checking the evidence to a proposal; the written reason says why, and approvers see that no visit was made |
| None | The visit screens are hidden, the SURVEY and SURVEYED statuses are skipped, and a score of 60 or more recommends a proposal instead of a visit |

A rejection never needs a visit. The rule is fixed once a period has its first decision, and surveys from earlier periods stay on record. The database applies both rules, and all three settings were tested.

**What the school gives up.** The visit is the only check made in person.

- Income and housing then rest on documents and photos alone, so income proof should become a required file.
- Suggestions from history learn only from survey results, so they stop learning and slowly go out of date.
- The picture of need by village gets no new data.

**Proposed way to get there.** Keep the visit for one full period, then compare each survey result with the score and evidence. If visits would have changed fewer than about 5 in 100 outcomes, switch to Optional. Keep about 10 random visits each period, so the school notices if the evidence becomes less reliable.

### Main API operations

| Operation | Used by | Status after |
| --- | --- | --- |
| `POST /setup` | Holder of the setup code | School registered |
| `POST /applications` | Applicant | DRAFT, or refused if one is open |
| `PUT /applications/{id}` | Applicant | DRAFT or REVISION |
| `GET /periods/{id}/form` | Applicant | unchanged; returns the kinds, limits and captions to show |
| `POST /applications/{id}/documents` | Applicant, assessor | unchanged |
| `GET /files/{id}` | Applicant, assessor | unchanged; returns the file itself |
| `GET /visits/form.xlsx` | Assessor | unchanged |
| `POST /visits/checked` | Assessor | SURVEYED for each checked visit that is accepted |
| `POST /applications/{id}/locations` | Applicant, assessor | unchanged |
| `POST /applications/{id}/submit` | Applicant | SUBMITTED, then VERIFIED once checked and scored |
| `GET /applications/{id}/status` | Applicant | unchanged |
| `GET /queue` | Assessor | unchanged |
| `POST /applications/{id}/checks` | Assessor | unchanged |
| `POST /applications/{id}/request-revision` | Assessor | REVISION |
| `POST /applications/{id}/survey` | Assessor | SURVEY, then SURVEYED with a result |
| `POST /approval-requests` | Assessor | DECIDING, for a decision |
| `POST /approval-requests/{id}/votes` | Approver | APPROVED, REJECTED, or REVISION after reopening |

## Technology architecture (Phase D)

Release 1 runs on one server at the school, in containers managed by Docker Compose. The proposed starting size is 4 processor cores, 8 GB of memory and two mirrored 500 GB SSDs, to be confirmed by a load test.

![The same programs start on the school server and can move to the cloud](images/deployment.png)

*Deployment · school server beside the cloud version*

Moving to the cloud changes where the programs run, not the programs. The Go server keeps no files or sessions on its own disk, so more copies can be added.

### Proposed stack

| Layer | Choice | Why |
| --- | --- | --- |
| Server | Go with the Echo framework and sqlx, one program for the API and the worker | Light enough for a school server, and one file to install |
| Phone and web app | React PWA with TypeScript | Installs from the browser and keeps working offline |
| API contract | OpenAPI | Generates the types for both Go and React, so they stay in step |
| Database | PostgreSQL 16 or newer, with PostGIS | Strong constraints, and map queries without a second database |
| Background jobs | [River](https://github.com/riverqueue/river) | A Go job queue that lives in PostgreSQL, so no extra server |
| Files | [SeaweedFS](https://github.com/seaweedfs/seaweedfs), later a cloud S3 service | Open source, runs on one server and speaks the S3 protocol |
| Maps | Google Maps JavaScript API in the browser; the key is a server setting | Building and hosting a local map file was too big a task; Google gives the satellite view as well |
| Deployment | Docker Compose behind Caddy | One command to deploy; HTTPS certificates renew themselves |
| Analytics, later | Python | Best library support for statistics and learning |

**Go rather than Rust.** The server mostly waits for the database and moves files. Go handles that easily, and it is quicker to learn and to hire for. Rust would pay off for heavy computation, which this system does not have.

**SeaweedFS rather than MinIO.** MinIO’s free server was [archived on 25 April 2026](https://github.com/minio/minio) and no longer gets fixes. That is too risky for scans of family documents. SeaweedFS is Apache-licensed, and its makers describe its one-server mode as fit for production. The app uses only the S3 protocol, so either one can be replaced by changing settings.

### PostgreSQL rather than MongoDB

MongoDB would keep a whole application in one document, so opening it takes a single read. The gain is too small to notice, and reports and safeguards would suffer.

Both shapes were measured inside PostgreSQL, with 200,000 made-up applications for 400 schools on a 2-core machine.

| What is read | Separate tables | One document per application |
| --- | --- | --- |
| One whole case | 1.2 ms | 0.2 ms |
| Average income per village, all schools | 1.6 seconds | 26 seconds |

One school’s queue, sorted by score, took 2 ms from the separate tables, and all 500 of its cases took 3 ms. MongoDB itself was not tested, and its own numbers will differ. On a phone, the photos and the connection decide how fast a page feels.

What would be lost:

- **Rules kept by the database.** Today it refuses a decision without approval, or a link to another school’s record. In MongoDB, the program would have to get this right every time.
- **Separation of schools.** MongoDB’s guide says that in a shared database it [must be enforced in the application](https://www.mongodb.com/docs/atlas/build-multi-tenant-arch.md).
- **All-or-nothing changes on one server.** MongoDB [offers these only on a replica set](https://www.mongodb.com/docs/manual/core/transactions-production-consideration/), which is more to run at a school.

Where a document fits better, the design already uses one. The form as sent, photo details and the full output of a check are stored as JSON in PostgreSQL.

### Running on the school’s server

| Need | Why | Proposed answer |
| --- | --- | --- |
| Reachable from home over HTTPS | Families apply from home, and phones allow GPS and offline use only over HTTPS | A public address with a domain, or an outbound tunnel if the internet provider gives none |
| Power protection | A power cut can damage data | A UPS that shuts the server down cleanly |
| Backups off the server | Theft, fire or disk failure | A second device at the school, plus an encrypted copy elsewhere |
| Encrypted disks | A stolen server must not expose families | Full-disk encryption |
| Monthly care | Security updates | One named person, with updates installed by one command |
| Work continues without internet | Assessors should not have to stop | The backoffice and the local map run inside the school network |

### Where the app is hosted

The server and all data stay on the school’s server. The app itself is only static files, so it can be served from two places with the same build.

| Option | Good for | Watch out for |
| --- | --- | --- |
| The school’s server | Assessors, who can keep working when the internet is down | Applicants depend on the school’s connection to load the app |
| Firebase Hosting | Applicants: the app loads quickly from anywhere | The server still needs a public HTTPS address |

The recommended start is both: applicants use Firebase, and assessors use the school’s server. Firebase holds no applicant data.

Both need addresses under one domain, for example `daftar.school.sch.id` on Firebase and `api.school.sch.id` on the server. Otherwise browsers treat the sign-in cookie as third-party and may block it.

### Working offline

Release 1 needs a connection and keeps drafts on the server. For visits without a signal, release 1 has the Excel form. The following arrives with release 2.

- A family can fill in the form without a connection. It is sent when the phone is online and the app is open.
- An assessor downloads the day’s visits, records results and photos at the home, and sends them later.
- The phone gives each new record its UUID v4, so sending twice never creates a duplicate.
- If someone else changed the record meanwhile, `lock_version` detects it and the user chooses which version to keep.
- Visit data is removed from the phone after it is sent or at sign-out.
- Full-size photos are sent in parts, so a weak connection continues where it stopped.

### When to scale

Each step waits for its signal. The limits are starting values.

| Signal | Step |
| --- | --- |
| More than about 5 schools, processor above 70%, or pages slower than 1 second for 5% of requests | Move to the cloud, with managed PostgreSQL and managed S3 storage |
| The cloud server reaches the same limits | Run 2 or more copies of the Go server behind a load balancer |
| Background jobs wait longer than 5 minutes | Add worker copies |
| Reports slow down the work queues | Add a read replica for reports and Python |
| One table passes about 50 million rows | Split it into 64 pieces by school |
| One school or authority needs its own database | Run the same software with that school’s data only |
| One module needs its own team or release schedule | Move that module into a separate service |

Hosting other schools also makes the first school responsible for their families’ data. Each school should sign a data agreement before it joins, and moving to the cloud sooner is reasonable if that responsibility is unwelcome.

### Growing to billions of rows

One school never reaches this size. At 500 applications a year, it holds about 140,000 rows after 5 years. One billion rows means about 7,000 schools.

| After 5 years | 1 school | 350 schools | 7,000 schools |
| --- | --- | --- | --- |
| Applications | 2,500 | 875,000 | 17.5 million |
| Database rows | 140,000 | 50 million | 1 billion |
| Database size | 70 MB | 24 GB | 470 GB |
| Original files, if all are kept | 100 GB | 35 TB | 700 TB |
| Original files, deleted after 2 years | 40 GB | 14 TB | 280 TB |

The sizes come from 50,000 made-up applications in this schema, which averaged 57 rows and 26 KB each, plus 8 files of 5 MB. The photos are the large part, not the rows.

**Rows: split by school.** Almost every screen asks for one school, so the school is the natural line to split along. PostgreSQL stays at every stage.

| Stage | When | What changes |
| --- | --- | --- |
| 1. Keys ready | From the first release | Every key starts with `school_id`, so later stages need no new keys |
| 2. Split tables | One table passes about 50 million rows, near 1,700 schools | The largest tables are copied into 64 pieces by school; the app’s queries stay the same |
| 3. Several database servers | The database nears 1 TB, or its processor stays above 70% | Each server holds a group of schools, and a small directory lists which school is where |
| 4. Separate reporting copy | Reports across all schools take minutes | A nightly copy of the analytics views, saved as Parquet files, is read by Python |

Stage 1 cannot wait. PostgreSQL [cannot turn an existing table into a split one, and every unique key must include the column it is split by](https://www.postgresql.org/docs/16/ddl-partitioning.html). Changing keys once thousands of schools depend on them would be slow and risky.

Stage 3 reuses the steps in Moving a school to another server. A failed server then affects only its own group of schools.

**Files: cheaper storage with age.** Small previews stay on fast storage, because assessors open them most. After a period closes, originals move unchanged to low-cost storage, and the 2-year deletion keeps the total from growing without end.

**What was tested.** A history table with 50 million rows for 10,000 schools was split into 64 pieces on a 2-core machine.

- Opening one application’s history took about 3 milliseconds, because PostgreSQL skipped the other 63 pieces.
- A count across all schools took 7 seconds. At a billion rows that becomes minutes, which is why stage 4 exists.
- All 39 tables a school owns accept the split.

A full billion rows and several database servers have not been tested. Both should be rehearsed before stage 3.

### Analytics: Python later, no graph database

Python joins as a separate service when the work in Suggestions from history reaches stage 3. It reads a small set of prepared views through a read-only login, with no names, addresses or map pins. If it stops, applications and scoring continue.

**Analytics grows in three layers.** Charts read small yearly rows, never the working tables, so a report cannot slow down an assessor.

| Layer | What it reads | Starts |
| --- | --- | --- |
| Live numbers | Views on the same database | Release 1 |
| Yearly rows | One row per case, and one row per village and year, saved when a period closes | Release 3 |
| Separate copy | The yearly rows as Parquet files, copied every night and read by Python | When reports across schools take minutes |

**Is the data ready for this?** Mostly. Each case already keeps its household number, income against that year’s poverty line, district and what the visit found. Two gaps are left for release 3:

- Village totals are calculated, not stored. They would disappear when personal records are deleted after 5 years, so they must be saved at the close of each period. Nothing is lost before then.
- The household number is stored but not yet shown in the analytics view.

**A graph database is not needed.** The connections that matter here are short: students who share a family card or a home. PostgreSQL answers these directly. In a test with 100,000 applications, it listed 50,000 family-card links in under 0.1 seconds.

The design still prepares for one. The view `analytics.application_link` already lists the connections as pairs, the form that graph tools load. A graph database is worth adding, as a copy fed from PostgreSQL, only if:

- questions regularly follow more than about 3 steps, such as networks of families, sponsors and schools; or
- many schools agree to study connections across schools.

Python’s own graph libraries should be tried first, since they need no new server.

### Showing improvement over the years, later

The charts are not part of release 1. Release 1 only saves what they will need, because missing years cannot be recovered afterwards.

| Saved from the first day | What it allows later |
| --- | --- |
| A random household number, the same for a student every year and for siblings on one family card | One line per household over the years, even after names and cards are erased |
| Each year’s answers as their own record | Comparing a family with its own past |
| Income as a share of that year’s poverty line | A fair comparison while prices rise |
| Village and district codes | The same change by area, on a map |

The charts will belong to the Insight module. It only reads, so adding them changes no other module.

**Two limits to plan for.**

- Only families who apply have data. A family that improves may stop applying and disappear, which would make the results look worse than they are. A short yearly check-in with past recipients would close this gap.
- Improvement after aid does not prove that the aid caused it.

### Security and recovery

- **Access:** each route needs a right from the matrix in Roles and rights, and the reach of that right limits the records. Only approvers named in the workflow can sign.
- **Sign-in:** students use their student number and a password they set on first login; staff also use a second factor. Every call, for data or for a file, carries a short-lived sign-in token in the Authorization header.
- **Files:** PDF and common photo formats up to 25 MB, kept as received in storage that only the server can reach.
- **Traceability:** every view of an application by staff, and every download of the results, is written to the history table.
- **Backups:** nightly, and hourly while an aid period is open, for both the database and the files. One copy stays on a second device at the school and an encrypted copy goes elsewhere, each kept for 30 days. The master key is never in these copies; its sealed copy is kept elsewhere. The team practises a restore, with the sealed key, before each period opens.

### How files reach the browser

The browser never talks to the file storage. It asks the Go server for a file in the same way as for any other data.

1. The app calls `GET /files/{id}` with the header `Authorization: Bearer <token>`.
2. The server checks the token, the school, and whether this user has the right to see the application of this file. Applicants reach only their own.
3. The server passes the file through from storage without keeping a copy. Opening a full file, not a preview, is written to the history.
4. Uploads take the same road in the other direction, with the same header.

Nothing secret is in the address, so a copied or logged address opens nothing. Storage needs no public address, and another S3 service can replace it without a change in the app.

**What the app must do.** An ordinary image tag cannot send this header. One shared component therefore loads each photo or PDF with the header, shows it from memory, and clears it when the page closes. Lists load small previews with `GET /files/{id}?size=preview`, and the full file only when someone opens it. Files are marked as not to be stored by the browser, because school computers are shared.

**The sign-in token** lasts 15 minutes and stays in the app’s memory. A cookie that scripts cannot read renews it while the person works. Each call also checks that the account is still active, so a disabled user loses access at once.

The cost is that every file passes through the Go server. At about 20 GB per period this is small. With many schools in the cloud, more copies of the server share the work.

## Roadmap and governance (Phases E to H)

Release 1 covers the whole path, from the form to the signed result, so no step depends on Excel in between. Release 2 adds what release 1 left out. Release 3 shows improvement over the years, once there are two periods to compare. This document describes the full design; the [Development plan](development-plan.md) covers release 1 only.

![The right students come first; improvement over the years follows](images/roadmap.png)

*Roadmap · 3 releases, 2 gates*

### Options considered (Phase E)

| Option | Verdict | Reason |
| --- | --- | --- |
| Google Forms with a shared spreadsheet | Rejected | Quick to start, but weak on file access, history and consistent rules |
| **One modular web application** | **Chosen** | Covers the whole process with one thing to run |
| Microservices | Rejected for now | Adds operating work that a school of this size cannot justify |
| Machine learning as the scorer | Rejected | Little data, hard to explain, and could repeat past bias; history is used only for advice beside the rubric |
| Cloud from the first day | Later | One school can start on its own server; the data is ready to move |
| MongoDB instead of PostgreSQL | Rejected | Opens one case about 1 ms faster, but the database would no longer guard approvals and the separation of schools |
| Graph database for analytics | Not now | Family links are one or two steps long, which PostgreSQL handles |

### Moving from Excel (Phase F)

1. Register the school, import the student list and create accounts.
2. Load last year’s applicants and compare the rubric’s ranking with the school’s actual decisions.
3. Adjust weights and thresholds, then have the approvers accept formula version 1.
4. Run one class through the system alongside the manual process.
5. Open the period to everyone and close every Excel sheet used for intake, scoring and selection.

### Risks

| Risk | Response |
| --- | --- |
| Families without a phone or internet | An assessor helps the family apply at the school, on a school device |
| Declared income is understated | Documents, photos and home visit; mismatches are recorded as `data_matches` |
| The rubric favours the wrong cases | Replay on past data, then review overrides after each period |
| A leak of family data | Encrypted NIK, private files, role limits, access history, short retention; exact homes hidden from maps and exports |
| The school’s power, internet or server fails | UPS, offline drafts on phones, and backups that can be restored on any machine with Docker |
| An applicant pins or photographs the wrong house | Photo positions, reused-file hints, the satellite view and the home visit |
| Overrides are used as favours | Written reason, approval through the workflow, and a report of all overrides per period |
| An applicant refuses to share the phone’s position | The pin is placed by hand, and the refusal is shown to the assessor as a hint |

### Change control (Phases G and H)

| Change | Approved by | How it is applied |
| --- | --- | --- |
| Weights, bands or thresholds | Formula workflow | Draft, preview, then a new version for the next period; in an open period, everyone is rescored before the first decision |
| One student’s score | Override workflow | Override with a written reason, before the decision |
| Database structure | Technical lead | Versioned migration, tested on a copy first |
| New kind of photo or file, or its limit | Assessor | A setting, best changed between aid periods so all families follow the same rule |
| New data field or outside integration | Principal and technical lead | Purpose and consent wording reviewed first |
| Departure from this architecture | Technical lead | Short decision record added to this document |
| Who approves, or how far a step is automatic | Assessor | New workflow version, or a level change with the approver’s name |

A release goes live only when the scoring tests pass, every route has been tested with every role against the matrix, a backup has been restored, and an assessor has completed the flow unaided.

## Suggestions from history (Phases C, E and F)

Past cases can tell an assessor how similar families turned out, and tell the approvers which weights fit the evidence. Data collection starts with release 1, because results that are not recorded now cannot be recovered later.

![Past cases inform the assessor and the rubric, never the decision](images/history-data.png)

*History data · from source to suggestion*

The rubric score stays the official score. When history and the rubric disagree, the assessor sees both and the case is marked for review.

### What counts as a correct past result

The system learns from the **home survey result**, not from past scores or final approvals. Past scores carry the inconsistency the school wants to remove, and approvals also depend on the quota.

Only surveyed families have a known result, so learning from them alone would repeat old choices. Each period, the school therefore also surveys a few low-scoring families picked at random; 10 per period is the proposed number.

### Data to prepare from past Excel files

One row per application, in this layout:

| Column | Accepted values | If missing |
| --- | --- | --- |
| Period | For example 2025/2026 | Row rejected |
| Case number | New number, not the NIS | Row rejected |
| Parents’ or guardian’s income per month | Rupiah, whole number | Kept, not used for learning |
| Number of household members | 1 or more | Kept, not used for learning |
| Distance from home to school | Kilometres, to one decimal | Measured from the village centre and marked as an estimate |
| Members in education | 0 or more | Kept, not used for learning |
| Work of the parent who earns most | None, informal, contract, permanent | Kept, not used for learning |
| Housing | Rented, shared, owned | Kept, not used for learning |
| Holds KIP, PKH or KKS | Yes, no | Kept, not used for learning |
| Parents living | Both, one, neither | Kept, not used for learning |
| District | Official name or code | Kept and used; missing from maps |
| Survey result | Eligible, not eligible | Kept, not used for learning |
| Final result and reason | Approved or rejected, plus a short reason | Kept; used for reports only |

Cleaning rules:

- Names, NIS, NIK, phone numbers and addresses are removed before import.
- A blank stays blank, except distance. Nobody fills in a likely value.
- Free text such as “buruh harian” is mapped to a category through one list that an assessor approves.
- Duplicates and impossible values are rejected with a written issue, then corrected in the source file.
- Each year uses its own poverty line, so incomes from different years can be compared.

### How a suggestion is made

1. Each criterion is turned into its 0 to 4 points under the current rubric.
2. The system finds the 20 earlier surveyed cases with the smallest weighted difference in points.
3. It counts how many of them were found eligible.

| Similar cases found eligible | Suggestion |
| --- | --- |
| 70% or more | Survey |
| 30% to below 70% | Review |
| Below 30% | Low priority |
| Fewer than 10 cases close enough | No suggestion |

Counting similar cases works with a few hundred records, and an assessor can explain it to a family. The limits are starting values to be tuned in stage 3.

For weights, a logistic regression in Python compares the six criteria with survey results after each period. Its output is saved as a draft rubric, which the approvers can accept or ignore.

### Plan

![Suggestions appear only after they beat the rubric on real cases](images/history-plan.png)

*Plan · 4 stages, 3 gates*

The numbers at gate B are the minimum for showing similar cases. Proposing weights needs about 60 cases of the rarer result, a common rule of thumb of 10 per criterion.

**How gate C is judged.** Replay the latest period using only earlier data. Among as many families as the school can survey, the suggestions must find more eligible families than the rubric alone. They must also not miss eligible families more often in any district, housing type or parent status. If they fail, they stay hidden and the rubric continues alone.

**First tasks**

- [ ] Ask the school which past years exist in Excel and whether survey results were recorded.
- [ ] Copy 20 rows from one year into the layout above to see what is missing.
- [ ] Agree the list that maps free text to categories.
- [ ] Add use of past cases to the consent wording, and check whether older records may be used.
- [ ] Load one year, review the rejected rows, then load the rest.

### Data safeguards

- Learning records hold no name, number, address or map pin. They keep the distance to school, and the district as the smallest area.
- District is used for maps and fairness checks only. It plays no part in finding similar cases.
- Original Excel rows are erased from the system once the import is approved.
- Every suggestion is stored with its method version and whether the assessor saw it.

## Decisions for the school to confirm

The case leaves these open. Building can start with the proposed answers, except the first, which must be settled before real applications are scored.

- [ ] Are the six criteria, their weights and the 60 and 40 thresholds acceptable?
- [ ] Which poverty line applies: national, provincial or a figure of the school’s own?
- [ ] Who are the approvers in each workflow, and may anyone approve their own proposal?
- [ ] How many home visits can assessors complete in one period?
- [ ] Should house condition, such as floor, wall and roof, become a scored criterion?
- [ ] Is requiring a home position and photos of the home acceptable to families?
- [ ] How will a parent or guardian give consent: their own account, or a signed form uploaded by the student?
- [ ] Are 2 years for photos and scans and 5 years for decisions the right retention periods?
- [ ] Who maintains the school server each month, and does the school have a public internet address and a UPS?
- [ ] Which past years exist in Excel, and do they include the home survey result?
- [ ] Can assessors visit about 10 low-scoring families at random each period?
- [ ] Should past recipients answer a short check-in each year, so improvement can be shown for families who stop applying?
- [ ] When other schools join, must the cloud hosting be inside Indonesia?
