package review

import (
	"context"

	"github.com/google/uuid"

	"schoolaid/internal/contract"
)

// Evidence is what Review needs from the evidence block.
type Evidence interface {
	Review(ctx context.Context, document uuid.UUID, status string) error
}

type Service struct {
	store    Store
	evidence Evidence
	bus      contract.Bus
}

func NewService(evidence Evidence, bus contract.Bus) *Service {
	return &Service{evidence: evidence, bus: bus}
}

func (s *Service) Name() string              { return "review" }
func (s *Service) Needed(contract.Case) bool { return true }

var ruleVersion = "completeness-1"

// Start runs the automatic completeness check. The database already refused a form with files missing,
// so a sent form passes; the row is kept so a person and the rule can be compared later.
func (s *Service) Start(ctx context.Context, c contract.Case) error {
	return s.store.AddCheck(ctx, c.ID, CheckInput{CheckCode: CheckCompleteness, Result: "PASS"}, "RULE", &ruleVersion, nil,
		map[string]any{"round": c.Round})
}

func (s *Service) Checks(ctx context.Context, app uuid.UUID) ([]Check, error) {
	return s.store.Checks(ctx, app)
}

// SaveCheck adds a person's answer; a new check never replaces an old one.
func (s *Service) SaveCheck(ctx context.Context, actor contract.Actor, app uuid.UUID, in CheckInput) error {
	if err := CheckCheck(in); err != nil {
		return err
	}
	if _, err := s.store.Access(ctx, app); err != nil {
		return err
	}
	if err := s.store.AddCheck(ctx, app, in, "PERSON", nil, &actor.UserID, nil); err != nil {
		return err
	}
	if in.DocumentID != nil && in.Result != "FLAG" {
		status := "ACCEPTED"
		if in.Result == "FAIL" {
			status = "REJECTED"
		}
		return s.evidence.Review(ctx, *in.DocumentID, status)
	}
	return nil
}

// ConfirmIdentity records that the assessor confirmed the person from several clues together.
func (s *Service) ConfirmIdentity(ctx context.Context, actor contract.Actor, app uuid.UUID, result, note string) error {
	return s.SaveCheck(ctx, actor, app, CheckInput{CheckCode: CheckIdentity, Result: result, Note: note})
}

func (s *Service) Identity(ctx context.Context, app uuid.UUID) (IdentityView, error) {
	i, err := s.store.Identity(ctx, app)
	if err != nil {
		return IdentityView{}, err
	}
	a, err := s.store.Access(ctx, app)
	if err != nil {
		return IdentityView{}, err
	}
	confirmed, err := s.store.IdentityConfirmed(ctx, app, a.SubmittedAt)
	return IdentityView{Identity: i, Confirmed: confirmed}, err
}

type IdentityView struct {
	Identity
	Confirmed bool `json:"confirmed"`
}

type Correction struct {
	Note      string      `json:"note"`
	Documents []uuid.UUID `json:"documents"`
}

// RequestCorrection returns the form to the family with a note they can act on.
func (s *Service) RequestCorrection(ctx context.Context, actor contract.Actor, app uuid.UUID, in Correction) error {
	if len([]rune(in.Note)) < 10 {
		return contract.Invalid("reason_too_short", "note")
	}
	for _, d := range in.Documents {
		if err := s.evidence.Review(ctx, d, "REJECTED"); err != nil {
			return err
		}
	}
	return s.bus.Publish(ctx, contract.StepFinished{CaseID: app, ActorID: actor.UserID, Step: "review", Outcome: "revision", Reason: in.Note})
}

// Recommend closes the review with the assessor's choice; Case flow decides what comes next.
func (s *Service) Recommend(ctx context.Context, actor contract.Actor, app uuid.UUID, c Choice) error {
	a, err := s.store.Access(ctx, app)
	if err != nil {
		return err
	}
	if a.Status != "VERIFIED" {
		return contract.Conflict("status_change_not_allowed")
	}
	confirmed, err := s.store.IdentityConfirmed(ctx, app, a.SubmittedAt)
	if err != nil {
		return err
	}
	system, err := s.store.SystemRecommendation(ctx, app)
	if err != nil {
		return err
	}
	if err := CheckChoice(c, a.SurveyRule, system, confirmed); err != nil {
		return err
	}
	if err := s.bus.Publish(ctx, contract.Recommended{ApplicationID: app, ActorID: actor.UserID, Recommendation: c.Choice, Reason: c.Reason}); err != nil {
		return err
	}
	return s.bus.Publish(ctx, contract.StepFinished{CaseID: app, ActorID: actor.UserID, Step: "review", Outcome: Outcome(c.Choice), Reason: c.Reason})
}
