// Package scoring turns the family's facts into points with the approved formula.
// Each criterion is a strategy; parents' income per household member weighs most.
package scoring

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shopspring/decimal"

	"schoolaid/internal/contract"
)

type Band struct {
	Range  string `json:"range,omitempty"` // numrange text, e.g. "(1.0,1.5]"
	Match  string `json:"match,omitempty"`
	Points int    `json:"points"`
}

type Criterion struct {
	ID     contract.ID     `json:"id"`
	Code   string          `json:"code"`
	Weight decimal.Decimal `json:"weight"`
	Bands  []Band          `json:"bands"`
}

type Formula struct {
	ID              contract.ID     `json:"id"`
	Name            string          `json:"name"`
	Version         int             `json:"version"`
	Status          string          `json:"status"`
	PovertyLine     int64           `json:"poverty_line"`
	SurveyThreshold decimal.Decimal `json:"survey_threshold"`
	ReviewThreshold decimal.Decimal `json:"review_threshold"`
	ChangeNote      string          `json:"change_note,omitempty"`
	Criteria        []Criterion     `json:"criteria"`
}

var Codes = []string{"INCOME_RATIO", "AREA_NEED", "DISTANCE", "DEPENDENTS", "EMPLOYMENT", "HOUSING", "SOCIAL_AID", "PARENT_STATUS"}

// CheckFormula refuses a formula the database would refuse later, with a clearer reason.
func CheckFormula(f Formula) error {
	if strings.TrimSpace(f.Name) == "" || f.PovertyLine <= 0 {
		return contract.Invalid("formula_invalid", "poverty_line")
	}
	if !f.ReviewThreshold.LessThan(f.SurveyThreshold) || f.SurveyThreshold.GreaterThan(decimal.NewFromInt(100)) {
		return contract.Invalid("formula_invalid", "thresholds")
	}
	sum := decimal.Zero
	seen := map[string]bool{}
	for _, c := range f.Criteria {
		if !slices.Contains(Codes, c.Code) || seen[c.Code] {
			return contract.Invalid("formula_invalid", "criteria")
		}
		seen[c.Code] = true
		sum = sum.Add(c.Weight)
		for _, b := range c.Bands {
			if b.Points < 0 || b.Points > 4 || (b.Range == "") == (b.Match == "") {
				return contract.Invalid("formula_invalid", "bands")
			}
		}
	}
	if !sum.Equal(decimal.NewFromInt(100)) {
		return contract.Invalid("weights_not_100", "criteria")
	}
	return nil
}

// Inputs are the raw values each criterion reads.
type Inputs struct {
	IncomeRatio  decimal.Decimal
	AreaNeed     *decimal.Decimal
	DistanceKm   *decimal.Decimal
	Dependents   int
	Employment   string
	Housing      string
	SocialAid    bool
	ParentStatus string
}

func InputsFrom(f contract.Facts, povertyLine int64) Inputs {
	ratio := decimal.Zero
	if f.HouseholdSize > 0 && povertyLine > 0 {
		ratio = decimal.NewFromInt(f.ParentsIncome).Div(decimal.NewFromInt(int64(f.HouseholdSize))).
			Div(decimal.NewFromInt(povertyLine))
	}
	in := Inputs{IncomeRatio: ratio, Dependents: f.InEducation, Employment: f.Employment, Housing: f.Housing,
		SocialAid: f.HasSocialAid, ParentStatus: f.ParentStatus}
	if f.AreaNeed != nil {
		v := decimal.NewFromFloat(*f.AreaNeed)
		in.AreaNeed = &v
	}
	if f.DistanceKm != nil {
		v := decimal.NewFromFloat(*f.DistanceKm)
		in.DistanceKm = &v
	}
	return in
}

type Score struct {
	CriterionID contract.ID     `json:"criterion_id"`
	Code        string          `json:"code"`
	Weight      decimal.Decimal `json:"weight"`
	Raw         string          `json:"raw_value"`
	Points      int             `json:"points"`
	Weighted    decimal.Decimal `json:"weighted_score"`
}

type Result struct {
	Scores         []Score
	Total          decimal.Decimal
	Recommendation string
}

