package approval

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
)

type Service struct {
	store Store
	bus   contract.Bus
}

func NewService(bus contract.Bus) *Service { return &Service{bus: bus} }

// Open starts a request; the database fills in the active workflow and refuses what it may not take.
func (s *Service) Open(ctx context.Context, in OpenInput) (uuid.UUID, error) {
	if err := CheckOpen(in); err != nil {
		return uuid.Nil, err
	}
	id := uuid.New()
	return id, s.store.Open(ctx, id, in)
}

func (s *Service) Requests(ctx context.Context, actor contract.Actor, status, action string, app *uuid.UUID) ([]Request, error) {
	rs, err := s.store.Requests(ctx, status, action, app)
	if err != nil {
		return nil, err
	}
	for i := range rs {
		rs[i].CanVote = canVote(rs[i], actor.UserID)
	}
	return rs, nil
}

func canVote(r Request, user uuid.UUID) bool {
	if r.Status != "OPEN" || !slices.Contains(r.ApproverIDs, user.String()) {
		return false
	}
	return r.RequestedBy != user || r.AllowOwn
}

type VoteResult struct {
	RequestID uuid.UUID `json:"request_id"`
	Status    string    `json:"status,omitempty"`
	Code      string    `json:"code,omitempty"`
}

// Vote records one answer; when a request closes, the modules that asked hear about it in this transaction.
func (s *Service) Vote(ctx context.Context, actor contract.Actor, id uuid.UUID, vote, note string) (string, error) {
	if err := CheckVote(vote, note); err != nil {
		return "", err
	}
	if _, err := s.store.Request(ctx, id); err != nil {
		return "", err
	}
	if err := s.store.Vote(ctx, id, actor.UserID, vote, note); err != nil {
		return "", db.Problem(err)
	}
	r, err := s.store.Request(ctx, id)
	if err != nil {
		return "", err
	}
	switch r.Status {
	case "AGREED":
		round := 0
		if r.Round != nil {
			round = *r.Round
		}
		return r.Status, s.bus.Publish(ctx, contract.Agreed{RequestID: r.ID, ActorID: actor.UserID, Action: r.Action,
			Proposal: r.Proposal, Reason: r.Reason, ApplicationID: r.ApplicationID, OverrideID: r.OverrideID,
			RubricID: r.RubricID, Round: round})
	case "RETURNED", "CANCELLED":
		return r.Status, s.bus.Publish(ctx, contract.Returned{RequestID: r.ID, ActorID: actor.UserID, Action: r.Action,
			ApplicationID: r.ApplicationID, OverrideID: r.OverrideID, Cancelled: r.Status == "CANCELLED", Note: note})
	}
	return r.Status, nil
}

// VoteMany signs a list at once; each request stands on its own, so one refusal does not undo the others.
func (s *Service) VoteMany(ctx context.Context, actor contract.Actor, ids []uuid.UUID, vote, note string) ([]VoteResult, error) {
	out := make([]VoteResult, 0, len(ids))
	for _, id := range ids {
		var status string
		err := savepoint(ctx, func() error {
			var err error
			status, err = s.Vote(ctx, actor, id, vote, note)
			return err
		})
		res := VoteResult{RequestID: id, Status: status}
		if err != nil {
			p, ok := db.Problem(err).(*contract.Problem)
			if !ok {
				return nil, err
			}
			res.Code = p.Code
		}
		out = append(out, res)
	}
	return out, nil
}

func savepoint(ctx context.Context, fn func() error) error {
	t := db.Tx(ctx)
	if _, err := t.ExecContext(ctx, "SAVEPOINT one_vote"); err != nil {
		return err
	}
	if err := fn(); err != nil {
		t.ExecContext(ctx, "ROLLBACK TO SAVEPOINT one_vote")
		return err
	}
	_, err := t.ExecContext(ctx, "RELEASE SAVEPOINT one_vote")
	return err
}

func (s *Service) Workflows(ctx context.Context) ([]Workflow, error) { return s.store.Workflows(ctx) }

// SetApprovers makes a new version of one action's workflow with the chosen approvers.
func (s *Service) SetApprovers(ctx context.Context, actor contract.Actor, action string, approvers []uuid.UUID, allowOwn bool) error {
	if !slices.Contains(Actions, action) {
		return contract.NotFound()
	}
	if len(approvers) == 0 {
		return contract.Invalid("approver_required", "approvers")
	}
	n, err := s.store.ActiveStaff(ctx, approvers)
	if err != nil {
		return err
	}
	if n != len(approvers) {
		return contract.Invalid("approver_unknown", "approvers")
	}
	staff, err := s.store.ActiveAssessors(ctx)
	if err != nil {
		return err
	}
	if staff <= 1 && !allowOwn {
		return contract.Invalid("single_approver_needs_own", "allow_own")
	}
	if err := s.store.NewVersion(ctx, action, approvers, allowOwn); err != nil {
		return err
	}
	return s.bus.Publish(ctx, contract.SchoolNoted{ActorID: actor.UserID, Action: "SETTING", Subject: "workflow.change",
		Detail: map[string]any{"action": action, "approvers": approvers, "allow_own": allowOwn}})
}
