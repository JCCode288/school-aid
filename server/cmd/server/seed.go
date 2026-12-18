package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/disintegration/imaging"
	"github.com/google/uuid"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"schoolaid/internal/blocks/evidence"
	"schoolaid/internal/blocks/identity"
	"schoolaid/internal/blocks/location"
	"schoolaid/internal/caseflow"
	"schoolaid/internal/contract"
	"schoolaid/internal/platform/config"
	"schoolaid/internal/platform/db"
	"schoolaid/internal/steps/decision"
	"schoolaid/internal/steps/intake"
	"schoolaid/internal/steps/review"
	"schoolaid/internal/steps/scoring"
	"schoolaid/internal/steps/survey"
)

// Fixture files, written by seed/generate_fixtures.py.
type seedSchool struct {
	Key          string  `json:"key"`
	Npsn         string  `json:"npsn"`
	Name         string  `json:"name"`
	Slug         string  `json:"slug"`
	TimeZone     string  `json:"time_zone"`
	Phone        string  `json:"phone"`
	DistrictCode string  `json:"district_code"`
	Lon          float64 `json:"lon"`
	Lat          float64 `json:"lat"`
}

type seedStaff struct {
	Login        string   `json:"login"`
	FullName     string   `json:"full_name"`
	First        bool     `json:"first_assessor"`
	Approves     []string `json:"approves"`
	IsActive     *bool    `json:"is_active"`
	SelfApproval bool     `json:"self_approval"`
}

type seedApp struct {
	Key, School, Status, Scenario string
	StudentNIS                    string          `json:"student_nis"`
	NIK                           *string         `json:"nik"`
	FamilyCard                    string          `json:"family_card"`
	Housing                       string          `json:"housing"`
	ParentStatus                  string          `json:"parent_status"`
	HasSocialAid                  bool            `json:"has_social_aid"`
	Household                     []intake.Member `json:"household"`
	Location                      struct {
		VillageCode   string   `json:"village_code"`
		Lat           float64  `json:"lat"`
		Lon           float64  `json:"lon"`
		AccuracyM     *float64 `json:"accuracy_m"`
		Address       string   `json:"address"`
		RefusedReason string   `json:"refused_reason"`
	} `json:"location"`
	Photos  map[string]int      `json:"photos"`
	Retakes int                 `json:"retakes"`
	SKTM    bool                `json:"sktm"`
	Consent intake.ConsentInput `json:"consent"`
	Visit   *struct {
		ID       uuid.UUID `json:"id"`
		Assessor string    `json:"assessor"`
	} `json:"visit"`
	RandomVisit *struct {
		ID       uuid.UUID `json:"id"`
		Assessor string    `json:"assessor"`
	} `json:"random_visit"`
	Override *struct {
		Criterion  string `json:"criterion"`
		Points     int    `json:"points"`
		Reason     string `json:"reason"`
		ProposedBy string `json:"proposed_by"`
		ApprovedBy string `json:"approved_by"`
	} `json:"override"`
	Rounds []struct {
		Round        int    `json:"round"`
		Decision     string `json:"decision"`
		Reason       string `json:"reason"`
		ReopenReason string `json:"reopen_reason"`
	} `json:"rounds"`
	ExpectOnSubmit string `json:"expect_on_submit"`
	ExpectOnUpload string `json:"expect_on_upload"`
	ExpectedScore  string `json:"expected_score"`
}