// Calculate applies every criterion of the formula; a raw value no band covers is an error in the formula.
func Calculate(f Formula, in Inputs) (Result, error) {
	var r Result
	for _, c := range f.Criteria {
		raw, num, text := rawValue(c.Code, in)
		points, ok := pointsFor(c.Bands, num, text)
		if !ok {
			return r, fmt.Errorf("no band of %s covers %s", c.Code, raw)
		}
		w := c.Weight.Mul(decimal.NewFromInt(int64(points))).Div(decimal.NewFromInt(4)).Round(2)
		r.Scores = append(r.Scores, Score{CriterionID: c.ID, Code: c.Code, Weight: c.Weight, Raw: raw, Points: points, Weighted: w})
		r.Total = r.Total.Add(w)
	}
	r.Total = r.Total.Round(2)
	r.Recommendation = Recommend(f, r.Total)
	return r, nil
}

func Recommend(f Formula, total decimal.Decimal) string {
	switch {
	case total.GreaterThanOrEqual(f.SurveyThreshold):
		return "SURVEY"
	case total.GreaterThanOrEqual(f.ReviewThreshold):
		return "REVIEW"
	}
	return "LOW_PRIORITY"
}

func rawValue(code string, in Inputs) (string, *decimal.Decimal, string) {
	num := func(d decimal.Decimal) (string, *decimal.Decimal, string) { return d.Round(4).String(), &d, "" }
	switch code {
	case "INCOME_RATIO":
		return num(in.IncomeRatio)
	case "DEPENDENTS":
		return num(decimal.NewFromInt(int64(in.Dependents)))
	case "AREA_NEED":
		if in.AreaNeed == nil {
			return num(decimal.Zero)
		}
		return num(*in.AreaNeed)
	case "DISTANCE":
		if in.DistanceKm == nil {
			return num(decimal.Zero)
		}
		return num(*in.DistanceKm)
	case "EMPLOYMENT":
		return in.Employment, nil, in.Employment
	case "HOUSING":
		return in.Housing, nil, in.Housing
	case "SOCIAL_AID":
		if in.SocialAid {
			return "YES", nil, "YES"
		}
		return "NO", nil, "NO"
	case "PARENT_STATUS":
		return in.ParentStatus, nil, in.ParentStatus
	}
	return "", nil, ""
}

func pointsFor(bands []Band, num *decimal.Decimal, text string) (int, bool) {
	for _, b := range bands {
		if b.Match != "" && num == nil && b.Match == text {
			return b.Points, true
		}
		if b.Range != "" && num != nil && InRange(*num, b.Range) {
			return b.Points, true
		}
	}
	return 0, false
}

// InRange reads a PostgreSQL numrange text such as "[0,1.0]" or "(3.0,)".
func InRange(x decimal.Decimal, spec string) bool {
	spec = strings.TrimSpace(spec)
	if len(spec) < 3 {
		return false
	}
	loInc, hiInc := spec[0] == '[', spec[len(spec)-1] == ']'
	parts := strings.SplitN(spec[1:len(spec)-1], ",", 2)
	if len(parts) != 2 {
		return false
	}
	if lo := strings.TrimSpace(parts[0]); lo != "" {
		l, err := decimal.NewFromString(lo)
		if err != nil || x.LessThan(l) || (x.Equal(l) && !loInc) {
			return false
		}
	}
	if hi := strings.TrimSpace(parts[1]); hi != "" {
		h, err := decimal.NewFromString(hi)
		if err != nil || x.GreaterThan(h) || (x.Equal(h) && !hiInc) {
			return false
		}
	}
	return true
}

type OverrideInput struct {
	Criterion *string          `json:"criterion"`
	NewPoints *int             `json:"new_points"`
	NewTotal  *decimal.Decimal `json:"new_total"`
	Reason    string           `json:"reason"`
}

func CheckOverride(o OverrideInput) error {
	if len([]rune(strings.TrimSpace(o.Reason))) < 10 {
		return contract.Invalid("reason_too_short", "reason")
	}
	if o.Criterion != nil {
		if o.NewPoints == nil || *o.NewPoints < 0 || *o.NewPoints > 4 || o.NewTotal != nil {
			return contract.Invalid("override_points_invalid", "new_points")
		}
		return nil
	}
	if o.NewTotal == nil || o.NewTotal.LessThan(decimal.Zero) || o.NewTotal.GreaterThan(decimal.NewFromInt(100)) || o.NewPoints != nil {
		return contract.Invalid("override_total_invalid", "new_total")
	}
	return nil
}
