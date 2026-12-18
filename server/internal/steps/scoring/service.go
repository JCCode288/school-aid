package scoring

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"schoolaid/internal/contract"
)

// Location gives the hints saved beside every score; they carry no weight in formula version 1.
type Location interface {
	Hints(ctx context.Context, app uuid.UUID) (km, need *float64, village string, err error)
}

type Approvals interface {
	Open(ctx context.Context, in contract.OpenRequest) (uuid.UUID, error)
}

type Service struct {
	store     Store
	location  Location
	approvals Approvals
	bus       contract.Bus
}

func NewService(location Location, approvals Approvals, bus contract.Bus) *Service {
	s := &Service{location: location, approvals: approvals, bus: bus}
	bus.Subscribe("Agreed", func(ctx context.Context, e contract.Event) error { return s.onAgreed(ctx, e.(contract.Agreed)) })
	bus.Subscribe("Returned", func(ctx context.Context, e contract.Event) error { return s.onReturned(ctx, e.(contract.Returned)) })
	bus.Subscribe("Recommended", func(ctx context.Context, e contract.Event) error { return s.onRecommended(ctx, e.(contract.Recommended)) })
	return s
}

func (s *Service) Name() string               { return "scoring" }
func (s *Service) Needed(contract.Case) bool  { return true }

// Start scores a sent form and reports that scoring is done.
func (s *Service) Start(ctx context.Context, c contract.Case) error {
	if err := s.Rescore(ctx, c); err != nil {
		return err
	}
	return s.bus.Publish(ctx, contract.StepFinished{CaseID: c.ID, Step: "scoring", Outcome: "scored"})
}

// Rescore adds a new scoring run with the case's formula; earlier runs stay for the record.
func (s *Service) Rescore(ctx context.Context, c contract.Case) error {
	f, err := s.store.Formula(ctx, c.RubricID)
	if err != nil {
		return err
	}
	km, need, village, err := s.location.Hints(ctx, c.ID)
	if err != nil {
		return err
	}
	c.Facts.DistanceKm, c.Facts.AreaNeed, c.Facts.VillageCode = km, need, village
	result, err := Calculate(f, InputsFrom(c.Facts, f.PovertyLine))
	if err != nil {
		return err
	}
	id, err := s.store.AddAssessment(ctx, c.ID, f.ID, result)
	if err != nil {
		return err
	}
	district := ""
	if len(village) >= 8 {
		district = village[:8]
	}
	return s.bus.Publish(ctx, contract.Scored{ApplicationID: c.ID, AssessmentID: id, PeriodStart: c.PeriodStart,
		PovertyLine: f.PovertyLine, Facts: c.Facts, DistrictCode: district})
}

func (s *Service) ActiveRubric(ctx context.Context) (uuid.UUID, error) { return s.store.ActiveFormula(ctx) }

// ---------- formula ----------

// ProposeFormula saves a formula as a draft and asks the formula workflow to agree.
func (s *Service) ProposeFormula(ctx context.Context, actor contract.Actor, f Formula) (uuid.UUID, error) {
	if err := CheckFormula(f); err != nil {
		return uuid.Nil, err
	}
	id, err := s.store.AddFormula(ctx, f)
	if err != nil {
		return uuid.Nil, err
	}
	reason := f.ChangeNote
	if reason == "" {
		reason = "Rumus " + f.Name
	}
	_, err = s.approvals.Open(ctx, contract.OpenRequest{Action: "FORMULA", RubricID: &id, Proposal: "CHANGE", Reason: reason, RequestedBy: actor.UserID})
	return id, err
}

func (s *Service) Formulas(ctx context.Context) ([]Formula, error) {
	ids, err := s.store.Formulas(ctx)
	if err != nil {
		return nil, err
	}
	fs := []Formula{}
	for _, id := range ids {
		f, err := s.store.Formula(ctx, id)
		if err != nil {
			return nil, err
		}
		fs = append(fs, f)
	}
	return fs, nil
}

