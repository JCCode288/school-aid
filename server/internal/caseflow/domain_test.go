package caseflow

import (
	"slices"
	"testing"
)

func TestEveryAllowedMoveAndNoOther(t *testing.T) {
	allowed := map[[3]string]string{}
	for _, m := range moves {
		for _, from := range m.From {
			to := m.To
			allowed[[3]string{from, m.Step, m.Outcome}] = to
		}
	}
	statuses := []string{Draft, Submitted, Revision, Verified, Survey, Surveyed, Deciding, Approved, Rejected, Withdrawn}
	steps := []string{"intake", "scoring", "review", "survey", "decision", "approval"}
	outcomes := []string{"sent", "scored", "revision", "survey", "propose", "reject", "visited", "proposed", "returned", "APPROVED", "REJECTED", "reopened", "withdrawn"}
	for _, s := range statuses {
		for _, st := range steps {
			for _, o := range outcomes {
				_, ok := allowed[[3]string{s, st, o}]
				got, err := Next(s, st, o, Situation{SurveyNeeded: true, VisitedThisRound: true})
				if ok && err != nil {
					t.Errorf("%s %s %s refused: %v", s, st, o, err)
				}
				if !ok && err == nil {
					t.Errorf("%s %s %s allowed (%s) but is not in the table", s, st, o, got)
				}
			}
		}
	}
}

func TestReviewGoesToSurveyOnlyWhenNeeded(t *testing.T) {
	if got, _ := Next(Verified, "review", "survey", Situation{SurveyNeeded: true}); got != Survey {
		t.Errorf("got %s", got)
	}
	if got, _ := Next(Verified, "review", "survey", Situation{SurveyNeeded: false}); got != Verified {
		t.Errorf("got %s", got)
	}
}

func TestReturnedProposalGoesBackToWhereItCameFrom(t *testing.T) {
	if got, _ := Next(Deciding, "decision", "returned", Situation{VisitedThisRound: true}); got != Surveyed {
		t.Errorf("got %s", got)
	}
	if got, _ := Next(Deciding, "decision", "returned", Situation{}); got != Verified {
		t.Errorf("got %s", got)
	}
}

func TestOnlyDecidedAndWithdrawnAreClosed(t *testing.T) {
	closed := []string{Approved, Rejected, Withdrawn}
	for _, s := range []string{Draft, Submitted, Revision, Verified, Survey, Surveyed, Deciding, Approved, Rejected, Withdrawn} {
		if IsOpen(s) == slices.Contains(closed, s) {
			t.Errorf("IsOpen(%s) wrong", s)
		}
	}
}
