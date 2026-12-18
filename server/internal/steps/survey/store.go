package survey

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

type questionRow struct {
	Question
	Opts pq.StringArray `db:"options"`
}

func (Store) Questions(ctx context.Context, all bool) ([]Question, error) {
	var rows []questionRow
	err := db.Tx(ctx).SelectContext(ctx, &rows, `SELECT code, label, kind, options, is_required, sort_no, is_active
		FROM survey_question WHERE $1 OR is_active ORDER BY sort_no, code`, all)
	qs := make([]Question, 0, len(rows))
	for _, r := range rows {
		r.Question.Options = []string(r.Opts)
		if r.Question.Options == nil {
			r.Question.Options = []string{}
		}
		qs = append(qs, r.Question)
	}
	return qs, err
}

func (Store) SaveQuestion(ctx context.Context, q Question, create bool) error {
	sqlText := `INSERT INTO survey_question (school_id, code, label, kind, options, is_required, sort_no, is_active)
		VALUES (current_school(), $1, $2, $3, $4, $5, $6, $7)`
	if !create {
		sqlText = `UPDATE survey_question SET label = $2, kind = $3, options = $4, is_required = $5, sort_no = $6, is_active = $7
			WHERE code = $1`
	}
	res, err := db.Tx(ctx).ExecContext(ctx, sqlText, q.Code, q.Label, q.Kind, pq.StringArray(q.Options), q.IsRequired, q.SortNo, q.IsActive)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return contract.NotFound()
	}
	return nil
}

type Access struct {
	Status     string `db:"status"`
	Round      int    `db:"round"`
	SurveyRule string `db:"survey_rule"`
}

func (Store) Access(ctx context.Context, app uuid.UUID) (Access, error) {
	var a Access
	err := db.Tx(ctx).GetContext(ctx, &a, `SELECT status, round, survey_rule FROM application_access WHERE application_id = $1`, app)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

func (Store) Assign(ctx context.Context, id, app uuid.UUID, round int, surveyor uuid.UUID, day time.Time, selectedBy string) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO survey (id, school_id, application_id, round, surveyor_id, scheduled_for, selected_by)
		VALUES ($1, current_school(), $2, $3, $4, $5, $6)
		ON CONFLICT (school_id, application_id, round) DO UPDATE SET surveyor_id = EXCLUDED.surveyor_id,
		scheduled_for = EXCLUDED.scheduled_for WHERE survey.visited_at IS NULL`,
		id, app, round, surveyor, day, selectedBy)
	return err
}

type VisitRow struct {
	ID             uuid.UUID       `db:"id" json:"id"`
	ApplicationID  uuid.UUID       `db:"application_id" json:"application_id"`
	Round          int             `db:"round" json:"round"`
	SurveyorID     uuid.UUID       `db:"surveyor_id" json:"surveyor_id"`
	SurveyorName   string          `db:"surveyor_name" json:"surveyor_name"`
	ScheduledFor   time.Time       `db:"scheduled_for" json:"scheduled_for"`
	VisitedAt      *time.Time      `db:"visited_at" json:"visited_at"`
	SelectedBy     string          `db:"selected_by" json:"selected_by"`
	FilledIn       string          `db:"filled_in" json:"filled_in"`
	DataMatches    *bool           `db:"data_matches" json:"data_matches"`
	Findings       *string         `db:"findings" json:"findings"`
	Recommendation *string         `db:"recommendation" json:"recommendation"`
	Answers        json.RawMessage `db:"answers" json:"answers"`
	StudentNo      string          `db:"student_no" json:"student_no"`
	FullName       string          `db:"full_name" json:"full_name"`
	ClassName      string          `db:"class_name" json:"class_name"`
	People         int             `db:"people" json:"declared_people"`
	ParentsIncome  int64           `db:"parents_income" json:"declared_parents_income"`
	Housing        *string         `db:"housing" json:"declared_housing"`
	Address        string          `db:"-" json:"address"`
	Village        string          `db:"-" json:"village"`
}

const visitColumns = `s.id, s.application_id, s.round, s.surveyor_id, u.full_name AS surveyor_name, s.scheduled_for, s.visited_at,
	s.selected_by, s.filled_in, s.data_matches, s.findings, s.recommendation, s.answers, f.student_no, f.full_name, f.class_name,
	f.people, f.parents_income, f.housing`

const visitFrom = ` FROM survey s JOIN declared_facts f ON f.school_id = s.school_id AND f.application_id = s.application_id
	JOIN user_account u ON u.school_id = s.school_id AND u.id = s.surveyor_id `

func (Store) Visits(ctx context.Context, surveyor *uuid.UUID, open bool) ([]VisitRow, error) {
	vs := []VisitRow{}
	err := db.Tx(ctx).SelectContext(ctx, &vs, `SELECT `+visitColumns+visitFrom+`
		WHERE s.round = f.round AND ($1::uuid IS NULL OR s.surveyor_id = $1) AND (NOT $2 OR s.visited_at IS NULL)
		ORDER BY s.scheduled_for, f.full_name`, surveyor, open)
	return vs, err
}

func (Store) Visit(ctx context.Context, id uuid.UUID) (VisitRow, error) {
	var v VisitRow
	err := db.Tx(ctx).GetContext(ctx, &v, `SELECT `+visitColumns+visitFrom+`WHERE s.id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return v, contract.NotFound()
	}
	return v, err
}

func (Store) VisitOf(ctx context.Context, app uuid.UUID, round int) (*VisitRow, error) {
	var v VisitRow
	err := db.Tx(ctx).GetContext(ctx, &v, `SELECT `+visitColumns+visitFrom+`WHERE s.application_id = $1 AND s.round = $2`, app, round)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &v, err
}

func (Store) Record(ctx context.Context, id uuid.UUID, v Visit, filledIn string, checkedBy *uuid.UUID) error {
	answers, err := json.Marshal(v.Answers)
	if err != nil {
		return err
	}
	var checkedAt *time.Time
	if checkedBy != nil {
		now := time.Now()
		checkedAt = &now
	}
	_, err = db.Tx(ctx).ExecContext(ctx, `UPDATE survey SET answers = $2, data_matches = $3, findings = $4, recommendation = $5,
		visited_at = $6, filled_in = $7, checked_by = $8, checked_at = $9 WHERE id = $1`,
		id, answers, v.DataMatches, v.Findings, v.Recommendation, v.VisitedAt, filledIn, checkedBy, checkedAt)
	return err
}

// LowScoring finds sent cases below the review threshold with no visit this round, for random checks.
func (Store) LowScoring(ctx context.Context, period uuid.UUID) ([]struct {
	ApplicationID uuid.UUID `db:"application_id"`
	Round         int       `db:"round"`
}, error) {
	var rows []struct {
		ApplicationID uuid.UUID `db:"application_id"`
		Round         int       `db:"round"`
	}
	err := db.Tx(ctx).SelectContext(ctx, &rows, `SELECT application_id, round FROM case_queue WHERE period_id = $1
		AND final_recommendation = 'LOW_PRIORITY' AND survey_id IS NULL AND status NOT IN ('WITHDRAWN','SUBMITTED')`, period)
	return rows, err
}
