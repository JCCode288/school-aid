package survey

import (
	"context"
	"crypto/rand"
	"math/big"
	"time"

	"github.com/google/uuid"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/db"
	"schoolaid/internal/platform/sheets"
)

// Location gives the address the family gave, for the visit list and the form.
type Location interface {
	Address(ctx context.Context, app uuid.UUID) (address, village string, err error)
}

type Service struct {
	store    Store
	location Location
	bus      contract.Bus
	now      contract.Clock
}

func NewService(location Location, bus contract.Bus, now contract.Clock) *Service {
	return &Service{location: location, bus: bus, now: now}
}

func (s *Service) Name() string                { return "survey" }
func (s *Service) Needed(c contract.Case) bool { return c.SurveyRule != "NONE" }

// Start waits for an assessor to choose who visits; nothing happens by itself.
func (s *Service) Start(context.Context, contract.Case) error { return nil }

// ---------- questions ----------

func (s *Service) Questions(ctx context.Context, all bool) ([]Question, error) {
	return s.store.Questions(ctx, all)
}

func (s *Service) SaveQuestion(ctx context.Context, actor contract.Actor, q Question, create bool) error {
	if q.Options == nil {
		q.Options = []string{}
	}
	if err := CheckQuestion(q); err != nil {
		return err
	}
	if err := s.store.SaveQuestion(ctx, q, create); err != nil {
		return err
	}
	return s.bus.Publish(ctx, contract.SchoolNoted{ActorID: actor.UserID, Action: "SETTING", Subject: "survey_question.save",
		Detail: map[string]any{"code": q.Code, "is_active": q.IsActive}})
}

// ---------- who visits ----------

type AssignInput struct {
	ID           *uuid.UUID `json:"id"`
	SurveyorID   uuid.UUID  `json:"surveyor_id"`
	ScheduledFor string     `json:"scheduled_for"`
}

func (s *Service) Assign(ctx context.Context, actor contract.Actor, app uuid.UUID, in AssignInput) error {
	a, err := s.store.Access(ctx, app)
	if err != nil {
		return err
	}
	if a.Status != "SURVEY" {
		return contract.Conflict("visit_not_needed_now")
	}
	day, err := time.Parse("2006-01-02", in.ScheduledFor)
	if err != nil {
		return contract.Invalid("date_format", "scheduled_for")
	}
	if err := CheckAssign(day, s.now()); err != nil {
		return err
	}
	id := uuid.New()
	if in.ID != nil {
		id = *in.ID
	}
	return s.store.Assign(ctx, id, app, a.Round, in.SurveyorID, day, "RECOMMENDED")
}

// AssignRandomCheck sends one chosen family a visit outside the recommendation, as PickRandom does.
func (s *Service) AssignRandomCheck(ctx context.Context, id, app, surveyor uuid.UUID, day time.Time) error {
	a, err := s.store.Access(ctx, app)
	if err != nil {
		return err
	}
	return s.store.Assign(ctx, id, app, a.Round, surveyor, day, "RANDOM_CHECK")
}

type RandomInput struct {
	PeriodID   uuid.UUID   `json:"period_id"`
	Count      int         `json:"count"`
	Surveyors  []uuid.UUID `json:"surveyors"`
	ScheduleOn string      `json:"scheduled_for"`
}

// PickRandom chooses low-scoring families for a visit, so families missed by the score can be found.
func (s *Service) PickRandom(ctx context.Context, actor contract.Actor, in RandomInput) (int, error) {
	if in.Count <= 0 || in.Count > 100 {
		in.Count = 10
	}
	if len(in.Surveyors) == 0 {
		in.Surveyors = []uuid.UUID{actor.UserID}
	}
	day, err := time.Parse("2006-01-02", in.ScheduleOn)
	if err != nil {
		day = s.now().AddDate(0, 0, 3)
	}
	cands, err := s.store.LowScoring(ctx, in.PeriodID)
	if err != nil {
		return 0, err
	}
	for i := len(cands) - 1; i > 0; i-- {
		j, _ := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		cands[i], cands[j.Int64()] = cands[j.Int64()], cands[i]
	}
	n := min(in.Count, len(cands))
	for i := range n {
		if err := s.store.Assign(ctx, uuid.New(), cands[i].ApplicationID, cands[i].Round, in.Surveyors[i%len(in.Surveyors)], day, "RANDOM_CHECK"); err != nil {
			return 0, err
		}
	}
	return n, nil
}

// ---------- the visit ----------

