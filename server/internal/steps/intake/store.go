package intake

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

type Application struct {
	ID             uuid.UUID  `db:"id" json:"id"`
	PeriodID       uuid.UUID  `db:"period_id" json:"period_id"`
	StudentID      uuid.UUID  `db:"student_id" json:"student_id"`
	Status         string     `db:"status" json:"status"`
	Round          int        `db:"round" json:"round"`
	Housing        *string    `db:"housing" json:"housing"`
	ParentStatus   *string    `db:"parent_status" json:"parent_status"`
	HasSocialAid   *bool      `db:"has_social_aid" json:"has_social_aid"`
	NIKLast4       *string    `db:"nik_last4" json:"nik_last4"`
	HasFamilyCard  bool       `db:"has_family_card" json:"has_family_card"`
	SubmittedAt    *time.Time `db:"submitted_at" json:"submitted_at"`
	LockVersion    int        `db:"lock_version" json:"lock_version"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	NIKEnc        []byte     `db:"nik_enc" json:"-"`
	NIKKeyID       *uuid.UUID `db:"nik_key_id" json:"-"`
	NIKHMAC        []byte     `db:"nik_hmac" json:"-"`
	HouseholdID    *uuid.UUID `db:"household_id" json:"-"`
}

const appColumns = `a.id, a.period_id, a.student_id, a.status, a.round, a.housing, a.parent_status, a.has_social_aid,
	a.nik_last4, a.family_card_hmac IS NOT NULL AS has_family_card, a.submitted_at, a.lock_version, a.created_at,
	a.nik_enc, a.nik_key_id, a.nik_hmac, a.household_id`

const appFrom = ` FROM application a `

func (Store) Get(ctx context.Context, id uuid.UUID) (Application, error) {
	var a Application
	err := db.Tx(ctx).GetContext(ctx, &a, `SELECT `+appColumns+appFrom+`WHERE a.id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

// Lock reads the application and holds it until the transaction ends, so two saves can't interleave.
func (Store) Lock(ctx context.Context, id uuid.UUID) (Application, error) {
	var a Application
	err := db.Tx(ctx).GetContext(ctx, &a, `SELECT `+appColumns+appFrom+`WHERE a.id = $1 FOR UPDATE OF a`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

func (Store) Latest(ctx context.Context, student uuid.UUID) (Application, error) {
	var a Application
	err := db.Tx(ctx).GetContext(ctx, &a, `SELECT `+appColumns+appFrom+`WHERE a.student_id = $1
		ORDER BY (a.status NOT IN ('APPROVED','REJECTED','WITHDRAWN')) DESC, a.created_at DESC LIMIT 1`, student)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

func (Store) Insert(ctx context.Context, id, period, student uuid.UUID) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO application (id, school_id, period_id, student_id)
		VALUES ($1, current_school(), $2, $3)`, id, period, student)
	return err
}

type Changes struct {
	Housing        *string
	ParentStatus   *string
	HasSocialAid   *bool
	FamilyCardHMAC []byte
}

func (Store) Update(ctx context.Context, id uuid.UUID, version int, c Changes) (int, error) {
	var next int
	err := db.Tx(ctx).GetContext(ctx, &next, `UPDATE application SET housing = coalesce($3, housing),
		parent_status = coalesce($4, parent_status), has_social_aid = coalesce($5, has_social_aid),
		family_card_hmac = coalesce($6, family_card_hmac), lock_version = lock_version + 1
		WHERE id = $1 AND lock_version = $2 RETURNING lock_version`,
		id, version, c.Housing, c.ParentStatus, c.HasSocialAid, c.FamilyCardHMAC)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, contract.Conflict("stale_version")
	}
	return next, err
}

func (Store) Household(ctx context.Context, app uuid.UUID) ([]Member, error) {
	ms := []Member{}
	err := db.Tx(ctx).SelectContext(ctx, &ms, `SELECT full_name, relation, employment, monthly_income, in_education
		FROM household_member WHERE application_id = $1
		ORDER BY array_position(ARRAY['APPLICANT','FATHER','MOTHER','GUARDIAN','SIBLING','OTHER'], relation), full_name`, app)
	return ms, err
}

func (Store) ReplaceHousehold(ctx context.Context, app uuid.UUID, ms []Member) error {
	if _, err := db.Tx(ctx).ExecContext(ctx, `DELETE FROM household_member WHERE application_id = $1`, app); err != nil {
		return err
	}
	for _, m := range ms {
		if _, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO household_member (school_id, application_id, full_name,
			relation, employment, monthly_income, in_education) VALUES (current_school(), $1, $2, $3, $4, $5, $6)`,
			app, m.FullName, m.Relation, m.Employment, m.MonthlyIncome, m.InEducation); err != nil {
			return err
		}
	}
	return nil
}

func (Store) SetNIK(ctx context.Context, app uuid.UUID, n *contract.SealedNIK) error {
	var enc, hmac []byte
	var key *uuid.UUID
	var last4 *string
	if n != nil {
		enc, hmac, key, last4 = n.Enc, n.HMAC, &n.KeyID, &n.Last4
	}
	_, err := db.Tx(ctx).ExecContext(ctx, `UPDATE application SET nik_enc = $2, nik_key_id = $3, nik_hmac = $4,
		nik_last4 = $5, lock_version = lock_version + 1 WHERE id = $1`, app, enc, key, hmac, last4)
	return err
}

// NIKSentElsewhere is the helping check; the unique index one_nik_per_period_idx decides.
func (Store) NIKSentElsewhere(ctx context.Context, app, period uuid.UUID, hmac []byte) (bool, error) {
	var used bool
	err := db.Tx(ctx).GetContext(ctx, &used, `SELECT EXISTS (SELECT 1 FROM application WHERE period_id = $1
		AND nik_hmac = $2 AND id <> $3 AND status NOT IN ('DRAFT','WITHDRAWN'))`, period, hmac, app)
	return used, err
}

type Consent struct {
	GuardianName   string    `db:"guardian_name" json:"guardian_name"`
	Relation       string    `db:"relation" json:"relation"`
	TextVersion    string    `db:"text_version" json:"text_version"`
	AllowsTraining bool      `db:"allows_training" json:"allows_training"`
	GivenAt        time.Time `db:"given_at" json:"given_at"`
}

func (Store) Consent(ctx context.Context, app uuid.UUID) (*Consent, error) {
	var c Consent
	err := db.Tx(ctx).GetContext(ctx, &c, `SELECT guardian_name, relation, text_version, allows_training, given_at
		FROM consent WHERE application_id = $1 AND withdrawn_at IS NULL`, app)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

func (Store) SetConsent(ctx context.Context, app uuid.UUID, c Consent) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO consent (school_id, application_id, guardian_name, relation,
		text_version, allows_training) VALUES (current_school(), $1, $2, $3, $4, $5)
		ON CONFLICT (school_id, application_id) DO UPDATE SET guardian_name = EXCLUDED.guardian_name,
		relation = EXCLUDED.relation, text_version = EXCLUDED.text_version, allows_training = EXCLUDED.allows_training,
		given_at = now(), withdrawn_at = NULL`, app, c.GuardianName, c.Relation, c.TextVersion, c.AllowsTraining)
	return err
}

func (Store) WithdrawConsent(ctx context.Context, app uuid.UUID) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `UPDATE consent SET withdrawn_at = now() WHERE application_id = $1 AND withdrawn_at IS NULL`, app)
	return err
}

func (Store) MarkSent(ctx context.Context, app uuid.UUID) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `UPDATE application SET submitted_at = now() WHERE id = $1`, app)
	return err
}

func (Store) AddSnapshot(ctx context.Context, app uuid.UUID, payload any, appVersion string) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = db.Tx(ctx).ExecContext(ctx, `INSERT INTO application_snapshot (school_id, application_id, version, payload, app_version)
		VALUES (current_school(), $1, (SELECT coalesce(max(version), 0) + 1 FROM application_snapshot WHERE application_id = $1), $2, $3)`,
		app, body, appVersion)
	return err
}

func (Store) SetStatus(ctx context.Context, app uuid.UUID, from, to string, nextRound bool) error {
	bump := 0
	if nextRound {
		bump = 1
	}
	res, err := db.Tx(ctx).ExecContext(ctx, `UPDATE application SET status = $3, round = round + $4,
		lock_version = lock_version + 1 WHERE id = $1 AND status = $2`, app, from, to, bump)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return contract.Conflict("status_changed")
	}
	return nil
}

type ConsentText struct {
	Version     string    `db:"version" json:"version"`
	Summary     string    `db:"summary" json:"summary"`
	Body        string    `db:"body" json:"body"`
	PublishedAt time.Time `db:"published_at" json:"published_at"`
}

func (Store) CurrentConsentText(ctx context.Context) (*ConsentText, error) {
	var t ConsentText
	err := db.Tx(ctx).GetContext(ctx, &t, `SELECT version, summary, body, published_at FROM consent_text
		ORDER BY published_at DESC LIMIT 1`)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &t, err
}

func (Store) AddConsentText(ctx context.Context, t ConsentText, by *uuid.UUID) error {
	_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO consent_text (school_id, version, summary, body, published_by)
		VALUES (current_school(), $1, $2, $3, $4)`, t.Version, t.Summary, t.Body, by)
	return err
}

func (Store) ConsentTextExists(ctx context.Context, version string) (bool, error) {
	var ok bool
	err := db.Tx(ctx).GetContext(ctx, &ok, `SELECT EXISTS (SELECT 1 FROM consent_text WHERE version = $1)`, version)
	return ok, err
}
