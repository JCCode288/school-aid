package scoring

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
)

type Store struct{}

func (Store) AddFormula(ctx context.Context, f Formula) (uuid.UUID, error) {
	t := db.Tx(ctx)
	id := uuid.New()
	var version int
	if err := t.GetContext(ctx, &version, `SELECT coalesce(max(version), 0) + 1 FROM rubric WHERE name = $1`, f.Name); err != nil {
		return id, err
	}
	if _, err := t.ExecContext(ctx, `INSERT INTO rubric (id, school_id, name, version, poverty_line, survey_threshold,
		review_threshold, change_note) VALUES ($1, current_school(), $2, $3, $4, $5, $6, $7)`,
		id, f.Name, version, f.PovertyLine, f.SurveyThreshold, f.ReviewThreshold, nullable(f.ChangeNote)); err != nil {
		return id, err
	}
	for _, c := range f.Criteria {
		cid := uuid.New()
		if _, err := t.ExecContext(ctx, `INSERT INTO rubric_criterion (id, school_id, rubric_id, code, weight)
			VALUES ($1, current_school(), $2, $3, $4)`, cid, id, c.Code, c.Weight); err != nil {
			return id, err
		}
		for _, b := range c.Bands {
			if _, err := t.ExecContext(ctx, `INSERT INTO criterion_band (school_id, criterion_id, match_code, value_range, points)
				VALUES (current_school(), $1, $2, $3::numrange, $4)`, cid, nullable(b.Match), nullable(b.Range), b.Points); err != nil {
				return id, err
			}
		}
	}
	return id, nil
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (Store) Formula(ctx context.Context, id uuid.UUID) (Formula, error) {
	var f Formula
	var note *string
	row := db.Tx(ctx).QueryRowxContext(ctx, `SELECT id, name, version, status, poverty_line, survey_threshold, review_threshold,
		change_note FROM rubric WHERE id = $1`, id)
	if err := row.Scan(&f.ID, &f.Name, &f.Version, &f.Status, &f.PovertyLine, &f.SurveyThreshold, &f.ReviewThreshold, &note); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return f, contract.NotFound()
		}
		return f, err
	}
	if note != nil {
		f.ChangeNote = *note
	}
	rows, err := db.Tx(ctx).QueryxContext(ctx, `SELECT c.id, c.code, c.weight, b.match_code, b.value_range::text, b.points
		FROM rubric_criterion c JOIN criterion_band b ON b.criterion_id = c.id
		WHERE c.rubric_id = $1 ORDER BY c.weight DESC, c.code, b.points DESC`, id)
	if err != nil {
		return f, err
	}
	defer rows.Close()
	index := map[uuid.UUID]int{}
	for rows.Next() {
		var cid uuid.UUID
		var code string
		var weight decimal.Decimal
		var match, rng *string
		var points int
		if err := rows.Scan(&cid, &code, &weight, &match, &rng, &points); err != nil {
			return f, err
		}
		i, ok := index[cid]
		if !ok {
			f.Criteria = append(f.Criteria, Criterion{ID: cid, Code: code, Weight: weight})
			i = len(f.Criteria) - 1
			index[cid] = i
		}
		b := Band{Points: points}
		if match != nil {
			b.Match = *match
		}
		if rng != nil {
			b.Range = *rng
		}
		f.Criteria[i].Bands = append(f.Criteria[i].Bands, b)
	}
	return f, rows.Err()
}

func (Store) Formulas(ctx context.Context) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := db.Tx(ctx).SelectContext(ctx, &ids, `SELECT id FROM rubric ORDER BY name, version DESC`)
	return ids, err
}

func (Store) ActiveFormula(ctx context.Context) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.Tx(ctx).GetContext(ctx, &id, `SELECT id FROM rubric WHERE status = 'ACTIVE' ORDER BY version DESC LIMIT 1`)
	if errors.Is(err, sql.ErrNoRows) {
		return id, contract.Conflict("no_active_formula")
	}
	return id, err
}

