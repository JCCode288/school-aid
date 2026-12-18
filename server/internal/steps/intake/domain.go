// Package intake is the family's own form, from draft to sent.
package intake

import (
	"slices"
	"strings"

	"schoolaid/internal/contract"
)

var (
	relations   = []string{"APPLICANT", "FATHER", "MOTHER", "GUARDIAN", "SIBLING", "OTHER"}
	employments = []string{"NONE", "INFORMAL", "CONTRACT", "PERMANENT"}
	housings    = []string{"RENTED", "SHARED", "OWNED"}
	parentKinds = []string{"BOTH", "ONE", "NONE"}
	parentRoles = []string{"FATHER", "MOTHER", "GUARDIAN"}
)

type Member struct {
	FullName      string `json:"full_name" db:"full_name"`
	Relation      string `json:"relation" db:"relation"`
	Employment    string `json:"employment" db:"employment"`
	MonthlyIncome int64  `json:"monthly_income" db:"monthly_income"`
	InEducation   bool   `json:"in_education" db:"in_education"`
}

func CheckHousehold(ms []Member) error {
	applicants := 0
	for _, m := range ms {
		switch {
		case strings.TrimSpace(m.FullName) == "":
			return contract.Invalid("required", "household.full_name")
		case !slices.Contains(relations, m.Relation):
			return contract.Invalid("value_not_allowed", "household.relation")
		case !slices.Contains(employments, m.Employment):
			return contract.Invalid("value_not_allowed", "household.employment")
		case m.MonthlyIncome < 0 || m.MonthlyIncome > 1_000_000_000:
			return contract.Invalid("income_out_of_range", "household.monthly_income")
		}
		if m.Relation == "APPLICANT" {
			applicants++
		}
	}
	if applicants != 1 {
		return contract.Invalid("one_applicant_in_household", "household")
	}
	if len(ms) > 30 {
		return contract.Invalid("household_too_large", "household")
	}
	return nil
}

func CheckChoice(value *string, allowed []string, field string) error {
	if value != nil && !slices.Contains(allowed, *value) {
		return contract.Invalid("value_not_allowed", field)
	}
	return nil
}

// ParentsIncome counts only the father, mother or guardian; other members are shown, not counted.
func ParentsIncome(ms []Member) int64 {
	var sum int64
	for _, m := range ms {
		if slices.Contains(parentRoles, m.Relation) {
			sum += m.MonthlyIncome
		}
	}
	return sum
}

// MainEmployment is the work of the parent who earns most; with no parent listed, NONE.
func MainEmployment(ms []Member) string {
	best, found := Member{}, false
	for _, m := range ms {
		if slices.Contains(parentRoles, m.Relation) && (!found || m.MonthlyIncome > best.MonthlyIncome) {
			best, found = m, true
		}
	}
	if !found {
		return "NONE"
	}
	return best.Employment
}

func Facts(ms []Member, housing, parentStatus string, socialAid bool) contract.Facts {
	inEd := 0
	for _, m := range ms {
		if m.InEducation {
			inEd++
		}
	}
	return contract.Facts{ParentsIncome: ParentsIncome(ms), HouseholdSize: len(ms), InEducation: inEd,
		Employment: MainEmployment(ms), Housing: housing, ParentStatus: parentStatus, HasSocialAid: socialAid}
}

// CheckSend names the first thing missing before a form can be sent.
func CheckSend(a Application, ms []Member) error {
	if err := CheckHousehold(ms); err != nil {
		return err
	}
	switch {
	case a.Housing == nil:
		return contract.Invalid("required", "housing")
	case a.ParentStatus == nil:
		return contract.Invalid("required", "parent_status")
	case a.HasSocialAid == nil:
		return contract.Invalid("required", "has_social_aid")
	}
	return nil
}

func Editable(status string) bool { return status == "DRAFT" || status == "REVISION" }

func CheckReason(reason string) error {
	if len([]rune(strings.TrimSpace(reason))) < 10 {
		return contract.Invalid("reason_too_short", "reason")
	}
	return nil
}
