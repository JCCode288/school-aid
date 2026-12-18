// Package caseflow knows the order of the steps, changes the status of an application, and keeps the aid periods.
package caseflow

import (
	"slices"
	"strings"
	"time"

	"schoolaid/internal/contract"
)

const (
	Draft     = "DRAFT"
	Submitted = "SUBMITTED"
	Revision  = "REVISION"
	Verified  = "VERIFIED"
	Survey    = "SURVEY"
	Surveyed  = "SURVEYED"
	Deciding  = "DECIDING"
	Approved  = "APPROVED"
	Rejected  = "REJECTED"
	Withdrawn = "WITHDRAWN"
)

// Move is one allowed change: a step reports an outcome while the case is in one of From.
type Move struct {
	From          []string
	Step, Outcome string
	To            string // "" = decided by Next (it depends on the case)
}

var moves = []Move{
	{From: []string{Draft, Revision}, Step: "intake", Outcome: "sent", To: Submitted},
	{From: []string{Submitted}, Step: "scoring", Outcome: "scored", To: Verified},
	{From: []string{Verified}, Step: "review", Outcome: "revision", To: Revision},
	{From: []string{Verified}, Step: "review", Outcome: "survey", To: ""},
	{From: []string{Verified}, Step: "review", Outcome: "propose", To: Verified},
	{From: []string{Verified}, Step: "review", Outcome: "reject", To: Verified},
	{From: []string{Survey}, Step: "survey", Outcome: "visited", To: Surveyed},
	{From: []string{Verified, Surveyed}, Step: "decision", Outcome: "proposed", To: Deciding},
	{From: []string{Deciding}, Step: "decision", Outcome: "returned", To: ""},
	{From: []string{Deciding}, Step: "decision", Outcome: "APPROVED", To: Approved},
	{From: []string{Deciding}, Step: "decision", Outcome: "REJECTED", To: Rejected},
	{From: []string{Rejected}, Step: "approval", Outcome: "reopened", To: Revision},
	{From: []string{Draft, Submitted, Revision, Verified, Survey, Surveyed}, Step: "intake", Outcome: "withdrawn", To: Withdrawn},
}

// Situation is what Next needs to know about a case beyond its status.
type Situation struct {
	SurveyNeeded     bool
	VisitedThisRound bool
}

// Next gives the status after a step's outcome, or a refusal when the move is not in the table.
func Next(status, step, outcome string, s Situation) (string, error) {
	for _, m := range moves {
		if m.Step != step || m.Outcome != outcome || !slices.Contains(m.From, status) {
			continue
		}
		if m.To != "" {
			return m.To, nil
		}
		switch {
		case step == "review":
			if s.SurveyNeeded {
				return Survey, nil
			}
			return Verified, nil
		case step == "decision":
			if s.VisitedThisRound {
				return Surveyed, nil
			}
			return Verified, nil
		}
	}
	return "", contract.Conflict("status_change_not_allowed")
}

func IsOpen(status string) bool {
	return status != Approved && status != Rejected && status != Withdrawn
}

// Survey rules of a period.
const (
	SurveyRequired = "REQUIRED"
	SurveyOptional = "OPTIONAL"
	SurveyNone     = "NONE"
)

type PeriodInput struct {
	Name             string      `json:"name"`
	OpensAt          time.Time   `json:"opens_at"`
	ClosesAt         time.Time   `json:"closes_at"`
	Quota            int         `json:"quota"`
	SurveyRule       string      `json:"survey_rule"`
	RequiredEvidence []string    `json:"required_evidence"`
	RubricID         contract.ID `json:"rubric_id"`
}

func CheckPeriod(p PeriodInput) error {
	switch {
	case strings.TrimSpace(p.Name) == "":
		return contract.Invalid("required", "name")
	case !p.OpensAt.Before(p.ClosesAt):
		return contract.Invalid("period_dates", "closes_at")
	case p.Quota <= 0:
		return contract.Invalid("quota_positive", "quota")
	case !slices.Contains([]string{SurveyRequired, SurveyOptional, SurveyNone}, p.SurveyRule):
		return contract.Invalid("value_not_allowed", "survey_rule")
	}
	return nil
}

// AcceptsForms is true while families may start and send forms.
func AcceptsForms(opens, closes, now time.Time) bool { return !now.Before(opens) && now.Before(closes) }
