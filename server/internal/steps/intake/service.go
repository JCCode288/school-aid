package intake

import (
	"context"
	_ "embed"
	"strings"

	"github.com/google/uuid"

	"schoolaid/internal/contract"
)

// Identity is what Intake needs from the identity block.
type Identity interface {
	StudentOf(ctx context.Context, user uuid.UUID) (StudentRef, error)
	SealNIK(ctx context.Context, nik string, place contract.NIKPlace) (contract.SealedNIK, error)
	OpenNIK(ctx context.Context, enc []byte, key uuid.UUID, place contract.NIKPlace) (string, error)
	HashNIK(ctx context.Context, nik string) ([]byte, error)
	HashKK(ctx context.Context, kk string) ([]byte, error)
	Limit(ctx context.Context, action, key string, limit int) error
}

type StudentRef struct {
	ID       uuid.UUID
	FullName string
}

type Service struct {
	store Store
	ids   Identity
	bus   contract.Bus
}

//go:embed default_consent.md
var defaultConsent string

func NewService(ids Identity, bus contract.Bus) *Service {
	s := &Service{ids: ids, bus: bus}
	bus.Subscribe("SchoolRegistered", func(ctx context.Context, _ contract.Event) error { return s.addDefaultConsent(ctx) })
	return s
}

func (s *Service) addDefaultConsent(ctx context.Context) error {
	parts := strings.SplitN(defaultConsent, "\n===\n", 3)
	return s.store.AddConsentText(ctx, ConsentText{Version: strings.TrimSpace(parts[0]),
		Summary: strings.TrimSpace(parts[1]), Body: strings.TrimSpace(parts[2])}, nil)
}

// CheckReach answers "not found" for a record outside the person's reach.
func (s *Service) CheckReach(ctx context.Context, actor contract.Actor, right string, app uuid.UUID) error {
	_, err := s.visible(ctx, actor, right, app)
	return err
}

func (s *Service) visible(ctx context.Context, actor contract.Actor, right string, id uuid.UUID) (Application, error) {
	a, err := s.store.Get(ctx, id)
	if err != nil {
		return a, err
	}
	switch actor.Reach(right) {
	case contract.ReachSchool, contract.ReachAssigned:
		return a, nil
	case contract.ReachOwn:
		st, err := s.ids.StudentOf(ctx, actor.UserID)
		if err != nil || st.ID != a.StudentID {
			return a, contract.NotFound()
		}
		return a, nil
	}
	return a, contract.NotFound()
}

func (s *Service) editable(ctx context.Context, actor contract.Actor, id uuid.UUID) (Application, error) {
	if _, err := s.visible(ctx, actor, "APPLICATION_FILL", id); err != nil {
		return Application{}, err
	}
	a, err := s.store.Lock(ctx, id)
	if err != nil {
		return a, err
	}
	if !Editable(a.Status) {
		return a, contract.Conflict("application_locked")
	}
	return a, nil
}

// ---------- starting and reading ----------

func (s *Service) StartDraft(ctx context.Context, actor contract.Actor, period, id uuid.UUID) (uuid.UUID, error) {
	st, err := s.ids.StudentOf(ctx, actor.UserID)
	if err != nil {
		return uuid.Nil, contract.Forbidden("not_a_student")
	}
	if existing, err := s.store.Get(ctx, id); err == nil {
		if existing.StudentID == st.ID && existing.PeriodID == period {
			return id, nil // the same request sent twice
		}
		return uuid.Nil, contract.Conflict("id_reused")
	}
	if err := s.store.Insert(ctx, id, period, st.ID); err != nil {
		return uuid.Nil, err
	}
	return id, s.store.ReplaceHousehold(ctx, id, []Member{{FullName: st.FullName, Relation: "APPLICANT", Employment: "NONE", InEducation: true}})
}

type View struct {
	Application
	Household []Member `json:"household"`
	Consent   *Consent `json:"consent"`
}

func (s *Service) view(ctx context.Context, a Application) (View, error) {
	ms, err := s.store.Household(ctx, a.ID)
	if err != nil {
		return View{}, err
	}
	c, err := s.store.Consent(ctx, a.ID)
	return View{Application: a, Household: ms, Consent: c}, err
}

func (s *Service) Mine(ctx context.Context, actor contract.Actor) (*View, error) {
	st, err := s.ids.StudentOf(ctx, actor.UserID)
	if err != nil {
		return nil, contract.Forbidden("not_a_student")
	}
	a, err := s.store.Latest(ctx, st.ID)
	if p, ok := err.(*contract.Problem); ok && p.Code == "not_found" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v, err := s.view(ctx, a)
	return &v, err
}

func (s *Service) Get(ctx context.Context, actor contract.Actor, id uuid.UUID) (View, error) {
	a, err := s.visible(ctx, actor, "APPLICATION_READ", id)
	if err != nil {
		return View{}, err
	}
	return s.view(ctx, a)
}

// ---------- saving the draft ----------

