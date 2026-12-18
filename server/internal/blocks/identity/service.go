package identity

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/crypto"
	"schoolaid/internal/platform/db"
	"schoolaid/internal/platform/web"
)

type Service struct {
	store      *Store
	master     *crypto.Master
	tokens     *web.Tokens
	bus        contract.Bus
	now        contract.Clock
	skip2FA    bool
	attemptKey []byte
	keys       sync.Map // key id -> raw key
}

func NewService(store *Store, master *crypto.Master, tokens *web.Tokens, bus contract.Bus, now contract.Clock, skip2FA bool) *Service {
	return &Service{store: store, master: master, tokens: tokens, bus: bus, now: now, skip2FA: skip2FA,
		attemptKey: master.Derive("attempt-subject")}
}

// ---------- first setup ----------

// PrepareSetup prints a one-time code on the server console when the server has no school yet.
func (s *Service) PrepareSetup(ctx context.Context) (string, error) {
	has, err := s.store.HasSchool(ctx)
	if err != nil || has {
		return "", err
	}
	code := FirstCode(crypto.Random(8)) + FirstCode(crypto.Random(8))
	if err := s.store.SetSetupCode(ctx, crypto.SHA256([]byte(code)), s.now().Add(24*time.Hour)); err != nil {
		return "", err
	}
	return code, nil
}

func (s *Service) SetupNeeded(ctx context.Context) (bool, error) {
	has, err := s.store.HasSchool(ctx)
	return !has, err
}

type SetupInput struct {
	Code          string  `json:"code"`
	NPSN          string  `json:"npsn"`
	Name          string  `json:"name"`
	Slug          string  `json:"slug"`
	Lon           float64 `json:"lon"`
	Lat           float64 `json:"lat"`
	TimeZone      string  `json:"time_zone"`
	Phone         *string `json:"phone"`
	AdminLogin    string  `json:"admin_login"`
	AdminName     string  `json:"admin_name"`
	AdminPassword string  `json:"admin_password"`
}

func (s *Service) RegisterSchool(ctx context.Context, in SetupInput) (uuid.UUID, error) {
	if err := CheckPassword(in.AdminPassword); err != nil {
		return uuid.Nil, err
	}
	school, admin, err := s.store.Register(ctx, Registration{
		Code: strings.TrimSpace(in.Code), NPSN: in.NPSN, Name: strings.TrimSpace(in.Name), Slug: in.Slug,
		Lon: in.Lon, Lat: in.Lat, AdminLogin: NormalizeLogin(in.AdminLogin), AdminName: strings.TrimSpace(in.AdminName),
		AdminHash: crypto.HashPassword(in.AdminPassword), TimeZone: in.TimeZone, Phone: in.Phone,
	})
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.createKeys(ctx, school); err != nil {
		return uuid.Nil, err
	}
	return school, s.bus.Publish(ctx, contract.SchoolRegistered{SchoolID: school, AdminID: admin})
}

func (s *Service) createKeys(ctx context.Context, school uuid.UUID) error {
	for _, p := range KeyPurposes {
		raw := crypto.Random(32)
		locked, err := s.master.Lock(raw, keyAAD(school, p, 1))
		if err != nil {
			return err
		}
		if err := s.store.AddKey(ctx, LockedKey{ID: uuid.New(), Purpose: p, Version: 1, LockedKey: locked, MasterID: s.master.ID}); err != nil {
			return err
		}
	}
	return nil
}

func keyAAD(school uuid.UUID, purpose string, version int) string {
	return fmt.Sprintf("encryption_key|%s|%s|%d", school, purpose, version)
}

// CheckMaster refuses to start with a master key that does not open the stored keys.
func (s *Service) CheckMaster(ctx context.Context) error {
	keys, err := s.store.AllKeys(ctx)
	if err != nil {
		return err
	}
	for _, k := range keys {
		if _, err := s.master.Unlock(k.LockedKey, keyAAD(k.SchoolID, k.Purpose, k.Version)); err != nil {
			return fmt.Errorf("the master key does not open the keys of this database")
		}
	}
	return nil
}

