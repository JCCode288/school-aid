package identity

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
)

type Store struct{ pool *db.Pool }

func NewStore(pool *db.Pool) *Store { return &Store{pool: pool} }

func tx(ctx context.Context) *sqlx.Tx { return db.Tx(ctx) }

type School struct {
	ID       uuid.UUID `db:"id" json:"id"`
	Name     string    `db:"name" json:"name"`
	Slug     string    `db:"slug" json:"slug"`
	NPSN     string    `db:"npsn" json:"npsn"`
	TimeZone string    `db:"time_zone" json:"time_zone"`
	Phone    *string   `db:"phone" json:"phone"`
}

func (s *Store) SchoolBySlug(ctx context.Context, slug string) (School, error) {
	var sc School
	err := tx(ctx).GetContext(ctx, &sc, `SELECT id, name, slug, npsn, time_zone, phone FROM school
		WHERE slug = $1 AND is_active`, slug)
	if errors.Is(err, sql.ErrNoRows) {
		return sc, contract.NotFound()
	}
	return sc, err
}

func (s *Store) SchoolByID(ctx context.Context, id uuid.UUID) (School, error) {
	var sc School
	err := tx(ctx).GetContext(ctx, &sc, `SELECT id, name, slug, npsn, time_zone, phone FROM school WHERE id = $1`, id)
	return sc, err
}

func (s *Store) HasSchool(ctx context.Context) (bool, error) {
	var ok bool
	err := tx(ctx).GetContext(ctx, &ok, `SELECT EXISTS (SELECT 1 FROM school)`)
	return ok, err
}

func (s *Store) SetSetupCode(ctx context.Context, hash []byte, expires time.Time) error {
	_, err := tx(ctx).ExecContext(ctx, `UPDATE installation SET setup_code_hash = $1, setup_expires_at = $2`, hash, expires)
	return err
}

type Registration struct {
	Code, NPSN, Name, Slug string
	Lon, Lat               float64
	AdminLogin, AdminName  string
	AdminHash, TimeZone    string
	Phone                  *string
}