func (s *Service) onAgreed(ctx context.Context, a contract.Agreed) error {
	switch {
	case a.Action == "FORMULA" && a.RubricID != nil:
		previous, err := s.store.Activate(ctx, *a.RubricID, a.ActorID)
		if err != nil {
			return err
		}
		return s.bus.Publish(ctx, contract.FormulaActivated{RubricID: *a.RubricID, PreviousID: previous})
	case a.Action == "SCORE_OVERRIDE" && a.OverrideID != nil:
		return s.store.ApproveOverride(ctx, *a.OverrideID, a.ActorID)
	}
	return nil
}

// A returned override is revoked, so a corrected one can be proposed.
func (s *Service) onReturned(ctx context.Context, r contract.Returned) error {
	if r.Action == "SCORE_OVERRIDE" && r.OverrideID != nil {
		return s.store.RevokeOverride(ctx, *r.OverrideID)
	}
	return nil
}

func (s *Service) onRecommended(ctx context.Context, r contract.Recommended) error {
	if r.Recommendation != "SURVEY" && r.Recommendation != "REJECT" {
		return nil
	}
	a, err := s.store.Latest(ctx, r.ApplicationID)
	if err != nil {
		return err
	}
	return s.store.SetRecommendation(ctx, a.ID, r.ActorID, r.Recommendation, r.Reason)
}

// ---------- the score panel ----------

type Panel struct {
	Assessment      Assessment       `json:"assessment"`
	Scores          []ScoreRow       `json:"scores"`
	Overrides       []Override       `json:"overrides"`
	SurveyThreshold decimal.Decimal  `json:"survey_threshold"`
	ReviewThreshold decimal.Decimal  `json:"review_threshold"`
	PovertyLine     int64            `json:"poverty_line"`
	FormulaVersion  int              `json:"formula_version"`
	KmToSchool      *float64         `json:"km_to_school"`
	AreaNeed        *float64         `json:"area_need"`
}

func (s *Service) Panel(ctx context.Context, app uuid.UUID) (Panel, error) {
	var p Panel
	a, err := s.store.Latest(ctx, app)
	if err != nil {
		return p, err
	}
	p.Assessment = a
	if p.Scores, err = s.store.Scores(ctx, a.ID); err != nil {
		return p, err
	}
	if p.Overrides, err = s.store.Overrides(ctx, a.ID); err != nil {
		return p, err
	}
	f, err := s.store.Formula(ctx, a.RubricID)
	if err != nil {
		return p, err
	}
	p.SurveyThreshold, p.ReviewThreshold, p.PovertyLine, p.FormulaVersion = f.SurveyThreshold, f.ReviewThreshold, f.PovertyLine, f.Version
	p.KmToSchool, p.AreaNeed, _, err = s.location.Hints(ctx, app)
	return p, err
}

// Override proposes new points for one criterion or a new total; the calculated score stays visible.
func (s *Service) Override(ctx context.Context, actor contract.Actor, app uuid.UUID, in OverrideInput) (uuid.UUID, error) {
	if err := CheckOverride(in); err != nil {
		return uuid.Nil, err
	}
	a, err := s.store.Latest(ctx, app)
	if err != nil {
		return uuid.Nil, err
	}
	var criterion *uuid.UUID
	if in.Criterion != nil {
		id, err := s.store.CriterionID(ctx, a.RubricID, *in.Criterion)
		if err != nil {
			return uuid.Nil, err
		}
		criterion = &id
	}
	id := uuid.New()
	if err := s.store.AddOverride(ctx, id, a.ID, criterion, in, actor.UserID); err != nil {
		return uuid.Nil, err
	}
	_, err = s.approvals.Open(ctx, contract.OpenRequest{Action: "SCORE_OVERRIDE", OverrideID: &id, Proposal: "CHANGE",
		Reason: in.Reason, RequestedBy: actor.UserID})
	return id, err
}

func (s *Service) Revoke(ctx context.Context, actor contract.Actor, id uuid.UUID) error {
	app, err := s.store.OverrideApplication(ctx, id)
	if err != nil {
		return err
	}
	if err := s.store.RevokeOverride(ctx, id); err != nil {
		return err
	}
	return s.bus.Publish(ctx, contract.Noted{ApplicationID: app, ActorID: actor.UserID, Action: "EDIT", Reason: "Penyesuaian skor dicabut"})
}
