package scoring

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/shopspring/decimal"

	"schoolaid/internal/contract"
)

func seedFormula(t *testing.T) Formula {
	t.Helper()
	raw, err := os.ReadFile("../../../seed/data/formula-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var f Formula
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

var reference = contract.Facts{ParentsIncome: 2_400_000, HouseholdSize: 5, InEducation: 2, Employment: "INFORMAL",
	Housing: "RENTED", HasSocialAid: true, ParentStatus: "BOTH"}

func TestReferenceFamilyScores83_75(t *testing.T) {
	f := seedFormula(t)
	r, err := Calculate(f, InputsFrom(reference, f.PovertyLine))
	if err != nil {
		t.Fatal(err)
	}
	if want := decimal.RequireFromString("83.75"); !r.Total.Equal(want) {
		t.Fatalf("total %s, want %s", r.Total, want)
	}
	if r.Recommendation != "SURVEY" {
		t.Fatalf("recommendation %s", r.Recommendation)
	}
}

func TestHousingPointsOverriddenGive68_75(t *testing.T) {
	f := seedFormula(t)
	r, _ := Calculate(f, InputsFrom(reference, f.PovertyLine))
	var housing Score
	for _, s := range r.Scores {
		if s.Code == "HOUSING" {
			housing = s
		}
	}
	overridden := r.Total.Sub(housing.Weighted)
	if want := decimal.RequireFromString("68.75"); !overridden.Equal(want) {
		t.Fatalf("got %s, want %s", overridden, want)
	}
}

func TestEachCriterionBandEdges(t *testing.T) {
	f := seedFormula(t)
	cases := []struct {
		income int64
		points int
	}{{669_235, 4}, {669_236, 3}, {1_003_852, 3}, {1_003_853, 2}, {2_007_705, 1}, {2_007_706, 0}}
	for _, c := range cases {
		facts := reference
		facts.HouseholdSize, facts.ParentsIncome = 1, c.income
		r, err := Calculate(f, InputsFrom(facts, f.PovertyLine))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range r.Scores {
			if s.Code == "INCOME_RATIO" && s.Points != c.points {
				t.Errorf("income %d: points %d, want %d", c.income, s.Points, c.points)
			}
		}
	}
}

func TestThresholdsAreInclusive(t *testing.T) {
	f := seedFormula(t)
	if got := Recommend(f, decimal.NewFromInt(60)); got != "SURVEY" {
		t.Errorf("60 gives %s", got)
	}
	if got := Recommend(f, decimal.RequireFromString("59.99")); got != "REVIEW" {
		t.Errorf("59.99 gives %s", got)
	}
	if got := Recommend(f, decimal.NewFromInt(40)); got != "REVIEW" {
		t.Errorf("40 gives %s", got)
	}
	if got := Recommend(f, decimal.RequireFromString("39.99")); got != "LOW_PRIORITY" {
		t.Errorf("39.99 gives %s", got)
	}
}

func TestFormulaWeightsMustAddUpTo100(t *testing.T) {
	f := seedFormula(t)
	if err := CheckFormula(f); err != nil {
		t.Fatal(err)
	}
	f.Criteria[0].Weight = decimal.NewFromInt(41)
	if err := CheckFormula(f); err == nil {
		t.Fatal("weights of 101 were accepted")
	}
}

func TestOverrideNeedsAReasonAndValidPoints(t *testing.T) {
	zero, five, c := 0, 5, "HOUSING"
	if err := CheckOverride(OverrideInput{Criterion: &c, NewPoints: &zero, Reason: "terlalu pendek"}); err != nil {
		t.Errorf("valid override refused: %v", err)
	}
	if err := CheckOverride(OverrideInput{Criterion: &c, NewPoints: &zero, Reason: "pendek"}); err == nil {
		t.Error("short reason accepted")
	}
	if err := CheckOverride(OverrideInput{Criterion: &c, NewPoints: &five, Reason: "alasan yang cukup panjang"}); err == nil {
		t.Error("5 points accepted")
	}
}