// RelockKeys locks every key again with a new master key. No NIK has to change.
func (s *Service) RelockKeys(ctx context.Context, next *crypto.Master) (int, error) {
	keys, err := s.store.AllKeys(ctx)
	if err != nil {
		return 0, err
	}
	for _, k := range keys {
		aad := keyAAD(k.SchoolID, k.Purpose, k.Version)
		raw, err := s.master.Unlock(k.LockedKey, aad)
		if err != nil {
			return 0, err
		}
		locked, err := next.Lock(raw, aad)
		if err != nil {
			return 0, err
		}
		if err := s.store.Relock(ctx, k.ID, locked, next.ID); err != nil {
			return 0, err
		}
	}
	return len(keys), nil
}

// ---------- keys, NIK and family card ----------

func (s *Service) key(ctx context.Context, purpose string) (uuid.UUID, []byte, error) {
	k, err := s.store.ActiveKey(ctx, purpose)
	if err != nil {
		return uuid.Nil, nil, fmt.Errorf("active key %s: %w", purpose, err)
	}
	raw, err := s.unlock(k)
	return k.ID, raw, err
}

func (s *Service) unlock(k LockedKey) ([]byte, error) {
	if raw, ok := s.keys.Load(k.ID); ok {
		return raw.([]byte), nil
	}
	raw, err := s.master.Unlock(k.LockedKey, keyAAD(k.SchoolID, k.Purpose, k.Version))
	if err != nil {
		return nil, err
	}
	s.keys.Store(k.ID, raw)
	return raw, nil
}

func nikAAD(_ context.Context, p contract.NIKPlace) string {
	return fmt.Sprintf("%s|%s|%s", p.Table, p.Row, p.Column)
}

// SealNIK is the only way a NIK is stored: encrypted for its school, table, row and column.
func (s *Service) SealNIK(ctx context.Context, nik string, place contract.NIKPlace) (contract.SealedNIK, error) {
	clean, err := CleanNIK(nik)
	if err != nil {
		return contract.SealedNIK{}, err
	}
	keyID, raw, err := s.key(ctx, PurposeNIK)
	if err != nil {
		return contract.SealedNIK{}, err
	}
	school, err := s.currentSchool(ctx)
	if err != nil {
		return contract.SealedNIK{}, err
	}
	enc, err := crypto.Seal(raw, []byte(clean), school.String()+"|"+nikAAD(ctx, place))
	if err != nil {
		return contract.SealedNIK{}, err
	}
	hash, err := s.HashNIK(ctx, clean)
	if err != nil {
		return contract.SealedNIK{}, err
	}
	return contract.SealedNIK{Enc: enc, KeyID: keyID, HMAC: hash, Last4: Last4(clean)}, nil
}

// OpenNIK reads a NIK back. The caller writes the VIEW row with its reason.
func (s *Service) OpenNIK(ctx context.Context, enc []byte, keyID uuid.UUID, place contract.NIKPlace) (string, error) {
	k, err := s.store.KeyByID(ctx, keyID)
	if err != nil {
		return "", err
	}
	raw, err := s.unlock(k)
	if err != nil {
		return "", err
	}
	plain, err := crypto.Open(raw, enc, k.SchoolID.String()+"|"+nikAAD(ctx, place))
	if err != nil {
		return "", contract.Conflict("nik_does_not_open")
	}
	return string(plain), nil
}

func (s *Service) HashNIK(ctx context.Context, nik string) ([]byte, error) {
	clean, err := CleanNIK(nik)
	if err != nil {
		return nil, err
	}
	_, raw, err := s.key(ctx, PurposeNIKHash)
	if err != nil {
		return nil, err
	}
	return crypto.HMAC(raw, clean), nil
}

func (s *Service) HashKK(ctx context.Context, kk string) ([]byte, error) {
	clean, err := CleanKK(kk)
	if err != nil {
		return nil, err
	}
	_, raw, err := s.key(ctx, PurposeKKHash)
	if err != nil {
		return nil, err
	}
	return crypto.HMAC(raw, clean), nil
}

