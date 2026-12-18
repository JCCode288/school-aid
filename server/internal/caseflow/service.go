package caseflow

import (
	"context"
	"time"

	"github.com/google/uuid"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
)

// Applications is what Case flow needs from Intake.
type Applications interface {
	StartDraft(ctx context.Context, actor contract.Actor, period, id uuid.UUID) (uuid.UUID, error)
	Send(ctx context.Context, actor contract.Actor, app uuid.UUID, appVersion string) error
	Case(ctx context.Context, app uuid.UUID) (contract.Case, error)
	CheckReach(ctx context.Context, actor contract.Actor, right string, app uuid.UUID) error
	SetStatus(ctx context.Context, app uuid.UUID, from, to string, nextRound bool) error
}

// FormParts is what the phone needs to build the form of a period.
type FormParts interface {
	Kinds(ctx context.Context, required []string) (any, error)
	ConsentText(ctx context.Context) (any, error)
}

type Rubrics interface {
	ActiveRubric(ctx context.Context) (uuid.UUID, error)
}

type Service struct {
	store      Store
	apps       Applications
	parts      FormParts
	rubrics    Rubrics
	steps      map[string]contract.Step
	bus        contract.Bus
	now        contract.Clock
	appVersion string
}

// New takes the steps in their order; scoring is started when a form arrives.
func New(apps Applications, parts FormParts, rubrics Rubrics, bus contract.Bus, now contract.Clock, appVersion string, steps ...contract.Step) *Service {
	s := &Service{apps: apps, parts: parts, rubrics: rubrics, bus: bus, now: now, appVersion: appVersion, steps: map[string]contract.Step{}}
	for _, st := range steps {
		s.steps[st.Name()] = st
	}
	bus.Subscribe("StepFinished", func(ctx context.Context, e contract.Event) error { return s.Finish(ctx, e.(contract.StepFinished)) })
	bus.Subscribe("Noted", func(ctx context.Context, e contract.Event) error { return s.note(ctx, e.(contract.Noted)) })
	bus.Subscribe("SchoolNoted", func(ctx context.Context, e contract.Event) error {
		return s.store.AddSchoolEvent(ctx, e.(contract.SchoolNoted))
	})
	bus.Subscribe("FormulaActivated", func(ctx context.Context, e contract.Event) error {
		return s.moveToFormula(ctx, e.(contract.FormulaActivated))
	})
	bus.Subscribe("Agreed", func(ctx context.Context, e contract.Event) error {
		a := e.(contract.Agreed)
		if a.Action != "REOPEN" || a.ApplicationID == nil {
			return nil
		}
		return s.Finish(ctx, contract.StepFinished{CaseID: *a.ApplicationID, ActorID: a.ActorID, Step: "approval", Outcome: "reopened", Reason: a.Reason})
	})
	return s
}

// Finish is the only place an application's status changes.
func (s *Service) Finish(ctx context.Context, f contract.StepFinished) error {
	c, err := s.loadCase(ctx, f.CaseID)
	if err != nil {
		return err
	}
	visited, err := s.store.VisitedThisRound(ctx, c.ID)
	if err != nil {
		return err
	}
	situation := Situation{VisitedThisRound: visited}
	if st, ok := s.steps["survey"]; ok {
		situation.SurveyNeeded = st.Needed(c)
	}
	next, err := Next(c.Status, f.Step, f.Outcome, situation)
	if err != nil {
		return err
	}
	if next == c.Status {
		return nil
	}
	if err := s.apps.SetStatus(ctx, c.ID, c.Status, next, f.Outcome == "reopened"); err != nil {
		return err
	}
	var actor *uuid.UUID
	if f.ActorID != uuid.Nil {
		actor = &f.ActorID
	}
	from := c.Status
	if err := s.store.AddEvent(ctx, c.ID, "STATUS", &from, &next, actor, f.Reason); err != nil {
		return err
	}
	c.Status = next
	return s.startNext(ctx, c)
}

func (s *Service) startNext(ctx context.Context, c contract.Case) error {
	var name string
	switch c.Status {
	case Submitted:
		name = "scoring"
	case Survey:
		name = "survey"
	case Verified:
		name = "review"
	default:
		return nil
	}
	st, ok := s.steps[name]
	if !ok || !st.Needed(c) {
		return nil
	}
	return st.Start(ctx, c)
}

func (s *Service) loadCase(ctx context.Context, app uuid.UUID) (contract.Case, error) {
	c, err := s.apps.Case(ctx, app)
	if err != nil {
		return c, err
	}
	p, err := s.store.Period(ctx, c.PeriodID)
	if err != nil {
		return c, err
	}
	c.SurveyRule, c.RubricID, c.PeriodStart = p.SurveyRule, p.RubricID, p.OpensAt
	return c, nil
}

