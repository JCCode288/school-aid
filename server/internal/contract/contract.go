package contract

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type ID = uuid.UUID

type Facts struct {
	ParentsIncome int64
	HouseholdSize int
	InEducation   int
	Employment    string
	Housing       string
	ParentStatus  string
	HasSocialAid  bool
	VillageCode   string
	DistanceKm    *float64
	AreaNeed      *float64
}

type Case struct {
	ID, SchoolID, PeriodID, StudentID ID
	RubricID                          ID
	PeriodStart                       time.Time
	Status                            string
	Round, Version                    int
	SurveyRule                        string
	Facts                             Facts
}

type Step interface {
	Name() string
	Needed(c Case) bool
	Start(ctx context.Context, c Case) error
}

type Event interface{ EventName() string }

type Bus interface {
	Publish(ctx context.Context, e Event) error
	Subscribe(name string, handle func(ctx context.Context, e Event) error)
}

type Reach string

const (
	ReachNone     Reach = ""
	ReachOwn      Reach = "OWN"
	ReachAssigned Reach = "ASSIGNED"
	ReachSchool   Reach = "SCHOOL"
)

type Actor struct {
	UserID, SchoolID, SessionID ID
	IsStaff                     bool
	Rights                      map[string]Reach
}

func (a Actor) Reach(right string) Reach { return a.Rights[right] }

type actorKey struct{}

func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	return a, ok
}

type Problem struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Field   string `json:"field,omitempty"`
	Details any    `json:"details,omitempty"`
}

type RowProblem struct {
	Row   int    `json:"row"`
	Field string `json:"field,omitempty"`
	Code  string `json:"code"`
}

type SealedNIK struct {
	Enc   []byte
	KeyID ID
	HMAC  []byte
	Last4 string
}

type NIKPlace struct {
	Table, Column string
	Row           ID
}

type SchoolNoted struct {
	ActorID ID
	Action  string
	Subject string
	Detail  map[string]any
}

func (SchoolNoted) EventName() string { return "SchoolNoted" }

func (p *Problem) Error() string { return p.Code }

func Invalid(code, field string) *Problem {
	return &Problem{Status: http.StatusUnprocessableEntity, Code: code, Field: field}
}
func Conflict(code string) *Problem     { return &Problem{Status: http.StatusConflict, Code: code} }
func NotFound() *Problem                { return &Problem{Status: http.StatusNotFound, Code: "not_found"} }
func Forbidden(code string) *Problem    { return &Problem{Status: http.StatusForbidden, Code: code} }
func Unauthorized(code string) *Problem { return &Problem{Status: http.StatusUnauthorized, Code: code} }
func TooMany(code string) *Problem      { return &Problem{Status: http.StatusTooManyRequests, Code: code} }

type Clock func() time.Time

type FormSent struct{ ApplicationID ID }

func (FormSent) EventName() string { return "FormSent" }

type StepFinished struct {
	CaseID, ActorID       ID
	Step, Outcome, Reason string
}

func (StepFinished) EventName() string { return "StepFinished" }

type Scored struct {
	ApplicationID, AssessmentID ID
	PeriodStart                 time.Time
	PovertyLine                 int64
	Facts                       Facts
	DistrictCode                string
}

func (Scored) EventName() string { return "Scored" }

type Recommended struct {
	ApplicationID, ActorID ID
	Recommendation, Reason string
}

func (Recommended) EventName() string { return "Recommended" }

type VisitRecorded struct {
	ApplicationID, SurveyID    ID
	Recommendation, SelectedBy string
}

func (VisitRecorded) EventName() string { return "VisitRecorded" }

type Agreed struct {
	RequestID, ActorID                  ID
	Action, Proposal, Reason            string
	ApplicationID, OverrideID, RubricID *ID
	Round                               int
}

func (Agreed) EventName() string { return "Agreed" }

type Returned struct {
	RequestID, ActorID        ID
	Action                    string
	ApplicationID, OverrideID *ID
	Cancelled                 bool
	Note                      string
}

func (Returned) EventName() string { return "Returned" }

type Decided struct {
	ApplicationID ID
	Result        string
	Round         int
}

func (Decided) EventName() string { return "Decided" }

type Noted struct {
	ApplicationID, ActorID ID
	Action                 string
	Reason                 string
}

func (Noted) EventName() string { return "Noted" }

type OpenRequest struct {
	Action        string
	ApplicationID *ID
	OverrideID    *ID
	RubricID      *ID
	Proposal      string
	Reason        string
	RequestedBy   ID
}

type FormulaActivated struct {
	RubricID, PreviousID ID
}

func (FormulaActivated) EventName() string { return "FormulaActivated" }

type SchoolRegistered struct {
	SchoolID, AdminID ID
}

func (SchoolRegistered) EventName() string { return "SchoolRegistered" }
