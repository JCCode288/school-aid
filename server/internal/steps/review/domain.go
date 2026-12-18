package review

import (
	"strings"

	"schoolaid/internal/contract"
)

const (
	CheckIdentity     = "IDENTITY"
	CheckCompleteness = "COMPLETENESS"
)

var Results = map[string]bool{"PASS": true, "FLAG": true, "FAIL": true}

type CheckInput struct {
	CheckCode  string       `json:"check_code"`
	DocumentID *contract.ID `json:"document_id"`
	Result     string       `json:"result"`
	Note       string       `json:"note"`
}

func CheckCheck(c CheckInput) error {
	code := strings.TrimSpace(c.CheckCode)
	if code == "" || len(code) > 60 || strings.ToUpper(code) != code {
		return contract.Invalid("value_not_allowed", "check_code")
	}
	if !Results[c.Result] {
		return contract.Invalid("value_not_allowed", "result")
	}
	if c.Result != "PASS" && strings.TrimSpace(c.Note) == "" {
		return contract.Invalid("note_required", "note")
	}
	return nil
}

type Choice struct {
	Choice string `json:"choice"`
	Reason string `json:"reason"`
}

func CheckChoice(c Choice, surveyRule, systemRecommendation string, identityConfirmed bool) error {
	if !identityConfirmed {
		return contract.Conflict("identity_not_confirmed")
	}
	reasonGiven := len([]rune(strings.TrimSpace(c.Reason))) >= 10
	switch c.Choice {
	case "SURVEY":
		if surveyRule == "NONE" {
			return contract.Invalid("visit_not_used", "choice")
		}
		if systemRecommendation != "SURVEY" && !reasonGiven {
			return contract.Invalid("reason_required", "reason")
		}
	case "PROPOSE":
		if surveyRule == "REQUIRED" {
			return contract.Invalid("visit_required", "choice")
		}
		if !reasonGiven && (surveyRule == "OPTIONAL" || systemRecommendation != "SURVEY") {
			return contract.Invalid("reason_required", "reason")
		}
	case "REJECT":
		if !reasonGiven {
			return contract.Invalid("reason_required", "reason")
		}
	default:
		return contract.Invalid("value_not_allowed", "choice")
	}
	return nil
}

func Outcome(choice string) string { return strings.ToLower(choice) }