func (s *Store) Register(ctx context.Context, r Registration) (school, admin uuid.UUID, err error) {
	if err = tx(ctx).GetContext(ctx, &school, `SELECT register_school($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		r.Code, r.NPSN, r.Name, r.Slug, r.Lon, r.Lat, r.AdminLogin, r.AdminHash, r.AdminName); err != nil {
		return
	}
	if err = db.SetSchool(ctx, school); err != nil {
		return
	}
	if _, err = tx(ctx).ExecContext(ctx, `UPDATE school SET time_zone = $1, phone = $2 WHERE id = $3`,
		r.TimeZone, r.Phone, school); err != nil {
		return
	}
	err = tx(ctx).GetContext(ctx, &admin, `SELECT id FROM user_account WHERE login = $1`, r.AdminLogin)
	return
}

type LockedKey struct {
	ID        uuid.UUID `db:"id"`
	Purpose   string    `db:"purpose"`
	Version   int       `db:"version"`
	LockedKey []byte    `db:"locked_key"`
	MasterID  string    `db:"master_key_id"`
	SchoolID  uuid.UUID `db:"school_id"`
}

func (s *Store) AddKey(ctx context.Context, k LockedKey) error {
	_, err := tx(ctx).ExecContext(ctx, `INSERT INTO encryption_key (id, school_id, purpose, version, locked_key, master_key_id)
		VALUES ($1, current_school(), $2, $3, $4, $5)`, k.ID, k.Purpose, k.Version, k.LockedKey, k.MasterID)
	return err
}

func (s *Store) ActiveKey(ctx context.Context, purpose string) (LockedKey, error) {
	var k LockedKey
	err := tx(ctx).GetContext(ctx, &k, `SELECT id, school_id, purpose, version, locked_key, master_key_id
		FROM encryption_key WHERE purpose = $1 AND retired_at IS NULL`, purpose)
	return k, err
}

func (s *Store) KeyByID(ctx context.Context, id uuid.UUID) (LockedKey, error) {
	var k LockedKey
	err := tx(ctx).GetContext(ctx, &k, `SELECT id, school_id, purpose, version, locked_key, master_key_id
		FROM encryption_key WHERE id = $1`, id)
	return k, err
}

func (s *Store) AllKeys(ctx context.Context) ([]LockedKey, error) {
	var ks []LockedKey
	err := tx(ctx).SelectContext(ctx, &ks, `SELECT id, school_id, purpose, version, locked_key, master_key_id FROM encryption_key`)
	return ks, err
}

func (s *Store) Relock(ctx context.Context, id uuid.UUID, locked []byte, master string) error {
	_, err := tx(ctx).ExecContext(ctx, `UPDATE encryption_key SET locked_key = $1, master_key_id = $2 WHERE id = $3`, locked, master, id)
	return err
}

type Account struct {
	ID              uuid.UUID      `db:"id"`
	Login           string         `db:"login"`
	FullName        string         `db:"full_name"`
	PasswordHash    *string        `db:"password_hash"`
	IsActive        bool           `db:"is_active"`
	FirstCodeHash   *string        `db:"first_code_hash"`
	FirstCodeExpiry *time.Time     `db:"first_code_expires_at"`
	TOTPEnc         []byte         `db:"totp_secret_enc"`
	TOTPKeyID       *uuid.UUID     `db:"totp_key_id"`
	TOTPEnabledAt   *time.Time     `db:"totp_enabled_at"`
	TOTPLastStep    *int64         `db:"totp_last_step"`
	RecoveryHashes  pq.StringArray `db:"recovery_hashes"`
	IsStaff         bool           `db:"is_staff"`
}

const accountColumns = `a.id, a.login, a.full_name, a.password_hash, a.is_active, a.first_code_hash,
	a.first_code_expires_at, a.totp_secret_enc, a.totp_key_id, a.totp_enabled_at, a.totp_last_step,
	a.recovery_hashes, EXISTS (SELECT 1 FROM user_role ur JOIN role r ON r.school_id = ur.school_id
	AND r.code = ur.role WHERE ur.school_id = a.school_id AND ur.user_id = a.id AND r.kind = 'STAFF') AS is_staff`

func (s *Store) AccountByLogin(ctx context.Context, login string) (Account, error) {
	var a Account
	err := tx(ctx).GetContext(ctx, &a, `SELECT `+accountColumns+` FROM user_account a WHERE a.login = $1`, login)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

func (s *Store) Account(ctx context.Context, id uuid.UUID) (Account, error) {
	var a Account
	err := tx(ctx).GetContext(ctx, &a, `SELECT `+accountColumns+` FROM user_account a WHERE a.id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return a, contract.NotFound()
	}
	return a, err
}

func (s *Store) SetPassword(ctx context.Context, user uuid.UUID, hash string) error {
	_, err := tx(ctx).ExecContext(ctx, `UPDATE user_account SET password_hash = $1, first_code_hash = NULL,
		first_code_expires_at = NULL WHERE id = $2`, hash, user)
	return err
}

func (s *Store) SetFirstCode(ctx context.Context, user uuid.UUID, hash string, expires time.Time) error {
	_, err := tx(ctx).ExecContext(ctx, `UPDATE user_account SET first_code_hash = $1, first_code_expires_at = $2
		WHERE id = $3`, hash, expires, user)
	return err
}

func (s *Store) SetTOTP(ctx context.Context, user uuid.UUID, enc []byte, key uuid.UUID) error {
	_, err := tx(ctx).ExecContext(ctx, `UPDATE user_account SET totp_secret_enc = $1, totp_key_id = $2,
		totp_enabled_at = NULL, totp_last_step = NULL WHERE id = $3`, enc, key, user)
	return err
}

func (s *Store) EnableTOTP(ctx context.Context, user uuid.UUID, step int64, recovery []string) error {
	_, err := tx(ctx).ExecContext(ctx, `UPDATE user_account SET totp_enabled_at = now(), totp_last_step = $1,
		recovery_hashes = $2 WHERE id = $3`, step, pq.StringArray(recovery), user)
	return err
}