type SaveInput struct {
	LockVersion  int       `json:"lock_version"`
	Housing      *string   `json:"housing"`
	ParentStatus *string   `json:"parent_status"`
	HasSocialAid *bool     `json:"has_social_aid"`
	Household    *[]Member `json:"household"`
	FamilyCard   *string   `json:"family_card"`
}

func (s *Service) Save(ctx context.Context, actor contract.Actor, id uuid.UUID, in SaveInput) (int, error) {
	a, err := s.editable(ctx, actor, id)
	if err != nil {
		return 0, err
	}
	if a.LockVersion != in.LockVersion {
		return 0, contract.Conflict("stale_version")
	}
	if err := CheckChoice(in.Housing, housings, "housing"); err != nil {
		return 0, err
	}
	if err := CheckChoice(in.ParentStatus, parentKinds, "parent_status"); err != nil {
		return 0, err
	}
	ch := Changes{Housing: in.Housing, ParentStatus: in.ParentStatus, HasSocialAid: in.HasSocialAid}
	if in.FamilyCard != nil && strings.TrimSpace(*in.FamilyCard) != "" {
		if ch.FamilyCardHMAC, err = s.ids.HashKK(ctx, *in.FamilyCard); err != nil {
			return 0, err
		}
	}
	if in.Household != nil {
		if err := CheckHousehold(*in.Household); err != nil {
			return 0, err
		}
		if err := s.store.ReplaceHousehold(ctx, id, *in.Household); err != nil {
			return 0, err
		}
	}
	return s.store.Update(ctx, id, in.LockVersion, ch)
}

// ---------- NIK ----------

type NIKAnswer struct {
	UsedInPeriod bool   `json:"used_in_period"`
	Last4        string `json:"last4,omitempty"`
}

const nikChecksPerHour = 10

func (s *Service) CheckNIK(ctx context.Context, actor contract.Actor, id uuid.UUID, nik string) (NIKAnswer, error) {
	a, err := s.visible(ctx, actor, "APPLICATION_FILL", id)
	if err != nil {
		return NIKAnswer{}, err
	}
	if err := s.ids.Limit(ctx, "NIK_CHECK", id.String(), nikChecksPerHour); err != nil {
		return NIKAnswer{}, err
	}
	hash, err := s.ids.HashNIK(ctx, nik)
	if err != nil {
		return NIKAnswer{}, err
	}
	used, err := s.store.NIKSentElsewhere(ctx, id, a.PeriodID, hash)
	return NIKAnswer{UsedInPeriod: used}, err
}

// SetNIK keeps the NIK the family typed; an empty value is allowed.
func (s *Service) SetNIK(ctx context.Context, actor contract.Actor, id uuid.UUID, nik *string) (NIKAnswer, error) {
	a, err := s.editable(ctx, actor, id)
	if err != nil {
		return NIKAnswer{}, err
	}
	return s.storeNIK(ctx, a, nik)
}

// SetNIKByStaff lets an assessor add the NIK when the family shows a card.
func (s *Service) SetNIKByStaff(ctx context.Context, actor contract.Actor, id uuid.UUID, nik string, reason string) (NIKAnswer, error) {
	if err := CheckReason(reason); err != nil {
		return NIKAnswer{}, err
	}
	a, err := s.store.Lock(ctx, id)
	if err != nil {
		return NIKAnswer{}, err
	}
	if a.Status == "APPROVED" || a.Status == "REJECTED" || a.Status == "WITHDRAWN" {
		return NIKAnswer{}, contract.Conflict("already_decided")
	}
	out, err := s.storeNIK(ctx, a, &nik)
	if err != nil {
		return out, err
	}
	return out, s.bus.Publish(ctx, contract.Noted{ApplicationID: id, ActorID: actor.UserID, Action: "EDIT", Reason: "NIK ditambahkan: " + reason})
}

func (s *Service) storeNIK(ctx context.Context, a Application, nik *string) (NIKAnswer, error) {
	if nik == nil || strings.TrimSpace(*nik) == "" {
		return NIKAnswer{}, s.store.SetNIK(ctx, a.ID, nil)
	}
	sealed, err := s.ids.SealNIK(ctx, *nik, contract.NIKPlace{Table: "application", Row: a.ID, Column: "nik_enc"})
	if err != nil {
		return NIKAnswer{}, err
	}
	used, err := s.store.NIKSentElsewhere(ctx, a.ID, a.PeriodID, sealed.HMAC)
	if err != nil {
		return NIKAnswer{}, err
	}
	return NIKAnswer{UsedInPeriod: used, Last4: sealed.Last4}, s.store.SetNIK(ctx, a.ID, &sealed)
}