// Activate makes a formula live; the trigger refuses it without an agreed request.
func (Store) Activate(ctx context.Context, id, approver uuid.UUID) (uuid.UUID, error) {
	var previous uuid.UUID
	err := db.Tx(ctx).GetContext(ctx, &previous, `SELECT id FROM rubric WHERE status = 'ACTIVE' AND id <> $1
		ORDER BY version DESC LIMIT 1`, id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return previous, err
	}
	if _, err := db.Tx(ctx).ExecContext(ctx, `UPDATE rubric SET approved_by = $2 WHERE id = $1 AND status = 'DRAFT'`, id, approver); err != nil {
		return previous, err
	}
	if _, err := db.Tx(ctx).ExecContext(ctx, `UPDATE rubric SET status = 'ACTIVE' WHERE id = $1`, id); err != nil {
		return previous, err
	}
	if previous != uuid.Nil {
		if _, err := db.Tx(ctx).ExecContext(ctx, `UPDATE rubric SET status = 'RETIRED' WHERE id = $1`, previous); err != nil {
			return previous, err
		}
	}
	return previous, nil
}

func (Store) AddAssessment(ctx context.Context, app, rubric uuid.UUID, r Result) (uuid.UUID, error) {
	id := uuid.New()
	if _, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO assessment (id, school_id, application_id, rubric_id, run_no,
		total_score, system_recommendation) VALUES ($1, current_school(), $2, $3,
		(SELECT coalesce(max(run_no), 0) + 1 FROM assessment WHERE application_id = $2), $4, $5)`,
		id, app, rubric, r.Total, r.Recommendation); err != nil {
		return id, err
	}
	for _, s := range r.Scores {
		if _, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO assessment_score (school_id, assessment_id, criterion_id,
			raw_value, points, weighted_score) VALUES (current_school(), $1, $2, $3, $4, $5)`,
			id, s.CriterionID, s.Raw, s.Points, s.Weighted); err != nil {
			return id, err
		}
	}
	return id, nil
}

type Assessment struct {
	ID                     uuid.UUID       `db:"id" json:"id"`
	RubricID               uuid.UUID       `db:"rubric_id" json:"rubric_id"`
	RunNo                  int             `db:"run_no" json:"run_no"`
	Total                  decimal.Decimal `db:"total_score" json:"system_score"`
	SystemRecommendation   string          `db:"system_recommendation" json:"system_recommendation"`
	ScoredAt               time.Time       `db:"scored_at" json:"scored_at"`
	AssessorRecommendation *string         `db:"assessor_recommendation" json:"assessor_recommendation"`
	AssessorReason         *string         `db:"assessor_reason" json:"assessor_reason"`
	FinalScore             decimal.Decimal `db:"final_score" json:"final_score"`
	IsOverridden           bool            `db:"is_overridden" json:"is_overridden"`
	FinalRecommendation    string          `db:"final_recommendation" json:"final_recommendation"`
}