func readJSON(dir, name string, v any) error {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// seed fills an empty development database with mock data only. It refuses the school profile.
func seed(ctx context.Context, cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("seed", flag.ContinueOnError)
	dir := fs.String("data", "seed/data", "folder with the fixture files")
	number := fs.Uint64("seed", 2027, "the same number always gives the same data")
	extra := fs.Int("extra", 25, "random applicants added per school")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if cfg.Env == "school" {
		return errors.New("the seed refuses to run on the school server: mock accounts never exist there")
	}
	if cfg.OwnerDatabaseURL == "" {
		return errors.New("AID_OWNER_DATABASE_URL is required to seed")
	}
	pool, master, store, err := open(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := store.EnsureBucket(ctx); err != nil {
		return err
	}
	var exists bool
	if err := pool.Unscoped(ctx, func(ctx context.Context) error {
		return db.Tx(ctx).GetContext(ctx, &exists, `SELECT EXISTS (SELECT 1 FROM school)`)
	}); err != nil {
		return err
	}
	if exists {
		return errors.New("the database already has a school: the seed fills only an empty database")
	}
	app, err := Build(ctx, cfg, pool, master, store, false)
	if err != nil {
		return err
	}
	s := &seeder{app: app, cfg: cfg, dir: *dir, rng: rand.New(rand.NewPCG(*number, *number)), users: map[string]uuid.UUID{}}
	if err := regionsCommand(ctx, cfg, []string{"load", filepath.Join(*dir, "villages.csv")}); err != nil {
		return err
	}
	owner, err := sql.Open("pgx", cfg.OwnerDatabaseURL)
	if err != nil {
		return err
	}
	defer owner.Close()
	s.owner = owner
	if _, err := owner.ExecContext(ctx, `UPDATE installation SET mode = 'MANY_SCHOOLS'`); err != nil {
		return err
	}
	var schools []seedSchool
	if err := readJSON(*dir, "schools.json", &schools); err != nil {
		return err
	}
	for _, sc := range schools {
		if err := s.school(ctx, sc, *extra); err != nil {
			return fmt.Errorf("school %s: %w", sc.Slug, err)
		}
	}
	fmt.Printf("\nSeeded %d schools. Staff and students sign in with the password %q.\n", len(schools), s.password)
	return nil
}

type seeder struct {
	app      *App
	cfg      config.Config
	dir      string
	rng      *rand.Rand
	owner    *sql.DB
	password string
	users    map[string]uuid.UUID
	schoolID uuid.UUID
	checker  string
	approver string
	students map[string]uuid.UUID // NIS -> user id
	period   uuid.UUID
}

func (s *seeder) school(ctx context.Context, sc seedSchool, extra int) error {
	var staffFile struct {
		Staff       map[string][]seedStaff `json:"staff"`
		DevPassword string                 `json:"dev_password"`
		Refused     struct {
			School, Login, Role string
		} `json:"refused_role_attempt"`
	}
	if err := readJSON(s.dir, "staff.json", &staffFile); err != nil {
		return err
	}
	s.password = staffFile.DevPassword
	staff := staffFile.Staff[sc.Key]
	first := staff[0]
	code := "seed-setup-code"
	sum := sha256.Sum256([]byte(code))
	if _, err := s.owner.ExecContext(ctx, `UPDATE installation SET setup_code_hash = $1, setup_expires_at = now() + interval '1 hour'`, sum[:]); err != nil {
		return err
	}
	phone := sc.Phone
	err := s.app.Pool.Unscoped(ctx, func(ctx context.Context) error {
		id, err := s.app.Identity.RegisterSchool(ctx, identity.SetupInput{Code: code, NPSN: sc.Npsn, Name: sc.Name, Slug: sc.Slug,
			Lon: sc.Lon, Lat: sc.Lat, TimeZone: sc.TimeZone, Phone: &phone, AdminLogin: first.Login, AdminName: first.FullName,
			AdminPassword: s.password})
		s.schoolID = id
		return err
	})
	if err != nil {
		return err
	}
	fmt.Printf("school %s (%s)\n", sc.Name, sc.Slug)
	s.students, s.users = map[string]uuid.UUID{}, map[string]uuid.UUID{}
	s.approver = first.Login
	s.checker = staff[1].Login
	if len(staff) > 2 {
		s.checker = staff[2].Login
	}

	return s.app.Pool.InSchool(ctx, s.schoolID, func(ctx context.Context) error {
		admin, err := s.userID(ctx, first.Login)
		if err != nil {
			return err
		}
		s.users[first.Login] = admin
		adminActor := s.staffActor(ctx, admin)
		for _, st := range staff[1:] {
			out, err := s.app.Identity.AddUser(ctx, adminActor, identity.NewUser{Login: st.Login, FullName: st.FullName, Role: "ASSESSOR"})
			if err != nil {
				return err
			}
			s.users[st.Login] = out.UserID
			if err := s.app.Identity.SetPassword(ctx, out.UserID, s.password); err != nil {
				return err
			}
			if st.IsActive != nil && !*st.IsActive {
				off := false
				if err := s.app.Identity.UpdateUser(ctx, adminActor, out.UserID, identity.UserChange{IsActive: &off}); err != nil {
					return err
				}
			}
		}
		if staffFile.Refused.School == sc.Key {
			err := savepointSeed(ctx, func() error {
				return s.app.Identity.SetRoles(ctx, adminActor, s.users[staffFile.Refused.Login], []string{staffFile.Refused.Role})
			})
			fmt.Printf("  third role %s refused: %v\n", staffFile.Refused.Role, err != nil)
		}
		if err := s.workflows(ctx, adminActor, staff); err != nil {
			return err
		}
		if err := s.studentsAndFormula(ctx, sc, adminActor, staff); err != nil {
			return err
		}
		if err := s.applications(ctx, sc); err != nil {
			return err
		}
		return s.randomApplicants(ctx, sc, extra)
	})
}

func (s *seeder) userID(ctx context.Context, login string) (uuid.UUID, error) {
	var id uuid.UUID
	err := db.Tx(ctx).GetContext(ctx, &id, `SELECT id FROM user_account WHERE login = $1`, login)
	return id, err
}

func (s *seeder) staffActor(ctx context.Context, user uuid.UUID) contract.Actor {
	rights, _ := s.app.Identity.RightsOf(ctx, user)
	return contract.Actor{UserID: user, SchoolID: s.schoolID, IsStaff: true, Rights: rights}
}

func (s *seeder) as(ctx context.Context, login string) (context.Context, contract.Actor) {
	a := s.staffActor(ctx, s.users[login])
	return contract.WithActor(ctx, a), a
}

func (s *seeder) applicant(ctx context.Context, nis string) (context.Context, contract.Actor) {
	a := contract.Actor{UserID: s.students[nis], SchoolID: s.schoolID,
		Rights: map[string]contract.Reach{"APPLICATION_FILL": contract.ReachOwn, "APPLICATION_READ": contract.ReachOwn}}
	return contract.WithActor(ctx, a), a
}

func (s *seeder) workflows(ctx context.Context, admin contract.Actor, staff []seedStaff) error {
	for _, action := range []string{"DECISION", "SCORE_OVERRIDE", "FORMULA", "REOPEN"} {
		var ids []uuid.UUID
		allowOwn := false
		for _, st := range staff {
			for _, a := range st.Approves {
				if a == action {
					ids = append(ids, s.users[st.Login])
					allowOwn = allowOwn || st.SelfApproval
				}
			}
		}
		if err := s.app.Approval.SetApprovers(ctx, admin, action, ids, allowOwn || len(ids) == 1 && len(staff) <= 2); err != nil {
			return fmt.Errorf("workflow %s: %w", action, err)
		}
	}
	return nil
}

func (s *seeder) studentsAndFormula(ctx context.Context, sc seedSchool, admin contract.Actor, staff []seedStaff) error {
	var rows []identity.StudentRow
	if err := readStudents(s.dir, sc.Slug, &rows); err != nil {
		return err
	}
	for i := range rows {
		if rows[i].NIK != nil && *rows[i].NIK == "" {
			rows[i].NIK = nil
		}
	}
	res, err := s.app.Identity.ImportStudents(ctx, admin, rows)
	if err != nil {
		return fmt.Errorf("students: %w", err)
	}
	for _, r := range rows {
		_, user, err := s.studentIDs(ctx, r.StudentNo)
		if err != nil {
			return err
		}
		s.students[r.StudentNo] = user
		if err := s.app.Identity.SetPassword(ctx, user, s.password); err != nil {
			return err
		}
	}
	fmt.Printf("  students: %d\n", res.Added)

	var f scoring.Formula
	if err := readJSON(s.dir, "formula-v1.json", &f); err != nil {
		return err
	}
	proposer := staff[len(staff)-1].Login
	if len(staff) > 2 {
		proposer = staff[2].Login
	}
	pctx, pActor := s.as(ctx, proposer)
	rubric, err := s.app.Scoring.ProposeFormula(pctx, pActor, f)
	if err != nil {
		return fmt.Errorf("formula: %w", err)
	}
	if err := s.agree(ctx, "FORMULA", &rubric, nil, staff[0].Login); err != nil {
		return err
	}

	var periods []struct {
		School           string   `json:"school"`
		Name             string   `json:"name"`
		SurveyRule       string   `json:"survey_rule"`
		Quota            int      `json:"quota"`
		RequiredEvidence []string `json:"required_evidence"`
	}
	if err := readJSON(s.dir, "periods.json", &periods); err != nil {
		return err
	}
	for _, p := range periods {
		if p.School != sc.Key {
			continue
		}
		in := caseflow.PeriodInput{Name: p.Name, Quota: p.Quota, SurveyRule: p.SurveyRule, RequiredEvidence: p.RequiredEvidence}
		// the period is opened from today, so the mock forms can be sent now
		in.OpensAt = time.Now().Add(-24 * time.Hour)
		in.ClosesAt = time.Now().AddDate(0, 1, 0)
		if s.period, err = s.app.Flow.AddPeriod(ctx, admin, in); err != nil {
			return fmt.Errorf("period: %w", err)
		}
	}
	return nil
}

func (s *seeder) studentIDs(ctx context.Context, nis string) (uuid.UUID, uuid.UUID, error) {
	var row struct {
		ID     uuid.UUID `db:"id"`
		UserID uuid.UUID `db:"user_id"`
	}
	err := db.Tx(ctx).GetContext(ctx, &row, `SELECT id, user_id FROM student WHERE student_no = $1`, nis)
	return row.ID, row.UserID, err
}

// agree finds the open request of an action and has the named approver agree.
func (s *seeder) agree(ctx context.Context, action string, rubric, app *uuid.UUID, approver string) error {
	actx, actor := s.as(ctx, approver)
	rs, err := s.app.Approval.Requests(actx, actor, "OPEN", action, app)
	if err != nil {
		return err
	}
	for _, r := range rs {
		if rubric != nil && (r.RubricID == nil || *r.RubricID != *rubric) {
			continue
		}
		if _, err := s.app.Approval.Vote(actx, actor, r.ID, "AGREE", ""); err != nil {
			return fmt.Errorf("agree %s: %w", action, err)
		}
		return nil
	}
	return fmt.Errorf("no open %s request to agree to", action)
}

func (s *seeder) applications(ctx context.Context, sc seedSchool) error {
	var file struct {
		Applications []seedApp `json:"applications"`
	}
	if err := readJSON(s.dir, "applications.json", &file); err != nil {
		return err
	}
	for _, a := range file.Applications {
		if a.School != sc.Key {
			continue
		}
		if err := s.application(ctx, a); err != nil {
			return fmt.Errorf("case %s: %w", a.Key, err)
		}
	}
	return nil
}

func (s *seeder) application(ctx context.Context, a seedApp) error {
	actx, applicant := s.applicant(ctx, a.StudentNIS)
	id, err := s.app.Flow.StartApplication(actx, applicant, s.period, uuid.New())
	if err != nil {
		return err
	}
	if err := s.fillForm(actx, applicant, id, a); err != nil {
		return err
	}
	if a.Status == "DRAFT" {
		if a.ExpectOnSubmit != "" {
			err := savepointSeed(ctx, func() error { return s.app.Flow.Submit(actx, applicant, id) })
			fmt.Printf("  %-17s draft; sending refused as expected (%s): %v\n", a.Key, a.ExpectOnSubmit, problemCode(err))
		} else {
			fmt.Printf("  %-17s draft\n", a.Key)
		}
		return nil
	}
	if err := s.app.Flow.Submit(actx, applicant, id); err != nil {
		return fmt.Errorf("send: %w", err)
	}
	return s.advance(ctx, id, a)
}

func problemCode(err error) string {
	if p, ok := db.Problem(err).(*contract.Problem); ok {
		return p.Code
	}
	if err == nil {
		return "accepted"
	}
	return err.Error()
}

func (s *seeder) fillForm(ctx context.Context, actor contract.Actor, id uuid.UUID, a seedApp) error {
	v, err := s.app.Intake.Get(ctx, actor, id)
	if err != nil {
		return err
	}
	household := a.Household
	if _, err := s.app.Intake.Save(ctx, actor, id, intake.SaveInput{LockVersion: v.LockVersion, Housing: &a.Housing,
		ParentStatus: &a.ParentStatus, HasSocialAid: &a.HasSocialAid, Household: &household, FamilyCard: &a.FamilyCard}); err != nil {
		return fmt.Errorf("form: %w", err)
	}
	if a.NIK != nil {
		if _, err := s.app.Intake.SetNIK(ctx, actor, id, a.NIK); err != nil {
			return fmt.Errorf("nik: %w", err)
		}
	}
	home := location.HomeInput{VillageCode: a.Location.VillageCode, Address: a.Location.Address,
		Point: &location.Point{Lat: a.Location.Lat, Lon: a.Location.Lon}, AccuracyM: a.Location.AccuracyM, Method: "PHONE_GPS"}
	reading := location.ReadingInput{Purpose: "HOME_PIN", Permission: "GRANTED", Point: home.Point, AccuracyM: a.Location.AccuracyM}
	if a.Location.RefusedReason != "" {
		home.Method, home.AccuracyM = "MAP_PIN", nil
		reading = location.ReadingInput{Purpose: "FORM_OPENED", Permission: "DENIED", Raw: map[string]any{"code": 1, "message": a.Location.RefusedReason}}
	}
	if _, err := s.app.Location.AddReading(ctx, actor, "APPLICATION_FILL", id, reading); err != nil {
		return fmt.Errorf("reading: %w", err)
	}
	if err := s.app.Location.SetHomeByFamily(ctx, actor, id, home); err != nil {
		return fmt.Errorf("home: %w", err)
	}
	captions := map[string][]string{"HOUSE_OUTSIDE": {"Tampak depan", "Tampak samping", "Tampak belakang", "Halaman"},
		"HOUSE_INSIDE": {"Ruang tamu", "Kamar tidur", "Dapur", "Kamar mandi", "Ruang tamu", "Kamar tidur", "Dapur"}}
	var last uuid.UUID
	for _, kind := range []string{"HOUSE_OUTSIDE", "HOUSE_INSIDE"} {
		for i := range a.Photos[kind] {
			caption := captions[kind][i%len(captions[kind])]
			d, err := s.upload(ctx, actor, id, kind, &caption, nil, s.photo(caption))
			if err != nil {
				return fmt.Errorf("photo: %w", err)
			}
			last = d
		}
	}
	for range a.Retakes {
		caption := "Kamar mandi"
		if _, err := s.upload(ctx, actor, id, "HOUSE_INSIDE", &caption, &last, s.photo("Foto ulang")); err != nil {
			return fmt.Errorf("retake: %w", err)
		}
	}
	if a.ExpectOnUpload != "" {
		caption := "Dapur"
		err := savepointSeed(ctx, func() error {
			_, err := s.upload(ctx, actor, id, "HOUSE_INSIDE", &caption, nil, s.photo("Foto ke-11"))
			return err
		})
		fmt.Printf("  %-17s 11th house photo refused: %s\n", a.Key, problemCode(err))
	}
	if a.SKTM {
		if _, err := s.upload(ctx, actor, id, "SKTM", nil, nil, placeholderPDF()); err != nil {
			return fmt.Errorf("sktm: %w", err)
		}
	}
	consent, err := s.app.Intake.ConsentText(ctx)
	if err != nil || consent == nil {
		return fmt.Errorf("consent text: %v", err)
	}
	a.Consent.TextVersion = consent.(*intake.ConsentText).Version
	return s.app.Intake.GiveConsent(ctx, actor, id, a.Consent)
}

func (s *seeder) upload(ctx context.Context, actor contract.Actor, app uuid.UUID, kind string, caption *string, replaces *uuid.UUID, body []byte) (uuid.UUID, error) {
	id := uuid.New()
	_, err := s.app.Evidence.AddByFamily(ctx, actor, evidence.AddInput{ID: id, App: app, Type: kind, Caption: caption,
		ReplacesID: replaces, Source: "CAMERA", FileName: "contoh.jpg", Body: bytes.NewReader(body)})
	return id, err
}

// advance takes a sent case to the status its fixture names, through the same services the app uses.
func (s *seeder) advance(ctx context.Context, id uuid.UUID, a seedApp) error {
	checker, approver := s.checker, s.approver
	cctx, cActor := s.as(ctx, checker)
	confirm := func() error {
		return s.app.Review.ConfirmIdentity(cctx, cActor, id, "PASS", "Dicocokkan dengan kartu pelajar dan KK")
	}
	recommend := func(choice string) error {
		return s.app.Review.Recommend(cctx, cActor, id, review.Choice{Choice: choice, Reason: "Sesuai bukti dan skor pada formulir"})
	}
	visit := func(visitID uuid.UUID, visitor string, eligible, matches bool) error {
		vctx, vActor := s.as(ctx, visitor)
		day := time.Now().Format("2006-01-02")
		if err := s.app.Survey.Assign(cctx, cActor, id, survey.AssignInput{ID: &visitID, SurveyorID: s.users[visitor], ScheduledFor: day}); err != nil {
			return fmt.Errorf("assign: %w", err)
		}
		if visitID == uuid.Nil {
			return nil
		}
		return s.recordVisit(vctx, vActor, visitID, a, eligible, matches)
	}
	propose := func(result string) error {
		return s.app.Decision.Propose(cctx, cActor, decision.Proposal{ApplicationID: id, Result: result, Reason: decisionReason(result, a)})
	}
	agree := func(action string) error { return s.agree(ctx, action, nil, &id, approver) }

	switch a.Key {
	case "reopened":
		steps := []func() error{confirm, func() error { return recommend("SURVEY") },
			func() error { return visit(uuid.New(), checker, false, false) },
			func() error { return propose("REJECTED") }, func() error { return agree("DECISION") },
			func() error { return s.app.Decision.Reopen(cctx, cActor, id, a.Rounds[1].ReopenReason) },
			func() error { return agree("REOPEN") }}
		return run(a.Key, steps)
	}
	var steps []func() error
	switch a.Status {
	case "VERIFIED", "SUBMITTED":
	case "SURVEY":
		vid := uuid.New()
		visitor := checker
		_ = visit
		if a.Visit != nil {
			vid, visitor = a.Visit.ID, a.Visit.Assessor
		}
		steps = []func() error{confirm, func() error { return recommend("SURVEY") }, func() error {
			return s.app.Survey.Assign(cctx, cActor, id, survey.AssignInput{ID: &vid, SurveyorID: s.users[visitor], ScheduledFor: time.Now().Format("2006-01-02")})
		}}
	case "SURVEYED":
		steps = []func() error{confirm, func() error { return recommend("SURVEY") }, func() error { return visit(uuid.New(), "ratna.dewi", true, true) }}
	case "REJECTED":
		steps = []func() error{confirm, func() error { return recommend("REJECT") }, func() error { return propose("REJECTED") },
			func() error { return agree("DECISION") }}
	case "DECIDING":
		steps = []func() error{confirm, func() error { return recommend("PROPOSE") }, func() error { return propose("APPROVED") }}
	}
	if a.Override != nil {
		steps = append(steps, func() error {
			octx, oActor := s.as(ctx, a.Override.ProposedBy)
			points := a.Override.Points
			if _, err := s.app.Scoring.Override(octx, oActor, id, scoring.OverrideInput{Criterion: &a.Override.Criterion,
				NewPoints: &points, Reason: a.Override.Reason}); err != nil {
				return err
			}
			return s.agree(ctx, "SCORE_OVERRIDE", nil, nil, a.Override.ApprovedBy)
		})
	}
	if a.RandomVisit != nil {
		steps = append(steps, func() error {
			return s.app.Survey.AssignRandomCheck(cctx, a.RandomVisit.ID, id, s.users[a.RandomVisit.Assessor], time.Now())
		})
	}
	return run(a.Key, steps)
}

func run(key string, steps []func() error) error {
	for i, st := range steps {
		if err := st(); err != nil {
			return fmt.Errorf("step %d: %w", i+1, err)
		}
	}
	fmt.Printf("  %-17s done\n", key)
	return nil
}

func decisionReason(result string, a seedApp) string {
	if result == "APPROVED" {
		return "Data sesuai, keluarga memenuhi syarat"
	}
	if len(a.Rounds) > 0 {
		return a.Rounds[0].Reason
	}
	return "Penghasilan keluarga di atas batas periode ini"
}

func (s *seeder) recordVisit(ctx context.Context, actor contract.Actor, visitID uuid.UUID, a seedApp, eligible, matches bool) error {
	rec := "ELIGIBLE"
	if !eligible {
		rec = "NOT_ELIGIBLE"
	}
	housing := map[string]string{"RENTED": "Sewa", "SHARED": "Menumpang", "OWNED": "Milik sendiri"}[a.Housing]
	var income int64
	for _, m := range a.Household {
		if m.Relation == "FATHER" || m.Relation == "MOTHER" || m.Relation == "GUARDIAN" {
			income += m.MonthlyIncome
		}
	}
	answers := map[string]any{"ADDRESS_MATCHES": matches, "PEOPLE_AT_HOME": float64(len(a.Household)),
		"PARENT_INCOME": float64(income), "PARENT_WORK": "Buruh harian", "HOUSE_STATUS": housing, "FLOOR": "Semen",
		"WALL": "Tembok", "ROOF": "Seng", "BATHROOM": "Sendiri"}
	return s.app.Survey.Record(ctx, actor, visitID, survey.Visit{Answers: answers, DataMatches: &matches,
		Findings: "Keadaan rumah sesuai foto", Recommendation: rec, VisitedAt: time.Now().Add(-time.Hour)})
}

// randomApplicants adds believable sent forms from the seed number, beside the fixed cases.
func (s *seeder) randomApplicants(ctx context.Context, sc seedSchool, n int) error {
	var rows []identity.StudentRow
	if err := readStudents(s.dir, sc.Slug, &rows); err != nil {
		return err
	}
	var used []string
	if err := db.Tx(ctx).SelectContext(ctx, &used, `SELECT t.student_no FROM application a JOIN student t ON t.id = a.student_id`); err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, u := range used {
		taken[u] = true
	}
	var villages []string
	if err := db.Tx(ctx).SelectContext(ctx, &villages, `SELECT code FROM region WHERE level = 'VILLAGE' AND code LIKE $1 || '%' ORDER BY code`, sc.DistrictCode); err != nil {
		return err
	}
	added := 0
	jobs := []string{"NONE", "INFORMAL", "INFORMAL", "CONTRACT", "PERMANENT"}
	for _, r := range rows {
		if added >= n || taken[r.StudentNo] {
			continue
		}
		size := 3 + s.rng.IntN(4)
		income := int64(300_000 + s.rng.IntN(40)*150_000)
		hh := []intake.Member{{FullName: r.FullName, Relation: "APPLICANT", Employment: "NONE", InEducation: true},
			{FullName: "Orang tua " + strings.Fields(r.FullName)[0], Relation: "FATHER", Employment: jobs[s.rng.IntN(len(jobs))], MonthlyIncome: income}}
		for i := 2; i < size; i++ {
			hh = append(hh, intake.Member{FullName: fmt.Sprintf("Anggota %d", i), Relation: "SIBLING", Employment: "NONE", InEducation: s.rng.IntN(2) == 0})
		}
		a := seedApp{Key: "random-" + r.StudentNo, StudentNIS: r.StudentNo, NIK: r.NIK, Household: hh,
			Housing: []string{"RENTED", "SHARED", "OWNED"}[s.rng.IntN(3)], ParentStatus: []string{"BOTH", "BOTH", "ONE", "NONE"}[s.rng.IntN(4)],
			HasSocialAid: s.rng.IntN(3) == 0, Photos: map[string]int{"HOUSE_OUTSIDE": 1, "HOUSE_INSIDE": 2}, Status: "VERIFIED",
			Consent: intake.ConsentInput{GuardianName: "Orang tua " + strings.Fields(r.FullName)[0], Relation: "Ayah"}}
		a.FamilyCard = fmt.Sprintf("99%014d", s.rng.Int64N(1e14))
		if r.NIK != nil && *r.NIK == "" {
			a.NIK = nil
		}
		v := villages[s.rng.IntN(len(villages))]
		a.Location.VillageCode, a.Location.Address = v, fmt.Sprintf("Jl. Contoh No. %d", 1+s.rng.IntN(80))
		a.Location.Lat, a.Location.Lon = sc.Lat+(s.rng.Float64()-0.5)*0.06, sc.Lon+(s.rng.Float64()-0.5)*0.06
		acc := 8 + s.rng.Float64()*40
		a.Location.AccuracyM = &acc
		if err := s.application(ctx, a); err != nil {
			return fmt.Errorf("random applicant %s: %w", r.StudentNo, err)
		}
		added++
	}
	return nil
}

func savepointSeed(ctx context.Context, fn func() error) error {
	t := db.Tx(ctx)
	if _, err := t.ExecContext(ctx, "SAVEPOINT seed_try"); err != nil {
		return err
	}
	if err := fn(); err != nil {
		t.ExecContext(ctx, "ROLLBACK TO SAVEPOINT seed_try")
		return err
	}
	_, err := t.ExecContext(ctx, "RELEASE SAVEPOINT seed_try")
	return err
}

// photo draws a placeholder with CONTOH across it; no real home is ever photographed.
func (s *seeder) photo(label string) []byte {
	small := image.NewRGBA(image.Rect(0, 0, 160, 120))
	bg := color.RGBA{uint8(150 + s.rng.IntN(80)), uint8(150 + s.rng.IntN(80)), uint8(150 + s.rng.IntN(80)), 255}
	draw.Draw(small, small.Bounds(), &image.Uniform{bg}, image.Point{}, draw.Src)
	write := func(text string, y int, c color.Color) {
		d := &font.Drawer{Dst: small, Src: image.NewUniform(c), Face: basicfont.Face7x13,
			Dot: fixed.P((160-len(text)*7)/2, y)}
		d.DrawString(text)
	}
	write("CONTOH", 55, color.RGBA{140, 0, 0, 255})
	write(label, 80, color.Black)
	big := imaging.Resize(small, 1280, 960, imaging.NearestNeighbor)
	var buf bytes.Buffer
	jpeg.Encode(&buf, big, &jpeg.Options{Quality: 80})
	return buf.Bytes()
}

func placeholderPDF() []byte {
	content := "BT /F1 48 Tf 150 420 Td (CONTOH SKTM) Tj ET"
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs))
	for i, o := range objs {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// readStudents reads the fixture, which names the student number "nis".
func readStudents(dir, slug string, rows *[]identity.StudentRow) error {
	var raw []struct {
		NIS       string  `json:"nis"`
		FullName  string  `json:"full_name"`
		BirthDate string  `json:"birth_date"`
		ClassName string  `json:"class_name"`
		NIK       *string `json:"nik"`
	}
	if err := readJSON(dir, "students-"+slug+".json", &raw); err != nil {
		return err
	}
	for _, r := range raw {
		*rows = append(*rows, identity.StudentRow{StudentNo: r.NIS, FullName: r.FullName, BirthDate: r.BirthDate,
			ClassName: r.ClassName, NIK: r.NIK})
	}
	return nil
}
