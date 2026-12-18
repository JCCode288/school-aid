// Package jobs runs work after the request with River, stored in PostgreSQL.
// A job is added inside the request's transaction: it runs only if the request is saved.
package jobs

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"schoolaid/internal/platform/db"
)

const schema = "river"

type Runner struct {
	Workers *river.Workers
	insert  *river.Client[*sql.Tx]
	stop    func(context.Context) error
}

func NewWorkers() *river.Workers { return river.NewWorkers() }

// Start opens the insert client on the request pool and, when work is true, the worker client.
func Start(ctx context.Context, pool *db.Pool, workers *river.Workers, work bool) (*Runner, error) {
	ins, err := river.NewClient(riverdatabasesql.New(pool.SQL.DB), &river.Config{Schema: schema, Workers: workers})
	if err != nil {
		return nil, err
	}
	r := &Runner{Workers: workers, insert: ins}
	if !work {
		return r, nil
	}
	wc, err := river.NewClient(riverpgxv5.New(pool.PG), &river.Config{
		Schema: schema, Workers: workers, Logger: slog.Default(),
		Queues: map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 4}},
	})
	if err != nil {
		return nil, err
	}
	if err := wc.Start(ctx); err != nil {
		return nil, err
	}
	r.stop = func(ctx context.Context) error { return wc.Stop(ctx) }
	return r, nil
}

// Add enqueues a job in the current request's transaction.
func (r *Runner) Add(ctx context.Context, args river.JobArgs) error {
	if r == nil {
		return nil
	}
	_, err := r.insert.InsertTx(ctx, db.RawTx(ctx), args, nil)
	return err
}

func (r *Runner) Stop(ctx context.Context) error {
	if r == nil || r.stop == nil {
		return nil
	}
	return r.stop(ctx)
}