// Rescorer scores an open case again with its period's formula.
type Rescorer interface {
	Rescore(ctx context.Context, c contract.Case) error
}

// moveToFormula moves every period still on the old formula and without decisions to the new one,
// and scores its open cases again, so no two applicants are judged by different formulas.
func (s *Service) moveToFormula(ctx context.Context, f contract.FormulaActivated) error {
	if f.PreviousID == uuid.Nil {
		return nil
	}
	rescorer, ok := s.steps["scoring"].(Rescorer)
	if !ok {
		return nil
	}
	periods, err := s.store.Periods(ctx)
	if err != nil {
		return err
	}
	for _, p := range periods {
		if p.RubricID != f.PreviousID {
			continue
		}
		p.RubricID = f.RubricID
		in := PeriodInput{Name: p.Name, OpensAt: p.OpensAt, ClosesAt: p.ClosesAt, Quota: p.Quota, SurveyRule: p.SurveyRule,
			RequiredEvidence: p.RequiredEvidence, RubricID: f.RubricID}
		if err := savepoint(ctx, func() error { return s.store.UpdatePeriod(ctx, p.ID, in) }); err != nil {
			continue // decisions have started: this period keeps its formula
		}
		apps, err := s.store.Queue(ctx, QueueFilter{Period: p.ID, Status: []string{Verified, Survey, Surveyed}, Limit: 100000})
		if err != nil {
			return err
		}
		for _, a := range apps {
			c, err := s.loadCase(ctx, a.ApplicationID)
			if err != nil {
				return err
			}
			if err := rescorer.Rescore(ctx, c); err != nil {
				return err
			}
		}
	}
	return nil
}

func savepoint(ctx context.Context, fn func() error) error {
	t := db.Tx(ctx)
	if _, err := t.ExecContext(ctx, "SAVEPOINT one_period"); err != nil {
		return err
	}
	if err := fn(); err != nil {
		t.ExecContext(ctx, "ROLLBACK TO SAVEPOINT one_period")
		return err
	}
	_, err := t.ExecContext(ctx, "RELEASE SAVEPOINT one_period")
	return err
}

// Case gives a case with its period's survey rule, for steps that act on one.
func (s *Service) Case(ctx context.Context, app uuid.UUID) (contract.Case, error) { return s.loadCase(ctx, app) }

func (s *Service) note(ctx context.Context, n contract.Noted) error {
	var actor *uuid.UUID
	if n.ActorID != uuid.Nil {
		actor = &n.ActorID
	}
	return s.store.AddEvent(ctx, n.ApplicationID, n.Action, nil, nil, actor, n.Reason)
}

// ---------- periods ----------

func (s *Service) Periods(ctx context.Context) ([]Period, error) { return s.store.Periods(ctx) }

func (s *Service) Period(ctx context.Context, id uuid.UUID) (Period, error) { return s.store.Period(ctx, id) }

