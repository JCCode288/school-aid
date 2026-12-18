# ERD

The database has 42 tables, each owned by one of 11 modules. These drawings were made from the tested database itself, so they match the scripts in [Database schema](database-schema.md).

## How to read it

| Sign | Meaning |
| --- | --- |
| Two bars | Exactly one |
| Bar and circle | One or none |
| Circle and fork | None, one or many |
| PK | Part of the primary key |
| → table | Link to that table |
| ? | May be empty |
| Dashed box | A table that belongs to another module |
| Blue, green, orange, purple | Case flow, steps, building blocks, Insight |

Two kinds of link are left out of the lines, because almost every table has them. A table’s `school_id` links it to its school, and links to `user_account` say who did something. Both are written in the columns.

## All 42 tables

![All 42 tables in their 11 modules, with the links between them](images/erd/overview.png)

*All 42 tables in their 11 modules, with the links between them*

## Identity

![Tables of Identity](images/erd/identity.png)

*Tables of Identity*

## Case flow and Intake

![Tables of Case flow and Intake](images/erd/intake.png)

*Tables of Case flow and Intake*

## Evidence

![Tables of Evidence](images/erd/evidence.png)

*Tables of Evidence*

A kind of evidence can share its limit with another kind, and a retake points to the photo it replaces.

## Location

![Tables of Location](images/erd/location.png)

*Tables of Location*

## Scoring

![Tables of Scoring](images/erd/scoring.png)

*Tables of Scoring*

## Review, Survey and Decision

![Tables of Review, Survey and Decision](images/erd/check-visit-decision.png)

*Tables of Review, Survey and Decision*

## Approval

![Tables of Approval](images/erd/approval.png)

*Tables of Approval*

## Insight

![Tables of Insight](images/erd/insight.png)

*Tables of Insight*
