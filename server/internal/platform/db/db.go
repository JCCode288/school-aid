// Package db gives every request and job one transaction, limited to one school.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

type Pool struct {
	PG  *pgxpool.Pool
	SQL *sqlx.DB
}

func Open(ctx context.Context, url string) (*Pool, error) {
	pg, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pg.Ping(ctx); err != nil {
		pg.Close()
		return nil, err
	}
	return &Pool{PG: pg, SQL: sqlx.NewDb(stdlib.OpenDBFromPool(pg), "pgx")}, nil
}

func (p *Pool) Close() {
	p.SQL.Close()
	p.PG.Close()
}

// Unit is the transaction of one request or job.
type Unit struct {
	Tx        *sqlx.Tx
	committed bool
	onCommit  []func()
}

type unitKey struct{}

// Begin opens a transaction as aid_app. With a school, rows of other schools stay invisible;
// without one (sign-in lookup, first setup) every school-owned table shows nothing.
func (p *Pool) Begin(ctx context.Context, school *uuid.UUID) (context.Context, *Unit, error) {
	tx, err := p.SQL.BeginTxx(ctx, nil)
	if err != nil {
		return ctx, nil, err
	}
	if _, err := tx.ExecContext(ctx, "SET LOCAL ROLE aid_app"); err != nil {
		tx.Rollback()
		return ctx, nil, err
	}
	u := &Unit{Tx: tx}
	ctx = context.WithValue(ctx, unitKey{}, u)
	if school != nil {
		if err := SetSchool(ctx, *school); err != nil {
			tx.Rollback()
			return ctx, nil, err
		}
	}
	return ctx, u, nil
}

// SetSchool limits the open transaction to one school.
func SetSchool(ctx context.Context, school uuid.UUID) error {
	_, err := Tx(ctx).ExecContext(ctx, "SELECT set_config('app.school_id', $1, true)", school.String())
	return err
}

func (u *Unit) Commit() error {
	if u.committed {
		return nil
	}
	u.committed = true
	if err := u.Tx.Commit(); err != nil {
		return err
	}
	for _, f := range u.onCommit {
		f()
	}
	return nil
}

func (u *Unit) Rollback() {
	if !u.committed {
		u.committed = true
		u.Tx.Rollback()
	}
}

func (u *Unit) Committed() bool { return u.committed }

// Tx returns the transaction of the current request. Calling it outside one is a programming error.
func Tx(ctx context.Context) *sqlx.Tx {
	u, ok := ctx.Value(unitKey{}).(*Unit)
	if !ok {
		panic("db.Tx called outside a transaction")
	}
	return u.Tx
}

// CommitNow commits before a streamed response, so the history row is saved before the bytes leave.
func CommitNow(ctx context.Context) error {
	u, ok := ctx.Value(unitKey{}).(*Unit)
	if !ok {
		return errors.New("no transaction")
	}
	return u.Commit()
}

// AfterCommit runs f once the transaction is saved, for example to start a job worker.
func AfterCommit(ctx context.Context, f func()) {
	u := ctx.Value(unitKey{}).(*Unit)
	u.onCommit = append(u.onCommit, f)
}

// RawTx exposes the database/sql transaction, for River's InsertTx.
func RawTx(ctx context.Context) *sql.Tx { return Tx(ctx).Tx }

// InSchool runs fn in its own transaction for one school. Used by jobs and commands.
func (p *Pool) InSchool(ctx context.Context, school uuid.UUID, fn func(ctx context.Context) error) error {
	return p.run(ctx, &school, fn)
}

// Unscoped runs fn as aid_app with no school set: only setup and sign-in lookups use it.
func (p *Pool) Unscoped(ctx context.Context, fn func(ctx context.Context) error) error {
	return p.run(ctx, nil, fn)
}

func (p *Pool) run(ctx context.Context, school *uuid.UUID, fn func(ctx context.Context) error) error {
	ctx, u, err := p.Begin(ctx, school)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer u.Rollback()
	if err := fn(ctx); err != nil {
		return err
	}
	return u.Commit()
}

// BeginOwner opens a transaction with the login's own rights, for owner commands that span every school.
func (p *Pool) BeginOwner(ctx context.Context) (context.Context, *Unit, error) {
	tx, err := p.SQL.BeginTxx(ctx, nil)
	if err != nil {
		return ctx, nil, err
	}
	u := &Unit{Tx: tx}
	return context.WithValue(ctx, unitKey{}, u), u, nil
}