func mine(actor contract.Actor) *uuid.UUID {
	if actor.Reach("VISIT_RECORD") == contract.ReachSchool {
		return nil
	}
	return &actor.UserID
}

func (s *Service) withAddress(ctx context.Context, vs []VisitRow) ([]VisitRow, error) {
	for i := range vs {
		addr, village, err := s.location.Address(ctx, vs[i].ApplicationID)
		if err != nil {
			return nil, err
		}
		vs[i].Address, vs[i].Village = addr, village
	}
	return vs, nil
}

func (s *Service) Visits(ctx context.Context, actor contract.Actor, open bool) ([]VisitRow, error) {
	vs, err := s.store.Visits(ctx, mine(actor), open)
	if err != nil {
		return nil, err
	}
	return s.withAddress(ctx, vs)
}

func (s *Service) visit(ctx context.Context, actor contract.Actor, id uuid.UUID) (VisitRow, error) {
	v, err := s.store.Visit(ctx, id)
	if err != nil {
		return v, err
	}
	if m := mine(actor); m != nil && v.SurveyorID != *m {
		return v, contract.NotFound()
	}
	return v, nil
}

type VisitPage struct {
	Visit     VisitRow   `json:"visit"`
	Questions []Question `json:"questions"`
}

func (s *Service) Visit(ctx context.Context, actor contract.Actor, id uuid.UUID) (VisitPage, error) {
	v, err := s.visit(ctx, actor, id)
	if err != nil {
		return VisitPage{}, err
	}
	vs, err := s.withAddress(ctx, []VisitRow{v})
	if err != nil {
		return VisitPage{}, err
	}
	qs, err := s.store.Questions(ctx, false)
	return VisitPage{Visit: vs[0], Questions: qs}, err
}

// VisitOf gives the visit of the current round, for the case page.
func (s *Service) VisitOf(ctx context.Context, app uuid.UUID) (*VisitRow, error) {
	a, err := s.store.Access(ctx, app)
	if err != nil {
		return nil, err
	}
	return s.store.VisitOf(ctx, app, a.Round)
}

// Record saves a visit filled in on the site; a correction is allowed there until the decision.
func (s *Service) Record(ctx context.Context, actor contract.Actor, id uuid.UUID, in Visit) error {
	v, err := s.visit(ctx, actor, id)
	if err != nil {
		return err
	}
	return s.save(ctx, actor, v, in, "SITE")
}

func (s *Service) save(ctx context.Context, actor contract.Actor, v VisitRow, in Visit, filledIn string) error {
	qs, err := s.store.Questions(ctx, true)
	if err != nil {
		return err
	}
	if problems := CheckVisit(in, qs, s.now()); len(problems) > 0 {
		return &contract.Problem{Status: 422, Code: "survey_answers_invalid", Details: problems}
	}
	var checkedBy *uuid.UUID
	if filledIn == "EXCEL" {
		checkedBy = &actor.UserID
	}
	if err := s.store.Record(ctx, v.ID, in, filledIn, checkedBy); err != nil {
		return err
	}
	if v.VisitedAt != nil {
		return s.bus.Publish(ctx, contract.Noted{ApplicationID: v.ApplicationID, ActorID: actor.UserID, Action: "EDIT", Reason: "Kunjungan rumah diperbaiki"})
	}
	if err := s.bus.Publish(ctx, contract.VisitRecorded{ApplicationID: v.ApplicationID, SurveyID: v.ID,
		Recommendation: in.Recommendation, SelectedBy: v.SelectedBy}); err != nil {
		return err
	}
	a, err := s.store.Access(ctx, v.ApplicationID)
	if err != nil {
		return err
	}
	if a.Status != "SURVEY" {
		return nil // a random check after the decision does not move the case
	}
	return s.bus.Publish(ctx, contract.StepFinished{CaseID: v.ApplicationID, ActorID: actor.UserID, Step: "survey", Outcome: "visited"})
}

// ---------- the Excel way ----------