func (s *Service) currentSchool(ctx context.Context) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.Tx(ctx).GetContext(ctx, &id, `SELECT current_school()`)
	return id, err
}

// ---------- sign-in ----------

type SignedIn struct {
	AccessToken  string    `json:"access_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	SecondFactor string    `json:"second_factor"`
	Refresh      string    `json:"-"`
	RefreshUntil time.Time `json:"-"`
}

const (
	signInLimitPerLogin = 5
	signInLimitPerIP    = 30
	codeLimit           = 5
	secondFactorLimit   = 5
)

func (s *Service) window() time.Time { return s.now().Truncate(15 * time.Minute) }

func (s *Service) subject(parts ...string) []byte {
	return crypto.HMAC(s.attemptKey, strings.Join(parts, "|"))
}

func (s *Service) tooMany(ctx context.Context, action string, limit int, subject []byte) error {
	n, err := s.store.Attempts(ctx, action, subject, s.window())
	if err != nil {
		return err
	}
	if n >= limit {
		return contract.TooMany("too_many_tries")
	}
	return nil
}

// Limit counts one try of an action for a subject and refuses once the limit for this window is reached.
func (s *Service) Limit(ctx context.Context, action, key string, limit int) error {
	actor, _ := contract.ActorFrom(ctx)
	subject := s.subject(strings.ToLower(action), key)
	if err := s.tooMany(ctx, action, limit, subject); err != nil {
		return err
	}
	_, err := s.store.CountAttempt(ctx, actor.SchoolID, action, subject, s.window())
	return err
}

func (s *Service) enterSchool(ctx context.Context, slug string) (School, error) {
	school, err := s.store.SchoolBySlug(ctx, strings.TrimSpace(slug))
	if err != nil {
		return school, contract.Unauthorized("sign_in_failed")
	}
	return school, db.SetSchool(ctx, school.ID)
}

func (s *Service) SignIn(ctx context.Context, slug, login, password, ip string) (SignedIn, error) {
	school, err := s.enterSchool(ctx, slug)
	if err != nil {
		return SignedIn{}, err
	}
	login = NormalizeLogin(login)
	byLogin, byIP := s.subject("login", login), s.subject("ip", ip)
	if err := s.tooMany(ctx, "SIGN_IN", signInLimitPerLogin, byLogin); err != nil {
		return SignedIn{}, err
	}
	if err := s.tooMany(ctx, "SIGN_IN", signInLimitPerIP, byIP); err != nil {
		return SignedIn{}, err
	}
	acc, err := s.store.AccountByLogin(ctx, login)
	ok := err == nil && acc.IsActive && acc.PasswordHash != nil && crypto.VerifyPassword(*acc.PasswordHash, password)
	if err != nil || acc.PasswordHash == nil {
		crypto.DummyVerify()
	}
	if !ok {
		s.store.CountAttempt(ctx, school.ID, "SIGN_IN", byLogin, s.window())
		s.store.CountAttempt(ctx, school.ID, "SIGN_IN", byIP, s.window())
		if err == nil && acc.PasswordHash == nil && acc.IsActive {
			return SignedIn{}, contract.Unauthorized("first_sign_in_needed")
		}
		return SignedIn{}, contract.Unauthorized("sign_in_failed")
	}
	return s.startSession(ctx, school.ID, acc, uuid.New(), false)
}

func (s *Service) secondFactorState(acc Account, ok bool) string {
	switch {
	case !acc.IsStaff || s.skip2FA:
		return SecondFactorNone
	case ok:
		return SecondFactorOK
	case acc.TOTPEnabledAt == nil:
		return SecondFactorSetup
	default:
		return SecondFactorRequired
	}
}

func (s *Service) startSession(ctx context.Context, school uuid.UUID, acc Account, family uuid.UUID, secondOK bool) (SignedIn, error) {
	now := s.now()
	secret := crypto.RandomToken()
	sess := Session{ID: uuid.New(), UserID: acc.ID, FamilyID: family, TokenHash: crypto.SHA256([]byte(secret)),
		SecondFactorOK: secondOK || !acc.IsStaff || s.skip2FA, ExpiresAt: now.Add(SessionLength(acc.IsStaff))}
	if err := s.store.AddSession(ctx, sess); err != nil {
		return SignedIn{}, err
	}
	token, exp, err := s.tokens.Issue(acc.ID, school, sess.ID, now)
	if err != nil {
		return SignedIn{}, err
	}
	return SignedIn{AccessToken: token, ExpiresAt: exp, SecondFactor: s.secondFactorState(acc, sess.SecondFactorOK),
		Refresh: fmt.Sprintf("%s.%s.%s", school, sess.ID, secret), RefreshUntil: sess.ExpiresAt}, nil
}

// Refresh swaps a renewal token for a new one. Using an old one again ends the whole sign-in.
func (s *Service) Refresh(ctx context.Context, cookie string) (SignedIn, error) {
	parts := strings.SplitN(cookie, ".", 3)
	if len(parts) != 3 {
		return SignedIn{}, contract.Unauthorized("session_ended")
	}
	school, err1 := uuid.Parse(parts[0])
	id, err2 := uuid.Parse(parts[1])
	if err1 != nil || err2 != nil {
		return SignedIn{}, contract.Unauthorized("session_ended")
	}
	if err := db.SetSchool(ctx, school); err != nil {
		return SignedIn{}, err
	}
	sess, err := s.store.Session(ctx, id)
	if err != nil {
		return SignedIn{}, err
	}
	if subtle.ConstantTimeCompare(sess.TokenHash, crypto.SHA256([]byte(parts[2]))) != 1 {
		return SignedIn{}, contract.Unauthorized("session_ended")
	}
	if sess.RevokedAt != nil || sess.ExpiresAt.Before(s.now()) {
		return SignedIn{}, contract.Unauthorized("session_ended")
	}
	fresh, err := s.store.MarkSessionUsed(ctx, id)
	if err != nil {
		return SignedIn{}, err
	}
	if !fresh || sess.UsedAt != nil {
		slog.Warn("renewal token used twice; sign-in ended", "school", school.String())
		s.store.RevokeFamily(ctx, school, sess.FamilyID)
		return SignedIn{}, contract.Unauthorized("session_ended")
	}
	acc, err := s.store.Account(ctx, sess.UserID)
	if err != nil || !acc.IsActive {
		return SignedIn{}, contract.Unauthorized("session_ended")
	}
	return s.startSession(ctx, school, acc, sess.FamilyID, sess.SecondFactorOK)
}

func (s *Service) SignOut(ctx context.Context, cookie string) error {
	parts := strings.SplitN(cookie, ".", 3)
	if len(parts) != 3 {
		return nil
	}
	school, err1 := uuid.Parse(parts[0])
	id, err2 := uuid.Parse(parts[1])
	if err1 != nil || err2 != nil {
		return nil
	}
	if err := db.SetSchool(ctx, school); err != nil {
		return err
	}
	sess, err := s.store.Session(ctx, id)
	if err != nil || subtle.ConstantTimeCompare(sess.TokenHash, crypto.SHA256([]byte(parts[2]))) != 1 {
		return nil
	}
	return s.store.RevokeFamily(ctx, school, sess.FamilyID)
}

// FirstSignIn sets the first password with the code an assessor gave at the school.
func (s *Service) FirstSignIn(ctx context.Context, slug, login, code, password, ip string) (SignedIn, error) {
	school, err := s.enterSchool(ctx, slug)
	if err != nil {
		return SignedIn{}, err
	}
	login = NormalizeLogin(login)
	subject := s.subject("code", login)
	if err := s.tooMany(ctx, "FIRST_CODE", codeLimit, subject); err != nil {
		return SignedIn{}, err
	}
	if err := CheckPassword(password); err != nil {
		return SignedIn{}, err
	}
	acc, err := s.store.AccountByLogin(ctx, login)
	ok := err == nil && acc.IsActive && acc.FirstCodeHash != nil && acc.FirstCodeExpiry.After(s.now()) &&
		crypto.VerifyPassword(*acc.FirstCodeHash, NormalizeCode(code))
	if !ok {
		s.store.CountAttempt(ctx, school.ID, "FIRST_CODE", subject, s.window())
		return SignedIn{}, contract.Unauthorized("first_code_wrong")
	}
	if err := s.store.SetPassword(ctx, acc.ID, crypto.HashPassword(password)); err != nil {
		return SignedIn{}, err
	}
	return s.startSession(ctx, school.ID, acc, uuid.New(), false)
}

func (s *Service) ChangePassword(ctx context.Context, actor contract.Actor, current, next string) error {
	acc, err := s.store.Account(ctx, actor.UserID)
	if err != nil {
		return err
	}
	if acc.PasswordHash == nil || !crypto.VerifyPassword(*acc.PasswordHash, current) {
		return contract.Invalid("password_wrong", "current_password")
	}
	if err := CheckPassword(next); err != nil {
		return err
	}
	return s.store.SetPassword(ctx, actor.UserID, crypto.HashPassword(next))
}

// Authenticate is called on every request: the session must be live and the account active.
func (s *Service) Authenticate(ctx context.Context, c web.Claims) (contract.Actor, error) {
	check, err := s.store.CheckSession(ctx, c.SessionID, c.UserID)
	if err != nil {
		return contract.Actor{}, err
	}
	if !check.Live || !check.IsActive {
		return contract.Actor{}, contract.Unauthorized("session_ended")
	}
	actor := contract.Actor{UserID: c.UserID, SchoolID: c.SchoolID, SessionID: c.SessionID, IsStaff: check.IsStaff}
	if check.IsStaff && !check.SecondFactorOK && !s.skip2FA {
		return actor, nil // only routes for setting up or giving the second factor
	}
	actor.Rights, err = s.store.Rights(ctx, c.UserID)
	return actor, err
}

// ---------- second factor ----------

var totpOpts = totp.ValidateOpts{Period: 30, Skew: 0, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}

func (s *Service) StartSecondFactor(ctx context.Context, actor contract.Actor) (string, error) {
	acc, err := s.store.Account(ctx, actor.UserID)
	if err != nil {
		return "", err
	}
	if !acc.IsStaff {
		return "", contract.Forbidden("right_missing")
	}
	if acc.TOTPEnabledAt != nil {
		return "", contract.Conflict("second_factor_already_set")
	}
	school, err := s.store.SchoolByID(ctx, actor.SchoolID)
	if err != nil {
		return "", err
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Bantuan Siswa " + school.Name, AccountName: acc.Login})
	if err != nil {
		return "", err
	}
	keyID, raw, err := s.key(ctx, PurposeSecondKey)
	if err != nil {
		return "", err
	}
	enc, err := crypto.Seal(raw, []byte(key.Secret()), fmt.Sprintf("%s|user_account|%s|totp", actor.SchoolID, acc.ID))
	if err != nil {
		return "", err
	}
	return key.URL(), s.store.SetTOTP(ctx, acc.ID, enc, keyID)
}

func (s *Service) totpSecret(ctx context.Context, acc Account) (string, error) {
	k, err := s.store.KeyByID(ctx, *acc.TOTPKeyID)
	if err != nil {
		return "", err
	}
	raw, err := s.unlock(k)
	if err != nil {
		return "", err
	}
	secret, err := crypto.Open(raw, acc.TOTPEnc, fmt.Sprintf("%s|user_account|%s|totp", k.SchoolID, acc.ID))
	return string(secret), err
}

// matchStep finds which 30-second step a code belongs to, one step either side for clock drift.
func (s *Service) matchStep(secret, code string) (int64, bool) {
	now := s.now()
	for _, d := range []time.Duration{0, -30 * time.Second, 30 * time.Second} {
		t := now.Add(d)
		want, err := totp.GenerateCodeCustom(secret, t, totpOpts)
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(strings.TrimSpace(code))) == 1 {
			return t.Unix() / 30, true
		}
	}
	return 0, false
}

func (s *Service) ConfirmSecondFactor(ctx context.Context, actor contract.Actor, code string) ([]string, error) {
	acc, err := s.store.Account(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	if acc.TOTPEnc == nil || acc.TOTPEnabledAt != nil {
		return nil, contract.Conflict("second_factor_not_started")
	}
	secret, err := s.totpSecret(ctx, acc)
	if err != nil {
		return nil, err
	}
	step, ok := s.matchStep(secret, code)
	if !ok {
		return nil, contract.Invalid("second_factor_wrong", "code")
	}
	codes, hashes := recoveryCodes()
	if err := s.store.EnableTOTP(ctx, acc.ID, step, hashes); err != nil {
		return nil, err
	}
	return codes, s.store.SetSecondFactorOK(ctx, actor.SessionID)
}

func recoveryCodes() (codes, hashes []string) {
	for range 10 {
		c := FirstCode(crypto.Random(8))
		codes = append(codes, c[:4]+"-"+c[4:])
		hashes = append(hashes, crypto.HashPassword(c))
	}
	return
}

func (s *Service) GiveSecondFactor(ctx context.Context, actor contract.Actor, code string) error {
	subject := s.subject("2fa", actor.UserID.String())
	if err := s.tooMany(ctx, "SECOND_FACTOR", secondFactorLimit, subject); err != nil {
		return err
	}
	acc, err := s.store.Account(ctx, actor.UserID)
	if err != nil {
		return err
	}
	if acc.TOTPEnabledAt == nil {
		return contract.Conflict("second_factor_not_started")
	}
	if s.useRecovery(ctx, acc, code) {
		return s.store.SetSecondFactorOK(ctx, actor.SessionID)
	}
	secret, err := s.totpSecret(ctx, acc)
	if err != nil {
		return err
	}
	step, ok := s.matchStep(secret, code)
	if ok {
		ok, err = s.store.UseTOTPStep(ctx, acc.ID, step)
		if err != nil {
			return err
		}
	}
	if !ok {
		s.store.CountAttempt(ctx, actor.SchoolID, "SECOND_FACTOR", subject, s.window())
		return contract.Invalid("second_factor_wrong", "code")
	}
	return s.store.SetSecondFactorOK(ctx, actor.SessionID)
}

func (s *Service) useRecovery(ctx context.Context, acc Account, code string) bool {
	clean := NormalizeCode(strings.ReplaceAll(code, "-", ""))
	if len(clean) != 8 {
		return false
	}
	for i, h := range acc.RecoveryHashes {
		if crypto.VerifyPassword(h, clean) {
			rest := append(append([]string{}, acc.RecoveryHashes[:i]...), acc.RecoveryHashes[i+1:]...)
			return s.store.SetRecovery(ctx, acc.ID, rest) == nil
		}
	}
	return false
}

// ---------- who am I ----------

type Me struct {
	User struct {
		ID       uuid.UUID `json:"id"`
		Login    string    `json:"login"`
		FullName string    `json:"full_name"`
	} `json:"user"`
	School       School            `json:"school"`
	Roles        []string          `json:"roles"`
	Rights       map[string]string `json:"rights"`
	IsStaff      bool              `json:"is_staff"`
	SecondFactor string            `json:"second_factor"`
	Student      *Student          `json:"student"`
}

func (s *Service) Me(ctx context.Context, actor contract.Actor) (Me, error) {
	var me Me
	acc, err := s.store.Account(ctx, actor.UserID)
	if err != nil {
		return me, err
	}
	me.User.ID, me.User.Login, me.User.FullName = acc.ID, acc.Login, acc.FullName
	if me.School, err = s.store.SchoolByID(ctx, actor.SchoolID); err != nil {
		return me, err
	}
	if me.Roles, err = s.store.UserRoles(ctx, acc.ID); err != nil {
		return me, err
	}
	me.Rights = map[string]string{}
	for k, v := range actor.Rights {
		me.Rights[k] = string(v)
	}
	me.IsStaff = acc.IsStaff
	sess, err := s.store.Session(ctx, actor.SessionID)
	if err != nil {
		return me, err
	}
	me.SecondFactor = s.secondFactorState(acc, sess.SecondFactorOK)
	if !acc.IsStaff {
		if st, err := s.store.StudentByUser(ctx, acc.ID); err == nil {
			me.Student = &st
		}
	}
	return me, nil
}

func (s *Service) School(ctx context.Context, slug string) (School, error) {
	return s.store.SchoolBySlug(ctx, slug)
}

// ---------- people and roles ----------

func (s *Service) Roles(ctx context.Context) ([]Role, error) { return s.store.Roles(ctx) }

func (s *Service) Users(ctx context.Context, staffOnly bool) ([]UserRow, error) {
	return s.store.Users(ctx, staffOnly)
}

type NewUser struct {
	Login    string `json:"login"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
}

