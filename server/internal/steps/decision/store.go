package decision

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
)

type Store struct{}

type Access struct {
	Status     string    `db:"status"`
	Round      int       `db:"round"`
	PeriodID   uuid.UUID `db:"period_id"`
	Quota      int       `db:"quota"`
	SurveyRule string    `db:"survey_rule"`
}

func (Store) Access(ctx context.Context, app uuid.UUID) (Access, error) {
	var a Access
	err := db.Tx(ctx).GetContext(ctx, &a, `SELECT status, round, period_id, quota, survey_rule FROM application_access WHERE application_id = $1`, app)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

func (Store) Insert(ctx context.Context, app uuid.UUID, round int, result, reason string, by uuid.UUID) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO decision (school_id, application_id, round, result, reason, decided_by)
		VALUES (current_school(), $1, $2, $3, $4, $5)`, app, round, result, reason, by)
	return err
}

type Quota struct {
	Quota           int `db:"quota" json:"quota"`
	Approved        int `db:"approved" json:"approved"`
	ProposedApprove int `db:"proposed_approve" json:"proposed_approve"`
	ProposedReject  int `db:"proposed_reject" json:"proposed_reject"`
	Rejected        int `db:"rejected" json:"rejected"`
}

func (Store) Quota(ctx context.Context, period uuid.UUID) (Quota, error) {
	var q Quota
	err := db.Tx(ctx).GetContext(ctx, &q, `SELECT coalesce((SELECT max(quota) FROM application_access WHERE period_id = $1), 0) AS quota,
		(SELECT count(*) FROM case_queue WHERE period_id = $1 AND status = 'APPROVED') AS approved,
		(SELECT count(*) FROM case_queue WHERE period_id = $1 AND status = 'REJECTED') AS rejected,
		(SELECT count(*) FROM approval_inbox WHERE period_id = $1 AND action = 'DECISION' AND status = 'OPEN' AND proposal = 'APPROVED') AS proposed_approve,
		(SELECT count(*) FROM approval_inbox WHERE period_id = $1 AND action = 'DECISION' AND status = 'OPEN' AND proposal = 'REJECTED') AS proposed_reject`,
		period)
	return q, err
}

type Candidate struct {
	ApplicationID       uuid.UUID  `db:"application_id" json:"application_id"`
	Status              string     `db:"status" json:"status"`
	StudentNo           string     `db:"student_no" json:"student_no"`
	FullName            string     `db:"full_name" json:"full_name"`
	ClassName           string     `db:"class_name" json:"class_name"`
	FinalScore          *float64   `db:"final_score" json:"final_score"`
	SystemScore         *float64   `db:"system_score" json:"system_score"`
	IsOverridden        *bool      `db:"is_overridden" json:"is_overridden"`
	FinalRecommendation *string    `db:"final_recommendation" json:"final_recommendation"`
	VisitedAt           *time.Time `db:"visited_at" json:"visited_at"`
}

func (Store) Candidates(ctx context.Context, period uuid.UUID) ([]Candidate, error) {
	cs := []Candidate{}
	err := db.Tx(ctx).SelectContext(ctx, &cs, `SELECT application_id, status, student_no, full_name, class_name,
		final_score::float8, system_score::float8, is_overridden, final_recommendation, visited_at FROM case_queue
		WHERE period_id = $1 AND status IN ('VERIFIED','SURVEYED') ORDER BY final_score DESC NULLS LAST, application_id`, period)
	return cs, err
}

type Result struct {
	ApplicationID uuid.UUID `db:"application_id" json:"application_id"`
	StudentNo     string    `db:"student_no" json:"student_no"`
	FullName      string    `db:"full_name" json:"full_name"`
	ClassName     string    `db:"class_name" json:"class_name"`
	Result        string    `db:"result" json:"result"`
	Reason        string    `db:"reason" json:"reason"`
	DecidedAt     time.Time `db:"decided_at" json:"decided_at"`
}

// Results come only from result_list, which cannot show an undecided case.
func (Store) Results(ctx context.Context, period uuid.UUID) ([]Result, error) {
	rs := []Result{}
	err := db.Tx(ctx).SelectContext(ctx, &rs, `SELECT application_id, student_no, full_name, class_name, result, reason, decided_at
		FROM result_list WHERE period_id = $1 ORDER BY class_name, full_name`, period)
	return rs, err
}

func (Store) PeriodName(ctx context.Context, period uuid.UUID) (string, string, error) {
	var row struct {
		Name     string `db:"name"`
		TimeZone string `db:"time_zone"`
	}
	err := db.Tx(ctx).GetContext(ctx, &row, `SELECT DISTINCT r.period AS name, s.time_zone FROM result_list r, school s
		WHERE r.period_id = $1 AND s.id = current_school()`, period)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "Asia/Jakarta", nil
	}
	return row.Name, row.TimeZone, err
}
