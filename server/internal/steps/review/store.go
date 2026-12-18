package review

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
)

type Store struct{}

type Check struct {
	ID         uuid.UUID       `db:"id" json:"id"`
	CheckCode  string          `db:"check_code" json:"check_code"`
	DocumentID *uuid.UUID      `db:"document_id" json:"document_id"`
	Checker    string          `db:"checker" json:"checker"`
	Version    *string         `db:"checker_version" json:"checker_version"`
	CheckedBy  *string         `db:"checked_by_name" json:"checked_by_name"`
	Result     string          `db:"result" json:"result"`
	Output     json.RawMessage `db:"output" json:"output"`
	CreatedAt  time.Time       `db:"created_at" json:"created_at"`
}

func (Store) Checks(ctx context.Context, app uuid.UUID) ([]Check, error) {
	cs := []Check{}
	err := db.Tx(ctx).SelectContext(ctx, &cs, `SELECT c.id, c.check_code, c.document_id, c.checker, c.checker_version,
		u.full_name AS checked_by_name, c.result, c.output, c.created_at FROM check_result c
		LEFT JOIN user_account u ON u.school_id = c.school_id AND u.id = c.checked_by
		WHERE c.application_id = $1 ORDER BY c.created_at DESC`, app)
	return cs, err
}

func (Store) AddCheck(ctx context.Context, app uuid.UUID, in CheckInput, checker string, version *string, by *uuid.UUID, output map[string]any) error {
	if output == nil {
		output = map[string]any{}
	}
	if in.Note != "" {
		output["note"] = in.Note
	}
	body, err := json.Marshal(output)
	if err != nil {
		return err
	}
	_, err = db.Tx(ctx).ExecContext(ctx, `INSERT INTO check_result (school_id, application_id, document_id, check_code,
		checker, checker_version, checked_by, result, output) VALUES (current_school(), $1, $2, $3, $4, $5, $6, $7, $8)`,
		app, in.DocumentID, in.CheckCode, checker, version, by, in.Result, body)
	return err
}

// IdentityConfirmed is true when the latest identity check since the last sending passed.
func (Store) IdentityConfirmed(ctx context.Context, app uuid.UUID, since *time.Time) (bool, error) {
	var result *string
	err := db.Tx(ctx).GetContext(ctx, &result, `SELECT result FROM check_result WHERE application_id = $1 AND check_code = 'IDENTITY'
		AND ($2::timestamptz IS NULL OR created_at >= $2) ORDER BY created_at DESC LIMIT 1`, app, since)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && result != nil && *result == "PASS", err
}

type Access struct {
	Status      string     `db:"status"`
	Round       int        `db:"round"`
	SurveyRule  string     `db:"survey_rule"`
	SubmittedAt *time.Time `db:"submitted_at"`
}

func (Store) Access(ctx context.Context, app uuid.UUID) (Access, error) {
	var a Access
	err := db.Tx(ctx).GetContext(ctx, &a, `SELECT status, round, survey_rule, submitted_at FROM application_access WHERE application_id = $1`, app)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

type Identity struct {
	StudentNo               string  `db:"student_no" json:"student_no"`
	SameName                *bool   `db:"same_name" json:"same_name"`
	SameNIK                 *bool   `db:"same_nik" json:"same_nik"`
	NIKLast4                *string `db:"nik_last4" json:"nik_last4"`
	NIKUsedByAnotherStudent *bool   `db:"nik_used_by_another_student" json:"nik_used_by_another_student"`
	Siblings                int     `db:"siblings" json:"siblings"`
}

func (Store) Identity(ctx context.Context, app uuid.UUID) (Identity, error) {
	var i Identity
	err := db.Tx(ctx).GetContext(ctx, &i, `SELECT m.student_no, m.same_name, m.same_nik, m.nik_last4, m.nik_used_by_another_student,
		(SELECT count(*) FROM analytics.application_link l WHERE l.kind = 'SAME_FAMILY_CARD'
		  AND (l.from_id = m.application_id OR l.to_id = m.application_id)) AS siblings
		FROM identity_match m WHERE m.application_id = $1`, app)
	if errors.Is(err, sql.ErrNoRows) {
		return i, contract.NotFound()
	}
	return i, err
}

func (Store) SystemRecommendation(ctx context.Context, app uuid.UUID) (string, error) {
	var r *string
	err := db.Tx(ctx).GetContext(ctx, &r, `SELECT final_recommendation FROM case_queue WHERE application_id = $1`, app)
	if err != nil || r == nil {
		return "", err
	}
	return *r, nil
}