// OpenNIK shows a full NIK to a staff member with a reason, and writes a VIEW row.
func (s *Service) OpenNIK(ctx context.Context, actor contract.Actor, id uuid.UUID, reason string) (string, error) {
	if err := CheckReason(reason); err != nil {
		return "", err
	}
	a, err := s.store.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if a.NIKEnc == nil {
		return "", contract.Conflict("nik_empty")
	}
	nik, err := s.ids.OpenNIK(ctx, a.NIKEnc, *a.NIKKeyID, contract.NIKPlace{Table: "application", Row: a.ID, Column: "nik_enc"})
	if err != nil {
		return "", err
	}
	return nik, s.bus.Publish(ctx, contract.Noted{ApplicationID: id, ActorID: actor.UserID, Action: "VIEW", Reason: "NIK dibuka: " + reason})
}

// ---------- consent, send, withdraw ----------

type ConsentInput struct {
	GuardianName   string `json:"guardian_name"`
	Relation       string `json:"relation"`
	TextVersion    string `json:"text_version"`
	AllowsTraining bool   `json:"allows_training"`
}

func (s *Service) GiveConsent(ctx context.Context, actor contract.Actor, id uuid.UUID, in ConsentInput) error {
	if _, err := s.editable(ctx, actor, id); err != nil {
		return err
	}
	if strings.TrimSpace(in.GuardianName) == "" {
		return contract.Invalid("required", "guardian_name")
	}
	if strings.TrimSpace(in.Relation) == "" {
		return contract.Invalid("required", "relation")
	}
	ok, err := s.store.ConsentTextExists(ctx, in.TextVersion)
	if err != nil {
		return err
	}
	if !ok {
		return contract.Invalid("consent_text_unknown", "text_version")
	}
	return s.store.SetConsent(ctx, id, Consent{GuardianName: strings.TrimSpace(in.GuardianName),
		Relation: strings.TrimSpace(in.Relation), TextVersion: in.TextVersion, AllowsTraining: in.AllowsTraining})
}

// Send checks the form and keeps a copy of it as sent. Case flow then changes the status.
func (s *Service) Send(ctx context.Context, actor contract.Actor, id uuid.UUID, appVersion string) error {
	a, err := s.editable(ctx, actor, id)
	if err != nil {
		return err
	}
	ms, err := s.store.Household(ctx, id)
	if err != nil {
		return err
	}
	if err := CheckSend(a, ms); err != nil {
		return err
	}
	if err := s.store.MarkSent(ctx, id); err != nil {
		return err
	}
	snapshot := map[string]any{"housing": a.Housing, "parent_status": a.ParentStatus, "has_social_aid": a.HasSocialAid,
		"household": ms, "nik_last4": a.NIKLast4, "has_family_card": a.HasFamilyCard, "round": a.Round}
	return s.store.AddSnapshot(ctx, id, snapshot, appVersion)
}

func (s *Service) Withdraw(ctx context.Context, actor contract.Actor, id uuid.UUID) error {
	if _, err := s.visible(ctx, actor, "APPLICATION_FILL", id); err != nil {
		return err
	}
	if err := s.bus.Publish(ctx, contract.StepFinished{CaseID: id, ActorID: actor.UserID, Step: "intake", Outcome: "withdrawn"}); err != nil {
		return err
	}
	return s.store.WithdrawConsent(ctx, id)
}

// ---------- for Case flow and the steps ----------

func (s *Service) Case(ctx context.Context, id uuid.UUID) (contract.Case, error) {
	a, err := s.store.Get(ctx, id)
	if err != nil {
		return contract.Case{}, err
	}
	ms, err := s.store.Household(ctx, id)
	if err != nil {
		return contract.Case{}, err
	}
	c := contract.Case{ID: a.ID, PeriodID: a.PeriodID, StudentID: a.StudentID, Status: a.Status, Round: a.Round, Version: a.LockVersion}
	housing, parent, aid := "", "", false
	if a.Housing != nil {
		housing = *a.Housing
	}
	if a.ParentStatus != nil {
		parent = *a.ParentStatus
	}
	if a.HasSocialAid != nil {
		aid = *a.HasSocialAid
	}
	c.Facts = Facts(ms, housing, parent, aid)
	return c, nil
}

func (s *Service) SetStatus(ctx context.Context, id uuid.UUID, from, to string, nextRound bool) error {
	return s.store.SetStatus(ctx, id, from, to, nextRound)
}

func (s *Service) ConsentText(ctx context.Context) (any, error) {
	return s.store.CurrentConsentText(ctx)
}

func (s *Service) AddConsentText(ctx context.Context, actor contract.Actor, t ConsentText) error {
	if strings.TrimSpace(t.Version) == "" || strings.TrimSpace(t.Summary) == "" || strings.TrimSpace(t.Body) == "" {
		return contract.Invalid("required", "version")
	}
	if err := s.store.AddConsentText(ctx, t, &actor.UserID); err != nil {
		return err
	}
	return s.bus.Publish(ctx, contract.SchoolNoted{ActorID: actor.UserID, Action: "SETTING", Subject: "consent_text.add",
		Detail: map[string]any{"version": t.Version}})
}

// HouseholdOf gives the declared household, for the case page and the visit form.
func (s *Service) HouseholdOf(ctx context.Context, id uuid.UUID) ([]Member, error) {
	return s.store.Household(ctx, id)
}
