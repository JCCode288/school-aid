package caseflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
)

type Store struct{}

type Period struct {
	ID               uuid.UUID      `db:"id" json:"id"`
	Name             string         `db:"name" json:"name"`
	OpensAt          time.Time      `db:"opens_at" json:"opens_at"`
	ClosesAt         time.Time      `db:"closes_at" json:"closes_at"`
	Quota            int            `db:"quota" json:"quota"`
	SurveyRule       string         `db:"survey_rule" json:"survey_rule"`
	RequiredEvidence pq.StringArray `db:"required_evidence" json:"required_evidence"`
	RubricID         uuid.UUID      `db:"rubric_id" json:"rubric_id"`
}

const periodColumns = `p.id, p.name, p.opens_at, p.closes_at, p.quota, p.survey_rule, p.required_evidence, p.rubric_id`

func (Store) Periods(ctx context.Context) ([]Period, error) {
	var ps []Period
	err := db.Tx(ctx).SelectContext(ctx, &ps, `SELECT `+periodColumns+` FROM aid_period p ORDER BY p.opens_at DESC`)
	return ps, err
}

func (Store) Period(ctx context.Context, id uuid.UUID) (Period, error) {
	var p Period
	err := db.Tx(ctx).GetContext(ctx, &p, `SELECT `+periodColumns+` FROM aid_period p WHERE p.id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return p, contract.NotFound()
	}
	return p, err
}

// CurrentPeriod is the one open now, else the latest one that opened.
func (Store) CurrentPeriod(ctx context.Context, now time.Time) (Period, error) {
	var p Period
	err := db.Tx(ctx).GetContext(ctx, &p, `SELECT `+periodColumns+` FROM aid_period p WHERE p.opens_at <= $1
		ORDER BY (p.closes_at > $1) DESC, p.opens_at DESC LIMIT 1`, now)
	if errors.Is(err, sql.ErrNoRows) {
		return p, contract.NotFound()
	}
	return p, err
}

func (Store) AddPeriod(ctx context.Context, id uuid.UUID, in PeriodInput) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO aid_period (id, school_id, rubric_id, name, opens_at, closes_at,
		quota, survey_rule, required_evidence) VALUES ($1, current_school(), $2, $3, $4, $5, $6, $7, $8)`,
		id, in.RubricID, in.Name, in.OpensAt, in.ClosesAt, in.Quota, in.SurveyRule, pq.StringArray(in.RequiredEvidence))
	return err
}

func (Store) UpdatePeriod(ctx context.Context, id uuid.UUID, in PeriodInput) error {
	res, err := db.Tx(ctx).ExecContext(ctx, `UPDATE aid_period SET name = $2, opens_at = $3, closes_at = $4, quota = $5,
		survey_rule = $6, required_evidence = $7, rubric_id = $8 WHERE id = $1`,
		id, in.Name, in.OpensAt, in.ClosesAt, in.Quota, in.SurveyRule, pq.StringArray(in.RequiredEvidence), in.RubricID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return contract.NotFound()
	}
	return nil
}

