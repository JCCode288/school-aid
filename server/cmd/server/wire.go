package main

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"schoolaid/internal/blocks/approval"
	"schoolaid/internal/blocks/evidence"
	"schoolaid/internal/blocks/identity"
	"schoolaid/internal/blocks/location"
	"schoolaid/internal/caseflow"
	"schoolaid/internal/insight"
	"schoolaid/internal/platform/config"
	"schoolaid/internal/platform/crypto"
	"schoolaid/internal/platform/db"
	"schoolaid/internal/platform/events"
	"schoolaid/internal/platform/files"
	"schoolaid/internal/platform/jobs"
	"schoolaid/internal/platform/web"
	"schoolaid/internal/steps/decision"
	"schoolaid/internal/steps/intake"
	"schoolaid/internal/steps/review"
	"schoolaid/internal/steps/scoring"
	"schoolaid/internal/steps/survey"
)

// App is every module, connected. Only this package knows them all.
type App struct {
	Pool     *db.Pool
	Bus      *events.Bus
	Tokens   *web.Tokens
	Identity *identity.Service
	Intake   *intake.Service
	Evidence *evidence.Service
	Location *location.Service
	Approval *approval.Service
	Scoring  *scoring.Service
	Review   *review.Service
	Survey   *survey.Service
	Decision *decision.Service
	Insight  *insight.Service
	Flow     *caseflow.Service
	Jobs     *jobs.Runner
	Files    files.Store
	Server   *web.Server
	cfg      config.Config
}

func clock() time.Time { return time.Now() }

// Build connects the modules. With work true, this process also works background jobs.
func Build(ctx context.Context, cfg config.Config, pool *db.Pool, master *crypto.Master, store files.Store, work bool) (*App, error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &evidence.PreviewWorker{Pool: pool, Files: store})
	var runner *jobs.Runner
	if pool != nil {
		var err error
		if runner, err = jobs.Start(ctx, pool, workers, work); err != nil {
			return nil, err
		}
	}
	a := &App{Pool: pool, Bus: events.New(), Jobs: runner, Files: store, cfg: cfg}
	a.Tokens = web.NewTokens(master.Derive("sign-in-token"))
	a.Identity = identity.NewService(identity.NewStore(pool), master, a.Tokens, a.Bus, clock, cfg.SkipSecondFactor)
	a.Evidence = evidence.NewService(store, runner, a.Bus)
	a.Location = location.NewService()
	a.Approval = approval.NewService(a.Bus)
	a.Intake = intake.NewService(intakeIdentity{a.Identity}, a.Bus)
	a.Scoring = scoring.NewService(a.Location, a.Approval, a.Bus)
	a.Review = review.NewService(a.Evidence, a.Bus)
	a.Survey = survey.NewService(a.Location, a.Bus, clock)
	a.Decision = decision.NewService(a.Approval, a.Bus)
	a.Insight = insight.NewService(a.Bus)
	a.Flow = caseflow.New(a.Intake, formParts{a.Evidence, a.Intake}, a.Scoring, a.Bus, clock, cfg.AppVersion,
		a.Scoring, a.Review, a.Survey, a.Decision)

	a.Server = web.New(pool, a.Tokens, a.Identity)
	a.Server.Mount(identity.NewHandler(a.Identity, cfg.SecureCookies()).Routes()...)
	a.Server.Mount(caseflow.NewHandler(a.Flow).Routes()...)
	a.Server.Mount(intake.NewHandler(a.Intake).Routes()...)
	a.Server.Mount(evidence.NewHandler(a.Evidence).Routes()...)
	a.Server.Mount(location.NewHandler(a.Location).Routes()...)
	a.Server.Mount(approval.NewHandler(a.Approval).Routes()...)
	a.Server.Mount(scoring.NewHandler(a.Scoring).Routes()...)
	a.Server.Mount(review.NewHandler(a.Review).Routes()...)
	a.Server.Mount(survey.NewHandler(a.Survey).Routes()...)
	a.Server.Mount(decision.NewHandler(a.Decision).Routes()...)
	a.Server.Mount(a.Insight.Routes()...)
	a.Server.Mount(web.Route{Method: "GET", Path: "/health", Right: web.Public, Handle: health})
	return a, nil
}

// intakeIdentity adapts the identity block to what Intake declared it needs.
type intakeIdentity struct{ *identity.Service }

func (i intakeIdentity) StudentOf(ctx context.Context, user uuid.UUID) (intake.StudentRef, error) {
	s, err := i.Service.StudentOf(ctx, user)
	return intake.StudentRef{ID: s.ID, FullName: s.FullName}, err
}

// formParts gives Case flow the kinds of evidence and the consent wording of a period's form.
type formParts struct {
	evidence *evidence.Service
	intake   *intake.Service
}

func (f formParts) Kinds(ctx context.Context, required []string) (any, error) { return f.evidence.Kinds(ctx, required) }
func (f formParts) ConsentText(ctx context.Context) (any, error)              { return f.intake.ConsentText(ctx) }