// FormFile is the home visit form with the visits assigned to the person who downloads it, and nothing else.
func (s *Service) FormFile(ctx context.Context, actor contract.Actor) ([]byte, error) {
	vs, err := s.store.Visits(ctx, &actor.UserID, true)
	if err != nil {
		return nil, err
	}
	if vs, err = s.withAddress(ctx, vs); err != nil {
		return nil, err
	}
	qs, err := s.store.Questions(ctx, false)
	if err != nil {
		return nil, err
	}
	cols := []sheets.Column{
		{Label: "ID kunjungan", Code: "visit_id", Text: true, Width: 38},
		{Label: "Nama siswa", Code: "full_name", Width: 26},
		{Label: "Kelas", Code: "class_name", Width: 10},
		{Label: "Alamat", Code: "address", Width: 34},
		{Label: "Desa", Code: "village", Width: 22},
		{Label: "Jumlah orang (diisi keluarga)", Code: "declared_people", Width: 14},
		{Label: "Penghasilan orang tua (diisi keluarga)", Code: "declared_parents_income", Width: 18},
	}
	for _, q := range qs {
		c := sheets.Column{Label: q.Label, Code: q.Code, Width: 20}
		switch q.Kind {
		case "YES_NO":
			c.Choices = []string{"Ya", "Tidak"}
		case "CHOICE":
			c.Choices = q.Options
		case "TEXT":
			c.Text = true
		}
		cols = append(cols, c)
	}
	cols = append(cols,
		sheets.Column{Label: "Data keluarga sesuai?", Code: "data_matches", Choices: []string{"Ya", "Tidak"}},
		sheets.Column{Label: "Temuan", Code: "findings", Text: true, Width: 30},
		sheets.Column{Label: "Layak dibantu?", Code: "recommendation", Choices: []string{"Layak", "Tidak layak"}},
		sheets.Column{Label: "Tanggal kunjungan (YYYY-MM-DD)", Code: "visited_at", Text: true, Width: 18},
	)
	rows := make([][]any, 0, len(vs))
	for _, v := range vs {
		row := []any{v.ID.String(), v.FullName, v.ClassName, v.Address, v.Village, v.People, v.ParentsIncome}
		for range qs {
			row = append(row, "")
		}
		rows = append(rows, append(row, "", "", "", ""))
		if err := s.bus.Publish(ctx, contract.Noted{ApplicationID: v.ApplicationID, ActorID: actor.UserID, Action: "EXPORT",
			Reason: "Formulir kunjungan rumah diunduh"}); err != nil {
			return nil, err
		}
	}
	body, err := sheets.Write(sheets.Sheet{Name: "Kunjungan rumah", Columns: cols, Rows: rows, WithCode: true})
	if err != nil {
		return nil, err
	}
	return body, s.bus.Publish(ctx, contract.SchoolNoted{ActorID: actor.UserID, Action: "EXPORT", Subject: "visits.form",
		Detail: map[string]any{"visits": len(vs)}})
}

type CheckedVisit struct {
	VisitID uuid.UUID `json:"visit_id"`
	Visit
}

type CheckedResult struct {
	VisitID  uuid.UUID             `json:"visit_id"`
	Saved    bool                  `json:"saved"`
	Code     string                `json:"code,omitempty"`
	Problems []contract.RowProblem `json:"problems,omitempty"`
}

// RecordChecked saves the visits the assessor looked at and ticked. Every check runs again here;
// each visit stands alone, so one refusal does not undo the others.
func (s *Service) RecordChecked(ctx context.Context, actor contract.Actor, items []CheckedVisit) ([]CheckedResult, error) {
	out := make([]CheckedResult, 0, len(items))
	saved := 0
	for _, it := range items {
		res := CheckedResult{VisitID: it.VisitID}
		err := savepoint(ctx, func() error {
			v, err := s.store.Visit(ctx, it.VisitID)
			if err != nil {
				return contract.NotFound()
			}
			if v.SurveyorID != actor.UserID {
				return contract.Conflict("visit_assigned_to_other")
			}
			if v.VisitedAt != nil {
				return contract.Conflict("visit_already_recorded")
			}
			return s.save(ctx, actor, v, it.Visit, "EXCEL")
		})
		if err == nil {
			res.Saved, saved = true, saved+1
		} else if p, ok := db.Problem(err).(*contract.Problem); ok {
			res.Code = p.Code
			if rows, ok := p.Details.([]contract.RowProblem); ok {
				res.Problems = rows
			}
		} else {
			return nil, err
		}
		out = append(out, res)
	}
	return out, s.bus.Publish(ctx, contract.SchoolNoted{ActorID: actor.UserID, Action: "UPLOAD", Subject: "visits.checked",
		Detail: map[string]any{"sent": len(items), "saved": saved}})
}

func savepoint(ctx context.Context, fn func() error) error {
	t := db.Tx(ctx)
	if _, err := t.ExecContext(ctx, "SAVEPOINT one_visit"); err != nil {
		return err
	}
	if err := fn(); err != nil {
		t.ExecContext(ctx, "ROLLBACK TO SAVEPOINT one_visit")
		return err
	}
	_, err := t.ExecContext(ctx, "RELEASE SAVEPOINT one_visit")
	return err
}