func (Store) AddEvent(ctx context.Context, app uuid.UUID, action string, from, to *string, actor *uuid.UUID, reason string) error {
	var r *string
	if reason != "" {
		r = &reason
	}
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO application_event (school_id, application_id, action, from_status,
		to_status, actor_id, reason) VALUES (current_school(), $1, $2, $3, $4, $5, $6)`, app, action, from, to, actor, r)
	return err
}

func (Store) AddSchoolEvent(ctx context.Context, n contract.SchoolNoted) error {
	detail, err := json.Marshal(n.Detail)
	if err != nil {
		return err
	}
	var actor *uuid.UUID
	if n.ActorID != uuid.Nil {
		actor = &n.ActorID
	}
	_, err = db.Tx(ctx).ExecContext(ctx, `INSERT INTO school_event (school_id, action, subject, actor_id, detail)
		VALUES (current_school(), $1, $2, $3, $4)`, n.Action, n.Subject, actor, detail)
	return err
}

type Event struct {
	Action     string     `db:"action" json:"action"`
	FromStatus *string    `db:"from_status" json:"from_status"`
	ToStatus   *string    `db:"to_status" json:"to_status"`
	ActorName  *string    `db:"actor_name" json:"actor_name"`
	Reason     *string    `db:"reason" json:"reason"`
	OccurredAt time.Time  `db:"occurred_at" json:"occurred_at"`
}

func (Store) History(ctx context.Context, app uuid.UUID) ([]Event, error) {
	var es []Event
	err := db.Tx(ctx).SelectContext(ctx, &es, `SELECT e.action, e.from_status, e.to_status, u.full_name AS actor_name,
		e.reason, e.occurred_at FROM application_event e
		LEFT JOIN user_account u ON u.school_id = e.school_id AND u.id = e.actor_id
		WHERE e.application_id = $1 ORDER BY e.occurred_at`, app)
	return es, err
}

type QueueRow struct {
	ApplicationID       uuid.UUID  `db:"application_id" json:"application_id"`
	Status              string     `db:"status" json:"status"`
	Round               int        `db:"round" json:"round"`
	SubmittedAt         *time.Time `db:"submitted_at" json:"submitted_at"`
	StudentNo           string     `db:"student_no" json:"student_no"`
	FullName            string     `db:"full_name" json:"full_name"`
	ClassName           string     `db:"class_name" json:"class_name"`
	SystemScore         *float64   `db:"system_score" json:"system_score"`
	FinalScore          *float64   `db:"final_score" json:"final_score"`
	IsOverridden        *bool      `db:"is_overridden" json:"is_overridden"`
	FinalRecommendation *string    `db:"final_recommendation" json:"final_recommendation"`
	SurveyorID          *uuid.UUID `db:"surveyor_id" json:"surveyor_id"`
	ScheduledFor        *time.Time `db:"scheduled_for" json:"scheduled_for"`
	VisitedAt           *time.Time `db:"visited_at" json:"visited_at"`
	StatusSince         *time.Time `db:"status_since" json:"status_since"`
}

type QueueFilter struct {
	Period  uuid.UUID
	Status  []string
	Search  string
	Mine    *uuid.UUID
	Sort    string
	Limit   int
	Offset  int
}

func (Store) Queue(ctx context.Context, f QueueFilter) ([]QueueRow, error) {
	order := "q.final_score DESC NULLS LAST, q.application_id"
	if f.Sort == "waiting" {
		order = "q.status_since NULLS FIRST, q.application_id"
	}
	var rs []QueueRow
	err := db.Tx(ctx).SelectContext(ctx, &rs, `SELECT q.application_id, q.status, q.round, q.submitted_at, q.student_no,
		q.full_name, q.class_name, q.system_score, q.final_score, q.is_overridden, q.final_recommendation, q.surveyor_id,
		q.scheduled_for, q.visited_at, q.status_since
		FROM case_queue q
		WHERE q.period_id = $1 AND (cardinality($2::text[]) = 0 OR q.status = ANY($2))
		  AND ($3 = '' OR q.full_name ILIKE '%' || $3 || '%' OR q.student_no = $3)
		  AND ($4::uuid IS NULL OR q.surveyor_id = $4)
		ORDER BY `+order+` LIMIT $5 OFFSET $6`,
		f.Period, pq.StringArray(f.Status), f.Search, f.Mine, f.Limit, f.Offset)
	return rs, err
}

type Count struct {
	Status string `db:"status" json:"status"`
	Count  int    `db:"count" json:"count"`
}

func (Store) Counts(ctx context.Context, period uuid.UUID) ([]Count, error) {
	var cs []Count
	err := db.Tx(ctx).SelectContext(ctx, &cs, `SELECT status, count(*) AS count FROM case_queue WHERE period_id = $1
		GROUP BY status ORDER BY status`, period)
	return cs, err
}

func (Store) VisitedThisRound(ctx context.Context, app uuid.UUID) (bool, error) {
	var ok bool
	err := db.Tx(ctx).GetContext(ctx, &ok, `SELECT EXISTS (SELECT 1 FROM case_queue WHERE application_id = $1 AND visited_at IS NOT NULL)`, app)
	return ok, err
}
