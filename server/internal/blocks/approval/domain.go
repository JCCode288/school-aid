// Package approval owns who must agree to what. The database runs the workflow, so no screen can skip a step.
package approval

import (
	"slices"
	"strings"

	"schoolaid/internal/contract"
)

var Actions = []string{"DECISION", "SCORE_OVERRIDE", "FORMULA", "REOPEN"}

type OpenInput = contract.OpenRequest

func CheckOpen(in OpenInput) error {
	if !slices.Contains(Actions, in.Action) {
		return contract.Invalid("value_not_allowed", "action")
	}
	if strings.TrimSpace(in.Reason) == "" {
		return contract.Invalid("reason_required", "reason")
	}
	if in.Action == "DECISION" && in.Proposal != "APPROVED" && in.Proposal != "REJECTED" {
		return contract.Invalid("value_not_allowed", "proposal")
	}
	if in.Action != "DECISION" && in.Proposal != "CHANGE" {
		return contract.Invalid("value_not_allowed", "proposal")
	}
	return nil
}

func CheckVote(vote, note string) error {
	switch vote {
	case "AGREE", "CANCEL":
		return nil
	case "RETURN":
		if strings.TrimSpace(note) == "" {
			return contract.Invalid("note_required", "note")
		}
		return nil
	}
	return contract.Invalid("value_not_allowed", "vote")
}
