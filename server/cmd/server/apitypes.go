package main

import (
	"github.com/google/uuid"

	"schoolaid/internal/blocks/approval"
	"schoolaid/internal/blocks/evidence"
	"schoolaid/internal/blocks/identity"
	"schoolaid/internal/blocks/location"
	"schoolaid/internal/caseflow"
	"schoolaid/internal/insight"
	"schoolaid/internal/platform/web"
	"schoolaid/internal/steps/decision"
	"schoolaid/internal/steps/intake"
	"schoolaid/internal/steps/review"
	"schoolaid/internal/steps/scoring"
	"schoolaid/internal/steps/survey"
)

type (
	needed struct {
		Needed bool `json:"needed"`
	}
	idOut struct {
		ID uuid.UUID `json:"id"`
	}
	codeOut struct {
		Code string `json:"code"`
	}
	statusOut struct {
		Status string `json:"status"`
	}
	setupOut struct {
		SchoolID uuid.UUID `json:"school_id"`
		Slug     string    `json:"slug"`
	}
	schoolPublic struct {
		Name     string  `json:"name"`
		Slug     string  `json:"slug"`
		TimeZone string  `json:"time_zone"`
		Phone    *string `json:"phone"`
	}
	loginIn struct {
		School   string `json:"school"`
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	firstLoginIn struct {
		School   string `json:"school"`
		Login    string `json:"login"`
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	passwordIn struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	codeIn struct {
		Code string `json:"code"`
	}
	otpOut struct {
		URL string `json:"otpauth_url"`
	}
	recoveryOut struct {
		Codes []string `json:"recovery_codes"`
	}
	rolesIn struct {
		Roles []string `json:"roles"`
	}
	studentsIn struct {
		Rows []identity.StudentRow `json:"rows"`
	}
	currentOut struct {
		Period caseflow.Period `json:"period"`
		IsOpen bool            `json:"is_open"`
	}
	startIn struct {
		ID       *uuid.UUID `json:"id"`
		PeriodID uuid.UUID  `json:"period_id"`
	}
	queueOut struct {
		Items  []caseflow.QueueRow `json:"items"`
		Counts []caseflow.Count    `json:"counts"`
	}
	mineOut struct {
		Application *intake.View `json:"application"`
	}
	lockOut struct {
		LockVersion int `json:"lock_version"`
	}
	nikIn struct {
		NIK    *string `json:"nik"`
		Reason string  `json:"reason,omitempty"`
	}
	reasonIn struct {
		Reason string `json:"reason"`
	}
	nikOut struct {
		NIK string `json:"nik"`
	}
	consentOut struct {
		Text *intake.ConsentText `json:"text"`
	}
	routeKmIn struct {
		RouteKm *float64 `json:"route_km"`
	}
	voteIn struct {
		Vote string `json:"vote"`
		Note string `json:"note"`
	}
	voteManyIn struct {
		IDs  []uuid.UUID `json:"ids"`
		Vote string      `json:"vote"`
		Note string      `json:"note"`
	}
	approversIn struct {
		Approvers []uuid.UUID `json:"approvers"`
		AllowOwn  bool        `json:"allow_own"`
	}
	confirmIn struct {
		Result string `json:"result"`
		Note   string `json:"note"`
	}
	checkedIn struct {
		Visits []survey.CheckedVisit `json:"visits"`
	}
	pickedOut struct {
		Picked int `json:"picked"`
	}
	visitOut struct {
		Visit *survey.VisitRow `json:"visit"`
	}
	proposalIn struct {
		Result string `json:"result"`
		Reason string `json:"reason"`
	}
	proposalsIn struct {
		Items []decision.Proposal `json:"items"`
	}
	healthOut struct {
		Status string `json:"status"`
	}
)

func items[T any]() web.Items[T] { return web.Items[T]{} }

func routeTypes() map[string]web.RouteType {
	xlsx := "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	return map[string]web.RouteType{
		"GET /health":                              {Out: healthOut{}},
		"GET /setup":                               {Out: needed{}},
		"POST /setup":                              {In: identity.SetupInput{}, Out: setupOut{}, Created: true},
		"GET /schools/{slug}":                      {Out: schoolPublic{}},
		"POST /auth/login":                         {In: loginIn{}, Out: identity.SignedIn{}},
		"POST /auth/first-login":                   {In: firstLoginIn{}, Out: identity.SignedIn{}},
		"POST /auth/refresh":                       {Out: identity.SignedIn{}, NoBody: true},
		"POST /auth/logout":                        {NoBody: true},
		"POST /auth/password":                      {In: passwordIn{}},
		"POST /auth/second-factor":                 {In: codeIn{}},
		"POST /auth/second-factor/setup":           {Out: otpOut{}, NoBody: true},
		"POST /auth/second-factor/confirm":         {In: codeIn{}, Out: recoveryOut{}},
		"GET /me":                                  {Out: identity.Me{}},
		"GET /roles":                               {Out: items[identity.Role]()},
		"GET /users":                               {Out: items[identity.UserRow](), Query: []string{"staff"}},
		"POST /users":                              {In: identity.NewUser{}, Out: identity.IssuedCode{}, Created: true},
		"PATCH /users/{id}":                        {In: identity.UserChange{}},
		"PUT /users/{id}/roles":                    {In: rolesIn{}},
		"POST /users/{id}/first-code":              {Out: identity.IssuedCode{}, Created: true, NoBody: true},
		"GET /students":                            {Out: items[identity.Student]()},
		"POST /students/import":                    {In: studentsIn{}, Out: identity.ImportResult{}},
		"GET /periods":                             {Out: items[caseflow.Period]()},
		"POST /periods":                            {In: caseflow.PeriodInput{}, Out: idOut{}, Created: true},
		"PATCH /periods/{id}":                      {In: caseflow.PeriodInput{}},
		"GET /periods/current":                     {Out: currentOut{}},
		"GET /periods/{id}/form":                   {Out: caseflow.Form{}},
		"POST /applications":                       {In: startIn{}, Out: idOut{}, Created: true},
		"POST /applications/{id}/submit":           {NoBody: true},
		"GET /applications/{id}/status":            {Out: caseflow.Status{}},
		"GET /applications/{id}/history":           {Out: items[caseflow.Event]()},
		"GET /queue":                               {Out: queueOut{}, Query: []string{"period", "status", "q", "sort", "mine", "limit", "offset"}},
		"GET /applications/mine":                   {Out: mineOut{}},
		"GET /applications/{id}":                   {Out: intake.View{}},
		"PUT /applications/{id}":                   {In: intake.SaveInput{}, Out: lockOut{}},
		"POST /applications/{id}/nik-check":        {In: nikIn{}, Out: intake.NIKAnswer{}},
		"PUT /applications/{id}/nik":               {In: nikIn{}, Out: intake.NIKAnswer{}},
		"PUT /applications/{id}/staff-nik":         {In: nikIn{}, Out: intake.NIKAnswer{}},
		"POST /applications/{id}/nik/open":         {In: reasonIn{}, Out: nikOut{}},
		"PUT /applications/{id}/consent":           {In: intake.ConsentInput{}},
		"POST /applications/{id}/withdraw":         {NoBody: true},
		"GET /consent-text":                        {Out: consentOut{}},
		"POST /consent-texts":                      {In: intake.ConsentText{}},
		"GET /evidence-types":                      {Out: items[evidence.Kind]()},
		"POST /evidence-types":                     {In: evidence.Kind{}, Out: codeOut{}, Created: true},
		"PATCH /evidence-types/{code}":             {In: evidence.Kind{}},
		"GET /applications/{id}/documents":         {Out: evidence.Album{}},
		"POST /applications/{id}/documents":        {Upload: true, Out: evidence.Document{}, Created: true},
		"POST /applications/{id}/visit-photos":     {Upload: true, Out: evidence.Document{}, Created: true},
		"PATCH /documents/{id}":                    {In: evidence.Change{}},
		"GET /files/{id}":                          {File: "application/octet-stream", Query: []string{"size"}},
		"GET /regions":                             {Out: items[location.Region](), Query: []string{"parent"}},
		"GET /villages":                            {Out: items[location.Region]()},
		"POST /applications/{id}/readings":         {In: location.ReadingInput{}, Out: idOut{}, Created: true},
		"PUT /applications/{id}/home":              {In: location.HomeInput{}},
		"GET /applications/{id}/location":          {Out: location.View{}},
		"GET /map-config":                          {Out: location.MapConfig{}},
		"POST /applications/{id}/visit-readings":   {In: location.ReadingInput{}, Out: idOut{}, Created: true},
		"PUT /applications/{id}/visit-home":        {In: location.HomeInput{}},
		"PUT /applications/{id}/route-km":          {In: routeKmIn{}},
		"GET /approval-requests":                   {Out: items[approval.Request](), Query: []string{"status", "action", "application"}},
		"POST /approval-requests/{id}/votes":       {In: voteIn{}, Out: statusOut{}},
		"POST /approval-requests/votes":            {In: voteManyIn{}, Out: items[approval.VoteResult]()},
		"GET /workflows":                           {Out: items[approval.Workflow]()},
		"PUT /workflows/{action}":                  {In: approversIn{}},
		"GET /applications/{id}/score":             {Out: scoring.Panel{}},
		"POST /applications/{id}/overrides":        {In: scoring.OverrideInput{}, Out: idOut{}, Created: true},
		"POST /overrides/{id}/revoke":              {NoBody: true},
		"GET /rubrics":                             {Out: items[scoring.Formula]()},
		"POST /rubrics":                            {In: scoring.Formula{}, Out: idOut{}, Created: true},
		"GET /applications/{id}/checks":            {Out: items[review.Check]()},
		"POST /applications/{id}/checks":           {In: review.CheckInput{}},
		"GET /applications/{id}/identity":          {Out: review.IdentityView{}},
		"POST /applications/{id}/identity":         {In: confirmIn{}},
		"POST /applications/{id}/request-revision": {In: review.Correction{}},
		"POST /applications/{id}/recommendation":   {In: review.Choice{}},
		"GET /visits":                              {Out: items[survey.VisitRow](), Query: []string{"open"}},
		"GET /visits/form.xlsx":                    {File: xlsx},
		"POST /visits/checked":                     {In: checkedIn{}, Out: items[survey.CheckedResult]()},
		"POST /visits/random":                      {In: survey.RandomInput{}, Out: pickedOut{}},
		"GET /visits/{id}":                         {Out: survey.VisitPage{}},
		"PUT /visits/{id}":                         {In: survey.Visit{}},
		"POST /applications/{id}/survey":           {In: survey.AssignInput{}},
		"GET /applications/{id}/survey":            {Out: visitOut{}},
		"GET /survey-questions":                    {Out: items[survey.Question](), Query: []string{"all"}},
		"POST /survey-questions":                   {In: survey.Question{}, Out: codeOut{}, Created: true},
		"PATCH /survey-questions/{code}":           {In: survey.Question{}},
		"POST /applications/{id}/proposal":         {In: proposalIn{}},
		"POST /applications/{id}/reopen":           {In: reasonIn{}},
		"GET /periods/{id}/proposals":              {Out: decision.Proposals{}},
		"POST /periods/{id}/proposals":             {In: proposalsIn{}, Out: items[decision.ProposeResult]()},
		"GET /periods/{id}/results":                {Out: items[decision.Result]()},
		"GET /periods/{id}/results.xlsx":           {File: xlsx},
		"GET /periods/{id}/numbers":                {Out: insight.Numbers{}},
	}
}
