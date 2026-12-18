// Package survey is the home visit and its form, if the period needs one.
// The form has one definition, survey_question; the site and the Excel file are built from it and save the same way.
package survey

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"schoolaid/internal/contract"
)

type Question struct {
	Code       string   `db:"code" json:"code"`
	Label      string   `db:"label" json:"label"`
	Kind       string   `db:"kind" json:"kind"`
	Options    []string `db:"-" json:"options"`
	IsRequired bool     `db:"is_required" json:"is_required"`
	SortNo     int      `db:"sort_no" json:"sort_no"`
	IsActive   bool     `db:"is_active" json:"is_active"`
}

func CheckQuestion(q Question) error {
	switch {
	case strings.TrimSpace(q.Label) == "":
		return contract.Invalid("required", "label")
	case !slices.Contains([]string{"YES_NO", "CHOICE", "NUMBER", "TEXT"}, q.Kind):
		return contract.Invalid("value_not_allowed", "kind")
	case (q.Kind == "CHOICE") != (len(q.Options) > 0):
		return contract.Invalid("options_invalid", "options")
	}
	return nil
}

// Visit is what a visitor records; the same struct comes from the site and from a checked Excel row.
type Visit struct {
	Answers        map[string]any `json:"answers"`
	DataMatches    *bool          `json:"data_matches"`
	Findings       string         `json:"findings"`
	Recommendation string         `json:"recommendation"`
	VisitedAt      time.Time      `json:"visited_at"`
}

// CheckVisit repeats every check the browser made; the database checks the answers once more.
func CheckVisit(v Visit, qs []Question, now time.Time) []contract.RowProblem {
	var ps []contract.RowProblem
	add := func(field, code string) { ps = append(ps, contract.RowProblem{Field: field, Code: code}) }
	known := map[string]Question{}
	for _, q := range qs {
		known[q.Code] = q
	}
	for code := range v.Answers {
		if _, ok := known[code]; !ok {
			add(code, "survey_question_unknown")
		}
	}
	for _, q := range qs {
		if !q.IsActive {
			continue
		}
		if code := checkAnswer(q, v.Answers[q.Code]); code != "" {
			add(q.Code, code)
		}
	}
	if v.DataMatches == nil {
		add("data_matches", "required")
	}
	if v.Recommendation != "ELIGIBLE" && v.Recommendation != "NOT_ELIGIBLE" {
		add("recommendation", "required")
	}
	if v.VisitedAt.IsZero() {
		add("visited_at", "required")
	} else if v.VisitedAt.After(now.Add(time.Hour)) {
		add("visited_at", "date_in_future")
	}
	return ps
}

func checkAnswer(q Question, v any) string {
	if v == nil || v == "" {
		if q.IsRequired {
			return "required"
		}
		return ""
	}
	switch q.Kind {
	case "YES_NO":
		if _, ok := v.(bool); !ok {
			return "yes_no_expected"
		}
	case "NUMBER":
		n, ok := number(v)
		if !ok {
			return "number_expected"
		}
		if n < 0 || math.IsInf(n, 0) || math.IsNaN(n) {
			return "number_out_of_range"
		}
	case "CHOICE":
		s, ok := v.(string)
		if !ok || !slices.Contains(q.Options, s) {
			return "choice_not_allowed"
		}
	case "TEXT":
		if s, ok := v.(string); !ok || len([]rune(s)) > 2000 {
			return "text_expected"
		}
	}
	return ""
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case int:
		return float64(n), true
	}
	return 0, false
}

func CheckAssign(scheduled time.Time, today time.Time) error {
	if scheduled.Before(today.AddDate(0, 0, -1)) {
		return contract.Invalid("date_in_past", "scheduled_for")
	}
	return nil
}