type IssuedCode struct {
	UserID    uuid.UUID `json:"user_id"`
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

// AddUser creates a staff member; they set their password with the code shown once.
func (s *Service) AddUser(ctx context.Context, actor contract.Actor, in NewUser) (IssuedCode, error) {
	login := NormalizeLogin(in.Login)
	if login == "" || strings.TrimSpace(in.FullName) == "" {
		return IssuedCode{}, contract.Invalid("required", "login")
	}
	id := uuid.New()
	if err := s.store.AddUser(ctx, id, login, strings.TrimSpace(in.FullName)); err != nil {
		return IssuedCode{}, err
	}
	if err := s.store.SetRoles(ctx, id, []string{in.Role}); err != nil {
		return IssuedCode{}, err
	}
	if err := s.note(ctx, actor, "USER", "user.add", map[string]any{"user": id, "role": in.Role}); err != nil {
		return IssuedCode{}, err
	}
	return s.IssueFirstCode(ctx, actor, id)
}

func (s *Service) IssueFirstCode(ctx context.Context, actor contract.Actor, user uuid.UUID) (IssuedCode, error) {
	if _, err := s.store.Account(ctx, user); err != nil {
		return IssuedCode{}, err
	}
	code := FirstCode(crypto.Random(8))
	exp := s.now().Add(FirstCodeLength())
	if err := s.store.SetFirstCode(ctx, user, crypto.HashPassword(code), exp); err != nil {
		return IssuedCode{}, err
	}
	return IssuedCode{UserID: user, Code: code[:4] + " " + code[4:], ExpiresAt: exp},
		s.note(ctx, actor, "USER", "user.first_code", map[string]any{"user": user})
}

type UserChange struct {
	FullName *string `json:"full_name"`
	IsActive *bool   `json:"is_active"`
}

func (s *Service) UpdateUser(ctx context.Context, actor contract.Actor, user uuid.UUID, in UserChange) error {
	if _, err := s.store.Account(ctx, user); err != nil {
		return err
	}
	if in.IsActive != nil && !*in.IsActive {
		if err := s.keepOneManager(ctx, user); err != nil {
			return err
		}
		if err := s.store.RevokeUserSessions(ctx, user); err != nil {
			return err
		}
	}
	if err := s.store.UpdateUser(ctx, user, in.FullName, in.IsActive); err != nil {
		return err
	}
	return s.note(ctx, actor, "USER", "user.change", map[string]any{"user": user, "is_active": in.IsActive})
}

func (s *Service) keepOneManager(ctx context.Context, user uuid.UUID) error {
	n, err := s.store.OtherActiveAssessors(ctx, user)
	if err != nil {
		return err
	}
	if n == 0 {
		return contract.Conflict("last_assessor")
	}
	return nil
}

func (s *Service) SetRoles(ctx context.Context, actor contract.Actor, user uuid.UUID, roles []string) error {
	if _, err := s.store.Account(ctx, user); err != nil {
		return err
	}
	if len(roles) == 0 {
		return contract.Invalid("role_required", "roles")
	}
	before, err := s.store.UserRoles(ctx, user)
	if err != nil {
		return err
	}
	if err := s.store.SetRoles(ctx, user, roles); err != nil {
		return err
	}
	if rights, err := s.store.Rights(ctx, user); err == nil && rights["ACCESS_MANAGE"] == contract.ReachNone {
		if err := s.keepOneManager(ctx, user); err != nil {
			return err
		}
	}
	return s.note(ctx, actor, "ROLE", "user.roles", map[string]any{"user": user, "before": before, "after": roles})
}

func (s *Service) note(ctx context.Context, actor contract.Actor, action, subject string, detail map[string]any) error {
	return s.bus.Publish(ctx, contract.SchoolNoted{ActorID: actor.UserID, Action: action, Subject: subject, Detail: detail})
}

// ---------- students ----------

func (s *Service) Students(ctx context.Context) ([]Student, error) { return s.store.Students(ctx) }

type ImportResult struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
}

