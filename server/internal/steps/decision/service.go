package decision

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
	"schoolaid/internal/platform/sheets"
)

type Approvals interface {
	Open(ctx context.Context, in contract.OpenRequest) (uuid.UUID, error)
}

type Service struct {
	store     Store
	approvals Approvals
	bus       contract.Bus
}

func NewService(approvals Approvals, bus contract.Bus) *Service {
	s := &Service{approvals: approvals, bus: bus}
	bus.Subscribe("Agreed", func(ctx context.Context, e contract.Event) error { return s.onAgreed(ctx, e.(contract.Agreed)) })
	bus.Subscribe("Returned", func(ctx context.Context, e contract.Event) error { return s.onReturned(ctx, e.(contract.Returned)) })
	return s
}

func (s *Service) Name() string                               { return "decision" }
func (s *Service) Needed(contract.Case) bool                  { return true }
func (s *Service) Start(context.Context, contract.Case) error { return nil }

type ProposeResult struct {
	ApplicationID uuid.UUID `json:"application_id"`
	Code          string    `json:"code,omitempty"`
}

// Propose asks the decision workflow to agree to a result; a person signs every one.
func (s *Service) Propose(ctx context.Context, actor contract.Actor, p Proposal) error {
	a, err := s.store.Access(ctx, p.ApplicationID)
	if err != nil {
		return err
	}
	if err := CheckProposal(p, a.Status); err != nil {
		return err
	}
	if _, err := s.approvals.Open(ctx, contract.OpenRequest{Action: "DECISION", ApplicationID: &p.ApplicationID,
		Proposal: p.Result, Reason: p.Reason, RequestedBy: actor.UserID}); err != nil {
		return err
	}
	return s.bus.Publish(ctx, contract.StepFinished{CaseID: p.ApplicationID, ActorID: actor.UserID, Step: "decision", Outcome: "proposed", Reason: p.Reason})
}

// ProposeMany proposes a list at once; each proposal stands alone.
func (s *Service) ProposeMany(ctx context.Context, actor contract.Actor, ps []Proposal) ([]ProposeResult, error) {
	out := make([]ProposeResult, 0, len(ps))
	for _, p := range ps {
		res := ProposeResult{ApplicationID: p.ApplicationID}
		if err := savepoint(ctx, func() error { return s.Propose(ctx, actor, p) }); err != nil {
			pr, ok := db.Problem(err).(*contract.Problem)
			if !ok {
				return nil, err
			}
			res.Code = pr.Code
		}
		out = append(out, res)
	}
	return out, nil
}

// Reopen asks for agreement to give a rejected application a new round.
func (s *Service) Reopen(ctx context.Context, actor contract.Actor, app uuid.UUID, reason string) error {
	a, err := s.store.Access(ctx, app)
	if err != nil {
		return err
	}
	if a.Status != "REJECTED" {
		return contract.Conflict("reopen_only_rejected")
	}
	if len([]rune(reason)) < 10 {
		return contract.Invalid("reason_too_short", "reason")
	}
	_, err = s.approvals.Open(ctx, contract.OpenRequest{Action: "REOPEN", ApplicationID: &app, Proposal: "CHANGE", Reason: reason, RequestedBy: actor.UserID})
	return err
}

func (s *Service) onAgreed(ctx context.Context, a contract.Agreed) error {
	if a.Action != "DECISION" || a.ApplicationID == nil {
		return nil
	}
	if err := s.store.Insert(ctx, *a.ApplicationID, a.Round, a.Proposal, a.Reason, a.ActorID); err != nil {
		return err
	}
	if err := s.bus.Publish(ctx, contract.StepFinished{CaseID: *a.ApplicationID, ActorID: a.ActorID, Step: "decision",
		Outcome: a.Proposal, Reason: a.Reason}); err != nil {
		return err
	}
	return s.bus.Publish(ctx, contract.Decided{ApplicationID: *a.ApplicationID, Result: a.Proposal, Round: a.Round})
}

func (s *Service) onReturned(ctx context.Context, r contract.Returned) error {
	if r.Action != "DECISION" || r.ApplicationID == nil {
		return nil
	}
	return s.bus.Publish(ctx, contract.StepFinished{CaseID: *r.ApplicationID, ActorID: r.ActorID, Step: "decision", Outcome: "returned", Reason: r.Note})
}

type Proposals struct {
	Quota      Quota       `json:"quota"`
	OverQuota  bool        `json:"over_quota"`
	Candidates []Candidate `json:"candidates"`
}

func (s *Service) Proposals(ctx context.Context, period uuid.UUID) (Proposals, error) {
	q, err := s.store.Quota(ctx, period)
	if err != nil {
		return Proposals{}, err
	}
	cs, err := s.store.Candidates(ctx, period)
	return Proposals{Quota: q, OverQuota: QuotaWarning(q.Quota, q.Approved, q.ProposedApprove), Candidates: cs}, err
}

func (s *Service) Results(ctx context.Context, period uuid.UUID) ([]Result, error) {
	return s.store.Results(ctx, period)
}

var months = []string{"Januari", "Februari", "Maret", "April", "Mei", "Juni", "Juli", "Agustus", "September", "Oktober", "November", "Desember"}

func indonesianDate(t time.Time, zone string) string {
	loc, err := time.LoadLocation(zone)
	if err == nil {
		t = t.In(loc)
	}
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()-1], t.Year())
}

var resultLabel = map[string]string{"APPROVED": "Diterima", "REJECTED": "Tidak diterima"}

// ResultsFile is the one Excel file with results: student number, name, class, result, reason and date.
func (s *Service) ResultsFile(ctx context.Context, actor contract.Actor, period uuid.UUID) ([]byte, string, error) {
	rs, err := s.store.Results(ctx, period)
	if err != nil {
		return nil, "", err
	}
	name, zone, err := s.store.PeriodName(ctx, period)
	if err != nil {
		return nil, "", err
	}
	rows := make([][]any, 0, len(rs))
	for _, r := range rs {
		rows = append(rows, []any{r.StudentNo, r.FullName, r.ClassName, resultLabel[r.Result], r.Reason, indonesianDate(r.DecidedAt, zone)})
		if err := s.bus.Publish(ctx, contract.Noted{ApplicationID: r.ApplicationID, ActorID: actor.UserID, Action: "EXPORT",
			Reason: "Hasil diunduh"}); err != nil {
			return nil, "", err
		}
	}
	body, err := sheets.Write(sheets.Sheet{Name: "Hasil", Columns: []sheets.Column{
		{Label: "NIS", Text: true, Width: 12}, {Label: "Nama", Width: 28}, {Label: "Kelas", Width: 10},
		{Label: "Hasil", Width: 16}, {Label: "Alasan", Width: 40}, {Label: "Tanggal", Width: 18},
	}, Rows: rows})
	if err != nil {
		return nil, "", err
	}
	return body, sheets.FileName("hasil", name), s.bus.Publish(ctx, contract.SchoolNoted{ActorID: actor.UserID, Action: "EXPORT",
		Subject: "results.file", Detail: map[string]any{"period": period, "rows": len(rs)}})
}

func savepoint(ctx context.Context, fn func() error) error {
	t := db.Tx(ctx)
	if _, err := t.ExecContext(ctx, "SAVEPOINT one_proposal"); err != nil {
		return err
	}
	if err := fn(); err != nil {
		t.ExecContext(ctx, "ROLLBACK TO SAVEPOINT one_proposal")
		return err
	}
	_, err := t.ExecContext(ctx, "RELEASE SAVEPOINT one_proposal")
	return err
}
