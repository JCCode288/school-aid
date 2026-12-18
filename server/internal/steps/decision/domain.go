// Package decision owns the result: proposals against the quota, the agreed decision and the results page.
package decision

import (
	"strings"

	"schoolaid/internal/contract"
)

type Proposal struct {
	ApplicationID contract.ID `json:"application_id"`
	Result        string      `json:"result"`
	Reason        string      `json:"reason"`
}

func CheckProposal(p Proposal, status string) error {
	if p.Result != "APPROVED" && p.Result != "REJECTED" {
		return contract.Invalid("value_not_allowed", "result")
	}
	if len([]rune(strings.TrimSpace(p.Reason))) < 5 {
		return contract.Invalid("reason_required", "reason")
	}
	if status != "VERIFIED" && status != "SURVEYED" {
		return contract.Conflict("status_change_not_allowed")
	}
	return nil
}

// QuotaWarning is true when the approvals already given or proposed would pass the quota.
func QuotaWarning(quota, approved, proposedApprove int) bool { return approved+proposedApprove > quota }