func (Store) Latest(ctx context.Context, app uuid.UUID) (Assessment, error) {
	var a Assessment
	err := db.Tx(ctx).GetContext(ctx, &a, `SELECT s.id, s.rubric_id, s.run_no, s.total_score, s.system_recommendation,
		s.scored_at, s.assessor_recommendation, s.assessor_reason, e.final_score, e.is_overridden, e.final_recommendation
		FROM assessment s JOIN effective_score e ON e.assessment_id = s.id WHERE s.application_id = $1`, app)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

type ScoreRow struct {
	CriterionID uuid.UUID       `db:"criterion_id" json:"criterion_id"`
	Code        string          `db:"code" json:"code"`
	Weight      decimal.Decimal `db:"weight" json:"weight"`
	Raw         string          `db:"raw_value" json:"raw_value"`
	Points      int             `db:"points" json:"points"`
	Weighted    decimal.Decimal `db:"weighted_score" json:"weighted_score"`
	Override    *int            `db:"override_points" json:"override_points"`
}

func (Store) Scores(ctx context.Context, assessment uuid.UUID) ([]ScoreRow, error) {
	rs := []ScoreRow{}
	err := db.Tx(ctx).SelectContext(ctx, &rs, `SELECT p.criterion_id, c.code, c.weight, p.raw_value, p.points, p.weighted_score,
		(SELECT o.new_points FROM score_override o WHERE o.assessment_id = p.assessment_id AND o.criterion_id = p.criterion_id
		 AND o.approved_at IS NOT NULL AND o.revoked_at IS NULL) AS override_points
		FROM assessment_score p JOIN rubric_criterion c ON c.id = p.criterion_id WHERE p.assessment_id = $1
		ORDER BY c.weight DESC, c.code`, assessment)
	return rs, err
}

type Override struct {
	ID         uuid.UUID        `db:"id" json:"id"`
	Code       *string          `db:"code" json:"criterion"`
	NewPoints  *int             `db:"new_points" json:"new_points"`
	NewTotal   *decimal.Decimal `db:"new_total" json:"new_total"`
	Reason     string           `db:"reason" json:"reason"`
	MadeBy     string           `db:"made_by_name" json:"made_by_name"`
	MadeAt     time.Time        `db:"made_at" json:"made_at"`
	ApprovedAt *time.Time       `db:"approved_at" json:"approved_at"`
	RevokedAt  *time.Time       `db:"revoked_at" json:"revoked_at"`
}

func (Store) Overrides(ctx context.Context, assessment uuid.UUID) ([]Override, error) {
	os := []Override{}
	err := db.Tx(ctx).SelectContext(ctx, &os, `SELECT o.id, c.code, o.new_points, o.new_total, o.reason, u.full_name AS made_by_name,
		o.made_at, o.approved_at, o.revoked_at FROM score_override o
		LEFT JOIN rubric_criterion c ON c.id = o.criterion_id
		JOIN user_account u ON u.school_id = o.school_id AND u.id = o.made_by
		WHERE o.assessment_id = $1 ORDER BY o.made_at DESC`, assessment)
	return os, err
}

func (Store) CriterionID(ctx context.Context, rubric uuid.UUID, code string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.Tx(ctx).GetContext(ctx, &id, `SELECT id FROM rubric_criterion WHERE rubric_id = $1 AND code = $2`, rubric, code)
	if errors.Is(err, sql.ErrNoRows) {
		return id, contract.Invalid("value_not_allowed", "criterion")
	}
	return id, err
}

func (Store) AddOverride(ctx context.Context, id, assessment uuid.UUID, criterion *uuid.UUID, o OverrideInput, by uuid.UUID) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO score_override (id, school_id, assessment_id, criterion_id, new_points,
		new_total, reason, made_by) VALUES ($1, current_school(), $2, $3, $4, $5, $6, $7)`,
		id, assessment, criterion, o.NewPoints, o.NewTotal, o.Reason, by)
	return err
}

func (Store) ApproveOverride(ctx context.Context, id, approver uuid.UUID) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `UPDATE score_override SET approved_by = $2, approved_at = now() WHERE id = $1`, id, approver)
	return err
}

func (Store) RevokeOverride(ctx context.Context, id uuid.UUID) error {
	res, err := db.Tx(ctx).ExecContext(ctx, `UPDATE score_override SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return contract.NotFound()
	}
	return nil
}

func (Store) OverrideApplication(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	var app uuid.UUID
	err := db.Tx(ctx).GetContext(ctx, &app, `SELECT s.application_id FROM score_override o JOIN assessment s ON s.id = o.assessment_id
		WHERE o.id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return app, contract.NotFound()
	}
	return app, err
}

func (Store) SetRecommendation(ctx context.Context, assessment, by uuid.UUID, rec, reason string) error {
	var r *string
	if reason != "" {
		r = &reason
	}
	_, err := db.Tx(ctx).ExecContext(ctx, `UPDATE assessment SET assessor_id = $2, assessor_recommendation = $3,
		assessor_reason = $4, reviewed_at = now() WHERE id = $1`, assessment, by, rec, r)
	return err
}
