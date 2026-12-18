package approval

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
)

type Store struct{}

func (Store) Open(ctx context.Context, id uuid.UUID, in OpenInput) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO approval_request (id, school_id, workflow_id, action, application_id,
		override_id, rubric_id, proposal, reason, requested_by)
		VALUES ($1, current_school(), $2, $3, $4, $5, $6, $7, $8, $9)`,
		id, uuid.Nil, in.Action, in.ApplicationID, in.OverrideID, in.RubricID, in.Proposal, in.Reason, in.RequestedBy)
	return err
}

type Request struct {
	ID              uuid.UUID      `db:"request_id" json:"id"`
	Action          string         `db:"action" json:"action"`
	Proposal        string         `db:"proposal" json:"proposal"`
	Reason          string         `db:"reason" json:"reason"`
	Status          string         `db:"status" json:"status"`
	CurrentStep     int            `db:"current_step" json:"current_step"`
	CreatedAt       time.Time      `db:"created_at" json:"created_at"`
	ClosedAt        *time.Time     `db:"closed_at" json:"closed_at"`
	RequestedBy     uuid.UUID      `db:"requested_by" json:"requested_by"`
	RequestedByName string         `db:"requested_by_name" json:"requested_by_name"`
	ApplicationID   *uuid.UUID     `db:"application_id" json:"application_id"`
	Round           *int           `db:"round" json:"round"`
	OverrideID      *uuid.UUID     `db:"override_id" json:"override_id"`
	RubricID        *uuid.UUID     `db:"rubric_id" json:"rubric_id"`
	StudentName     *string        `db:"student_name" json:"student_name"`
	StudentNo       *string        `db:"student_no" json:"student_no"`
	ClassName       *string        `db:"class_name" json:"class_name"`
	PeriodID        *uuid.UUID     `db:"period_id" json:"period_id"`
	FinalScore      *float64       `db:"final_score" json:"final_score"`
	SystemScore     *float64       `db:"system_score" json:"system_score"`
	VisitResult     *string        `db:"visit_result" json:"visit_result"`
	VisitedAt       *time.Time     `db:"visited_at" json:"visited_at"`
	ApproverIDs     pq.StringArray `db:"approver_ids" json:"-"`
	AllowOwn        bool           `db:"allow_own" json:"allow_own"`
	CanVote         bool           `db:"-" json:"can_vote"`
}

const requestColumns = `request_id, action, proposal, reason, status, current_step, created_at, closed_at, requested_by,
	requested_by_name, application_id, round, override_id, rubric_id, student_name, student_no, class_name, period_id,
	final_score::float8, system_score::float8, visit_result, visited_at, approver_ids::text[], allow_own`

func (Store) Request(ctx context.Context, id uuid.UUID) (Request, error) {
	var r Request
	err := db.Tx(ctx).GetContext(ctx, &r, `SELECT `+requestColumns+` FROM approval_inbox WHERE request_id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return r, contract.NotFound()
	}
	return r, err
}

func (Store) Requests(ctx context.Context, status, action string, applicant *uuid.UUID) ([]Request, error) {
	rs := []Request{}
	err := db.Tx(ctx).SelectContext(ctx, &rs, `SELECT `+requestColumns+` FROM approval_inbox
		WHERE ($1 = '' OR status = $1) AND ($2 = '' OR action = $2) AND ($3::uuid IS NULL OR application_id = $3)
		ORDER BY created_at DESC LIMIT 500`, status, action, applicant)
	return rs, err
}

func (Store) Vote(ctx context.Context, request, user uuid.UUID, vote, note string) error {
	var n *string
	if note != "" {
		n = &note
	}
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO approval_vote (school_id, request_id, user_id, vote, note)
		VALUES (current_school(), $1, $2, $3, $4)`, request, user, vote, n)
	return err
}

type Workflow struct {
	ID        uuid.UUID `db:"id" json:"id"`
	Action    string    `db:"action" json:"action"`
	Version   int       `db:"version" json:"version"`
	AllowOwn  bool      `db:"allow_own" json:"allow_own"`
	Approvers []Person  `db:"-" json:"approvers"`
	StepID    uuid.UUID `db:"step_id" json:"-"`
}

type Person struct {
	ID       uuid.UUID `db:"id" json:"id"`
	FullName string    `db:"full_name" json:"full_name"`
}

func (Store) Workflows(ctx context.Context) ([]Workflow, error) {
	ws := []Workflow{}
	if err := db.Tx(ctx).SelectContext(ctx, &ws, `SELECT w.id, w.action, w.version, s.allow_own, s.id AS step_id
		FROM approval_workflow w JOIN approval_step s ON s.school_id = w.school_id AND s.workflow_id = w.id AND s.step_no = 1
		WHERE w.is_active ORDER BY w.action`); err != nil {
		return nil, err
	}
	for i := range ws {
		ws[i].Approvers = []Person{}
		if err := db.Tx(ctx).SelectContext(ctx, &ws[i].Approvers, `SELECT u.id, u.full_name FROM approval_step_user su
			JOIN user_account u ON u.school_id = su.school_id AND u.id = su.user_id WHERE su.step_id = $1
			ORDER BY u.full_name`, ws[i].StepID); err != nil {
			return nil, err
		}
	}
	return ws, nil
}

// NewVersion replaces the active workflow of an action: a used workflow is never edited.
func (Store) NewVersion(ctx context.Context, action string, approvers []uuid.UUID, allowOwn bool) error {
	t := db.Tx(ctx)
	var next int
	if err := t.GetContext(ctx, &next, `SELECT coalesce(max(version), 0) + 1 FROM approval_workflow WHERE action = $1`, action); err != nil {
		return err
	}
	if _, err := t.ExecContext(ctx, `UPDATE approval_workflow SET is_active = false WHERE action = $1 AND is_active`, action); err != nil {
		return err
	}
	wf, step := uuid.New(), uuid.New()
	if _, err := t.ExecContext(ctx, `INSERT INTO approval_workflow (id, school_id, action, version, is_active)
		VALUES ($1, current_school(), $2, $3, true)`, wf, action, next); err != nil {
		return err
	}
	if _, err := t.ExecContext(ctx, `INSERT INTO approval_step (id, school_id, workflow_id, step_no, name, min_approvals, allow_own)
		VALUES ($1, current_school(), $2, 1, 'Persetujuan', 1, $3)`, step, wf, allowOwn); err != nil {
		return err
	}
	for _, u := range approvers {
		if _, err := t.ExecContext(ctx, `INSERT INTO approval_step_user (school_id, step_id, user_id)
			VALUES (current_school(), $1, $2)`, step, u); err != nil {
			return err
		}
	}
	return nil
}

// ActiveAssessors counts people who can check cases now; with one, the workflow must let them approve their own.
func (Store) ActiveAssessors(ctx context.Context) (int, error) {
	var n int
	err := db.Tx(ctx).GetContext(ctx, &n, `SELECT count(DISTINCT user_id) FROM user_right WHERE permission = 'CASE_CHECK'`)
	return n, err
}

func (Store) ActiveStaff(ctx context.Context, ids []uuid.UUID) (int, error) {
	var n int
	err := db.Tx(ctx).GetContext(ctx, &n, `SELECT count(*) FROM user_account WHERE id = ANY($1) AND is_active`, pq.Array(ids))
	return n, err
}