func (s *Service) AddPeriod(ctx context.Context, actor contract.Actor, in PeriodInput) (uuid.UUID, error) {
	if in.RubricID == uuid.Nil {
		r, err := s.rubrics.ActiveRubric(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		in.RubricID = r
	}
	if len(in.RequiredEvidence) == 0 {
		in.RequiredEvidence = []string{"HOUSE_OUTSIDE", "HOUSE_INSIDE"}
	}
	if err := CheckPeriod(in); err != nil {
		return uuid.Nil, err
	}
	id := uuid.New()
	if err := s.store.AddPeriod(ctx, id, in); err != nil {
		return uuid.Nil, err
	}
	return id, s.bus.Publish(ctx, contract.SchoolNoted{ActorID: actor.UserID, Action: "SETTING", Subject: "period.add",
		Detail: map[string]any{"period": id, "quota": in.Quota, "survey_rule": in.SurveyRule}})
}

func (s *Service) UpdatePeriod(ctx context.Context, actor contract.Actor, id uuid.UUID, in PeriodInput) error {
	current, err := s.store.Period(ctx, id)
	if err != nil {
		return err
	}
	if in.RubricID == uuid.Nil {
		in.RubricID = current.RubricID
	}
	if len(in.RequiredEvidence) == 0 {
		in.RequiredEvidence = current.RequiredEvidence
	}
	if err := CheckPeriod(in); err != nil {
		return err
	}
	if err := s.store.UpdatePeriod(ctx, id, in); err != nil {
		return err
	}
	return s.bus.Publish(ctx, contract.SchoolNoted{ActorID: actor.UserID, Action: "SETTING", Subject: "period.change",
		Detail: map[string]any{"period": id, "quota": in.Quota, "survey_rule": in.SurveyRule, "required": in.RequiredEvidence}})
}

type Form struct {
	Period  Period `json:"period"`
	Kinds   any    `json:"kinds"`
	Consent any    `json:"consent"`
	IsOpen  bool   `json:"is_open"`
}

func (s *Service) Form(ctx context.Context, period uuid.UUID) (Form, error) {
	p, err := s.store.Period(ctx, period)
	if err != nil {
		return Form{}, err
	}
	kinds, err := s.parts.Kinds(ctx, p.RequiredEvidence)
	if err != nil {
		return Form{}, err
	}
	consent, err := s.parts.ConsentText(ctx)
	if err != nil {
		return Form{}, err
	}
	return Form{Period: p, Kinds: kinds, Consent: consent, IsOpen: AcceptsForms(p.OpensAt, p.ClosesAt, s.now())}, nil
}

func (s *Service) CurrentPeriod(ctx context.Context) (Period, bool, error) {
	p, err := s.store.CurrentPeriod(ctx, s.now())
	if err != nil {
		return p, false, err
	}
	return p, AcceptsForms(p.OpensAt, p.ClosesAt, s.now()), nil
}

// ---------- the family's form, start and send ----------

func (s *Service) StartApplication(ctx context.Context, actor contract.Actor, period, id uuid.UUID) (uuid.UUID, error) {
	p, err := s.store.Period(ctx, period)
	if err != nil {
		return uuid.Nil, err
	}
	if !AcceptsForms(p.OpensAt, p.ClosesAt, s.now()) {
		return uuid.Nil, contract.Conflict("period_closed")
	}
	return s.apps.StartDraft(ctx, actor, period, id)
}

func (s *Service) Submit(ctx context.Context, actor contract.Actor, app uuid.UUID) error {
	c, err := s.loadCase(ctx, app)
	if err != nil {
		return err
	}
	p, err := s.store.Period(ctx, c.PeriodID)
	if err != nil {
		return err
	}
	if c.Status == Draft && !AcceptsForms(p.OpensAt, p.ClosesAt, s.now()) {
		return contract.Conflict("period_closed")
	}
	if err := s.apps.Send(ctx, actor, app, s.appVersion); err != nil {
		return err
	}
	return s.Finish(ctx, contract.StepFinished{CaseID: app, ActorID: actor.UserID, Step: "intake", Outcome: "sent"})
}

type Status struct {
	Status   string     `json:"status"`
	Round    int        `json:"round"`
	Reason   *string    `json:"reason"`
	Since    *time.Time `json:"since"`
	Steps    []Event    `json:"steps"`
}

// Status is what the family sees: the status, when it changed and the reason given to them.
func (s *Service) Status(ctx context.Context, actor contract.Actor, app uuid.UUID) (Status, error) {
	if err := s.apps.CheckReach(ctx, actor, "APPLICATION_READ", app); err != nil {
		return Status{}, err
	}
	c, err := s.apps.Case(ctx, app)
	if err != nil {
		return Status{}, err
	}
	events, err := s.store.History(ctx, app)
	if err != nil {
		return Status{}, err
	}
	out := Status{Status: c.Status, Round: c.Round, Steps: []Event{}}
	for _, e := range events {
		if e.Action != "STATUS" {
			continue
		}
		e.ActorName = nil
		out.Steps = append(out.Steps, e)
		t := e.OccurredAt
		out.Since, out.Reason = &t, nil
		if e.ToStatus != nil && (*e.ToStatus == Revision || *e.ToStatus == Rejected || *e.ToStatus == Approved) {
			out.Reason = e.Reason
		}
	}
	return out, nil
}

// ---------- assessors ----------

func (s *Service) Queue(ctx context.Context, actor contract.Actor, f QueueFilter) ([]QueueRow, []Count, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	rows, err := s.store.Queue(ctx, f)
	if err != nil {
		return nil, nil, err
	}
	counts, err := s.store.Counts(ctx, f.Period)
	return rows, counts, err
}

func (s *Service) History(ctx context.Context, actor contract.Actor, app uuid.UUID) ([]Event, error) {
	if err := s.apps.CheckReach(ctx, actor, "CASE_CHECK", app); err != nil {
		return nil, err
	}
	return s.store.History(ctx, app)
}

// RecordView writes that a staff member opened a case; every view is in the history.
func (s *Service) RecordView(ctx context.Context, actor contract.Actor, app uuid.UUID) error {
	if !actor.IsStaff {
		return nil
	}
	return s.store.AddEvent(ctx, app, "VIEW", nil, nil, &actor.UserID, "")
}