func (s *Store) UseTOTPStep(ctx context.Context, user uuid.UUID, step int64) (bool, error) {
	res, err := tx(ctx).ExecContext(ctx, `UPDATE user_account SET totp_last_step = $1
		WHERE id = $2 AND (totp_last_step IS NULL OR totp_last_step < $1)`, step, user)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (s *Store) SetRecovery(ctx context.Context, user uuid.UUID, hashes []string) error {
	_, err := tx(ctx).ExecContext(ctx, `UPDATE user_account SET recovery_hashes = $1 WHERE id = $2`, pq.StringArray(hashes), user)
	return err
}

type Session struct {
	ID             uuid.UUID  `db:"id"`
	UserID         uuid.UUID  `db:"user_id"`
	FamilyID       uuid.UUID  `db:"family_id"`
	TokenHash      []byte     `db:"token_hash"`
	SecondFactorOK bool       `db:"second_factor_ok"`
	ExpiresAt      time.Time  `db:"expires_at"`
	UsedAt         *time.Time `db:"used_at"`
	RevokedAt      *time.Time `db:"revoked_at"`
}

func (s *Store) AddSession(ctx context.Context, ss Session) error {
	_, err := tx(ctx).ExecContext(ctx, `INSERT INTO user_session (id, school_id, user_id, family_id, token_hash,
		second_factor_ok, expires_at) VALUES ($1, current_school(), $2, $3, $4, $5, $6)`,
		ss.ID, ss.UserID, ss.FamilyID, ss.TokenHash, ss.SecondFactorOK, ss.ExpiresAt)
	return err
}

func (s *Store) Session(ctx context.Context, id uuid.UUID) (Session, error) {
	var ss Session
	err := tx(ctx).GetContext(ctx, &ss, `SELECT id, user_id, family_id, token_hash, second_factor_ok, expires_at,
		used_at, revoked_at FROM user_session WHERE id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return ss, contract.Unauthorized("session_ended")
	}
	return ss, err
}

func (s *Store) MarkSessionUsed(ctx context.Context, id uuid.UUID) (bool, error) {
	res, err := tx(ctx).ExecContext(ctx, `UPDATE user_session SET used_at = now() WHERE id = $1 AND used_at IS NULL`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (s *Store) SetSecondFactorOK(ctx context.Context, id uuid.UUID) error {
	_, err := tx(ctx).ExecContext(ctx, `UPDATE user_session SET second_factor_ok = true WHERE id = $1`, id)
	return err
}

// RevokeFamily ends every renewal of one sign-in. It runs in its own transaction, because the
// request that finds a stolen token fails and rolls back.
func (s *Store) RevokeFamily(ctx context.Context, school, family uuid.UUID) error {
	return s.pool.InSchool(context.WithoutCancel(ctx), school, func(ctx context.Context) error {
		_, err := tx(ctx).ExecContext(ctx, `UPDATE user_session SET revoked_at = now()
			WHERE family_id = $1 AND revoked_at IS NULL`, family)
		return err
	})
}

func (s *Store) RevokeUserSessions(ctx context.Context, user uuid.UUID) error {
	_, err := tx(ctx).ExecContext(ctx, `UPDATE user_session SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, user)
	return err
}

type SessionCheck struct {
	Live           bool `db:"live"`
	SecondFactorOK bool `db:"second_factor_ok"`
	IsActive       bool `db:"is_active"`
	IsStaff        bool `db:"is_staff"`
}

func (s *Store) CheckSession(ctx context.Context, session, user uuid.UUID) (SessionCheck, error) {
	var c SessionCheck
	err := tx(ctx).GetContext(ctx, &c, `SELECT s.revoked_at IS NULL AND s.expires_at > now() AS live,
		s.second_factor_ok, a.is_active,
		EXISTS (SELECT 1 FROM user_role ur JOIN role r ON r.school_id = ur.school_id AND r.code = ur.role
		        WHERE ur.school_id = a.school_id AND ur.user_id = a.id AND r.kind = 'STAFF') AS is_staff
		FROM user_session s JOIN user_account a ON a.school_id = s.school_id AND a.id = s.user_id
		WHERE s.id = $1 AND s.user_id = $2`, session, user)
	if errors.Is(err, sql.ErrNoRows) {
		return c, contract.Unauthorized("session_ended")
	}
	return c, err
}

func (s *Store) Rights(ctx context.Context, user uuid.UUID) (map[string]contract.Reach, error) {
	var rows []struct {
		Permission string `db:"permission"`
		Reach      string `db:"reach"`
	}
	if err := tx(ctx).SelectContext(ctx, &rows, `SELECT permission, reach FROM user_right WHERE user_id = $1`, user); err != nil {
		return nil, err
	}
	out := map[string]contract.Reach{}
	for _, r := range rows {
		out[r.Permission] = contract.Reach(r.Reach)
	}
	return out, nil
}

// CountAttempt adds one try in its own transaction, so a failed sign-in still counts.
func (s *Store) CountAttempt(ctx context.Context, school uuid.UUID, action string, subject []byte, window time.Time) (int, error) {
	var n int
	err := s.pool.InSchool(context.WithoutCancel(ctx), school, func(ctx context.Context) error {
		return tx(ctx).GetContext(ctx, &n, `INSERT INTO attempt (school_id, action, subject_hmac, window_start)
			VALUES (current_school(), $1, $2, $3)
			ON CONFLICT (school_id, action, subject_hmac, window_start) DO UPDATE SET count = attempt.count + 1
			RETURNING count`, action, subject, window)
	})
	return n, err
}

func (s *Store) Attempts(ctx context.Context, action string, subject []byte, window time.Time) (int, error) {
	var n int
	err := tx(ctx).GetContext(ctx, &n, `SELECT coalesce(sum(count), 0) FROM attempt
		WHERE action = $1 AND subject_hmac = $2 AND window_start = $3`, action, subject, window)
	return n, err
}

type Role struct {
	Code  string `db:"code" json:"code"`
	Label string `db:"label" json:"label"`
	Kind  string `db:"kind" json:"kind"`
}

func (s *Store) Roles(ctx context.Context) ([]Role, error) {
	var rs []Role
	err := tx(ctx).SelectContext(ctx, &rs, `SELECT code, label, kind FROM role WHERE is_active ORDER BY kind, code`)
	return rs, err
}

func (s *Store) UserRoles(ctx context.Context, user uuid.UUID) ([]string, error) {
	var rs []string
	err := tx(ctx).SelectContext(ctx, &rs, `SELECT role FROM user_role WHERE user_id = $1 ORDER BY role`, user)
	return rs, err
}

type UserRow struct {
	ID           uuid.UUID      `db:"id" json:"id"`
	Login        string         `db:"login" json:"login"`
	FullName     string         `db:"full_name" json:"full_name"`
	IsActive     bool           `db:"is_active" json:"is_active"`
	Roles        pq.StringArray `db:"roles" json:"roles"`
	HasPassword  bool           `db:"has_password" json:"has_password"`
	SecondFactor bool           `db:"second_factor" json:"second_factor"`
}

func (s *Store) Users(ctx context.Context, staffOnly bool) ([]UserRow, error) {
	var us []UserRow
	err := tx(ctx).SelectContext(ctx, &us, `SELECT a.id, a.login, a.full_name, a.is_active,
		coalesce(array_agg(ur.role ORDER BY ur.role) FILTER (WHERE ur.role IS NOT NULL), '{}') AS roles,
		a.password_hash IS NOT NULL AS has_password, a.totp_enabled_at IS NOT NULL AS second_factor
		FROM user_account a LEFT JOIN user_role ur ON ur.school_id = a.school_id AND ur.user_id = a.id
		LEFT JOIN role r ON r.school_id = ur.school_id AND r.code = ur.role
		GROUP BY a.school_id, a.id
		HAVING NOT $1 OR bool_or(r.kind = 'STAFF')
		ORDER BY a.full_name`, staffOnly)
	return us, err
}

func (s *Store) AddUser(ctx context.Context, id uuid.UUID, login, name string) error {
	_, err := tx(ctx).ExecContext(ctx, `INSERT INTO user_account (id, school_id, login, full_name)
		VALUES ($1, current_school(), $2, $3)`, id, login, name)
	return err
}

func (s *Store) UpdateUser(ctx context.Context, id uuid.UUID, name *string, active *bool) error {
	_, err := tx(ctx).ExecContext(ctx, `UPDATE user_account SET full_name = coalesce($1, full_name),
		is_active = coalesce($2, is_active) WHERE id = $3`, name, active, id)
	return err
}

func (s *Store) SetRoles(ctx context.Context, user uuid.UUID, roles []string) error {
	if _, err := tx(ctx).ExecContext(ctx, `DELETE FROM user_role WHERE user_id = $1 AND role <> ALL($2)`,
		user, pq.StringArray(roles)); err != nil {
		return err
	}
	for _, r := range roles {
		if _, err := tx(ctx).ExecContext(ctx, `INSERT INTO user_role (school_id, user_id, role)
			VALUES (current_school(), $1, $2) ON CONFLICT DO NOTHING`, user, r); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) OtherActiveAssessors(ctx context.Context, user uuid.UUID) (int, error) {
	var n int
	err := tx(ctx).GetContext(ctx, &n, `SELECT count(DISTINCT a.id) FROM user_account a
		JOIN user_role ur ON ur.school_id = a.school_id AND ur.user_id = a.id
		JOIN role_permission p ON p.school_id = ur.school_id AND p.role = ur.role AND p.permission = 'ACCESS_MANAGE'
		WHERE a.is_active AND a.id <> $1`, user)
	return n, err
}

type Student struct {
	ID        uuid.UUID  `db:"id" json:"id"`
	UserID    *uuid.UUID `db:"user_id" json:"user_id"`
	StudentNo string     `db:"student_no" json:"student_no"`
	FullName  string     `db:"full_name" json:"full_name"`
	BirthDate time.Time  `db:"birth_date" json:"birth_date"`
	ClassName string     `db:"class_name" json:"class_name"`
	NIKLast4  *string    `db:"nik_last4" json:"nik_last4"`
	HasLogin  bool       `db:"has_login" json:"has_login"`
}

func (s *Store) Students(ctx context.Context) ([]Student, error) {
	var ss []Student
	err := tx(ctx).SelectContext(ctx, &ss, `SELECT t.id, t.user_id, t.student_no, t.full_name, t.birth_date,
		t.class_name, t.nik_last4, coalesce(a.password_hash IS NOT NULL, false) AS has_login
		FROM student t LEFT JOIN user_account a ON a.school_id = t.school_id AND a.id = t.user_id
		ORDER BY t.class_name, t.full_name`)
	return ss, err
}

func (s *Store) StudentByUser(ctx context.Context, user uuid.UUID) (Student, error) {
	var st Student
	err := tx(ctx).GetContext(ctx, &st, `SELECT id, user_id, student_no, full_name, birth_date, class_name,
		nik_last4, true AS has_login FROM student WHERE user_id = $1`, user)
	if errors.Is(err, sql.ErrNoRows) {
		return st, contract.NotFound()
	}
	return st, err
}

func (s *Store) StudentIDByNo(ctx context.Context, no string) (uuid.UUID, *uuid.UUID, error) {
	var row struct {
		ID     uuid.UUID  `db:"id"`
		UserID *uuid.UUID `db:"user_id"`
	}
	err := tx(ctx).GetContext(ctx, &row, `SELECT id, user_id FROM student WHERE student_no = $1`, no)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, nil, nil
	}
	return row.ID, row.UserID, err
}

func (s *Store) UpsertStudent(ctx context.Context, id uuid.UUID, r StudentRow, born time.Time, nik *contract.SealedNIK, user uuid.UUID) error {
	var enc, hmac []byte
	var key *uuid.UUID
	var last4 *string
	if nik != nil {
		enc, hmac, key, last4 = nik.Enc, nik.HMAC, &nik.KeyID, &nik.Last4
	}
	_, err := tx(ctx).ExecContext(ctx, `INSERT INTO student (id, school_id, user_id, student_no, full_name,
		birth_date, class_name, nik_enc, nik_key_id, nik_hmac, nik_last4)
		VALUES ($1, current_school(), $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (school_id, student_no) DO UPDATE SET full_name = EXCLUDED.full_name,
		  birth_date = EXCLUDED.birth_date, class_name = EXCLUDED.class_name,
		  nik_enc = coalesce(EXCLUDED.nik_enc, student.nik_enc), nik_key_id = coalesce(EXCLUDED.nik_key_id, student.nik_key_id),
		  nik_hmac = coalesce(EXCLUDED.nik_hmac, student.nik_hmac), nik_last4 = coalesce(EXCLUDED.nik_last4, student.nik_last4)`,
		id, user, r.StudentNo, r.FullName, born, r.ClassName, enc, key, hmac, last4)
	return err
}

func (s *Store) StudentNIKHash(ctx context.Context, student uuid.UUID) ([]byte, error) {
	var h []byte
	err := tx(ctx).GetContext(ctx, &h, `SELECT nik_hmac FROM student WHERE id = $1`, student)
	return h, err
}

func (s *Store) PurgeAttempts(ctx context.Context, before time.Time) (int64, error) {
	res, err := tx(ctx).ExecContext(ctx, `DELETE FROM attempt WHERE window_start < $1`, before)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