// ImportStudents loads the whole list or nothing. Each student gets an account with the Applicant role.
func (s *Service) ImportStudents(ctx context.Context, actor contract.Actor, rows []StudentRow) (ImportResult, error) {
	var res ImportResult
	if len(rows) == 0 {
		return res, contract.Invalid("list_empty", "rows")
	}
	if problems := CheckStudents(rows, s.now()); len(problems) > 0 {
		return res, &contract.Problem{Status: 422, Code: "rows_invalid", Details: problems}
	}
	for i, r := range rows {
		r.StudentNo, r.FullName, r.ClassName = strings.TrimSpace(r.StudentNo), strings.TrimSpace(r.FullName), strings.TrimSpace(r.ClassName)
		born, _ := time.Parse("2006-01-02", r.BirthDate)
		studentID, userID, err := s.store.StudentIDByNo(ctx, r.StudentNo)
		if err != nil {
			return res, err
		}
		if studentID == uuid.Nil {
			studentID, res.Added = uuid.New(), res.Added+1
		} else {
			res.Updated++
		}
		if userID == nil {
			u := uuid.New()
			if err := s.store.AddUser(ctx, u, NormalizeLogin(r.StudentNo), r.FullName); err != nil {
				return res, rowProblem(i, "student_no", err)
			}
			if err := s.store.SetRoles(ctx, u, []string{"APPLICANT"}); err != nil {
				return res, err
			}
			userID = &u
		}
		var sealed *contract.SealedNIK
		if r.NIK != nil && strings.TrimSpace(*r.NIK) != "" {
			n, err := s.SealNIK(ctx, *r.NIK, contract.NIKPlace{Table: "student", Row: studentID, Column: "nik_enc"})
			if err != nil {
				return res, err
			}
			sealed = &n
		}
		if err := s.store.UpsertStudent(ctx, studentID, r, born, sealed, *userID); err != nil {
			return res, rowProblem(i, "nik", db.Problem(err))
		}
	}
	return res, s.note(ctx, actor, "UPLOAD", "students.import", map[string]any{"added": res.Added, "updated": res.Updated})
}

func rowProblem(i int, field string, err error) error {
	if p, ok := err.(*contract.Problem); ok {
		return &contract.Problem{Status: 422, Code: "rows_invalid", Details: []contract.RowProblem{{Row: i + 1, Field: field, Code: p.Code}}}
	}
	return err
}

// StudentOf gives the student record of an applicant's account.
func (s *Service) StudentOf(ctx context.Context, user uuid.UUID) (Student, error) {
	return s.store.StudentByUser(ctx, user)
}

func (s *Service) StudentNIKHash(ctx context.Context, student uuid.UUID) ([]byte, error) {
	return s.store.StudentNIKHash(ctx, student)
}

func (s *Service) SchoolInfo(ctx context.Context, id uuid.UUID) (School, error) {
	return s.store.SchoolByID(ctx, id)
}

// RightsOf reads a person's rights, for commands that act as a named staff member.
func (s *Service) RightsOf(ctx context.Context, user uuid.UUID) (map[string]contract.Reach, error) {
	return s.store.Rights(ctx, user)
}

// SetPassword sets a password directly; only the development seed uses it.
func (s *Service) SetPassword(ctx context.Context, user uuid.UUID, password string) error {
	return s.store.SetPassword(ctx, user, crypto.HashPassword(password))
}
