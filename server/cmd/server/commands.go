package main

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/lib/pq"
	"github.com/pressly/goose/v3"

	"schoolaid/internal/contract"
	"schoolaid/internal/platform/config"
	"schoolaid/internal/platform/crypto"
	"schoolaid/internal/platform/db"
	"schoolaid/internal/platform/files"
	"schoolaid/internal/steps/scoring"
	"schoolaid/migrations"
)

// migrate applies the scripts with the owner login, then makes sure the server's own login exists
// with only the rights it needs: SET ROLE aid_app per request, and River's job tables.
func migrate(ctx context.Context, cfg config.Config) error {
	if cfg.OwnerDatabaseURL == "" {
		return errors.New("AID_OWNER_DATABASE_URL is required to migrate")
	}
	conn, err := sql.Open("pgx", cfg.OwnerDatabaseURL)
	if err != nil {
		return err
	}
	defer conn.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	if err != nil {
		return err
	}
	results, err := p.Up(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("migrations applied: %d\n", len(results))
	if cfg.ServerDBPassword == "" {
		return errors.New("AID_SERVER_DB_PASSWORD is required to create the server's login")
	}
	stmts := []string{
		`DO $$ BEGIN IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'aid_server') THEN CREATE ROLE aid_server LOGIN NOINHERIT; END IF; END $$`,
		`ALTER ROLE aid_server WITH LOGIN NOINHERIT PASSWORD ` + pq.QuoteLiteral(cfg.ServerDBPassword),
		`GRANT aid_app TO aid_server WITH INHERIT FALSE, SET TRUE`,
		`GRANT aid_jobs TO aid_server WITH INHERIT TRUE, SET FALSE`,
	}
	for _, s := range stmts {
		if _, err := conn.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("server login: %w", err)
		}
	}
	return nil
}

// regionsCommand loads villages and their districts, regencies and provinces from a CSV file.
func regionsCommand(ctx context.Context, cfg config.Config, args []string) error {
	if len(args) != 2 || args[0] != "load" {
		return errors.New("usage: server regions load <file.csv>")
	}
	f, err := os.Open(args[1])
	if err != nil {
		return err
	}
	defer f.Close()
	r := csv.NewReader(f)
	header, err := r.Read()
	if err != nil {
		return err
	}
	col := map[string]int{}
	for i, h := range header {
		col[h] = i
	}
	conn, err := sql.Open("pgx", cfg.OwnerDatabaseURL)
	if err != nil {
		return err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	upsert := func(code, name string) error {
		parent := sql.NullString{}
		if i := strings.LastIndex(code, "."); i > 0 {
			parent = sql.NullString{String: code[:i], Valid: true}
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO region (code, parent_code, name) VALUES ($1, $2, $3)
			ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name`, code, parent, name)
		return err
	}
	n := 0
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		code := rec[col["code"]]
		province := code[:2]
		if err := upsert(province, "Provinsi "+province); err != nil {
			return err
		}
		for _, lv := range [][2]string{{"regency_code", "regency_name"}, {"district_code", "district_name"}, {"code", "name"}} {
			if err := upsert(rec[col[lv[0]]], rec[col[lv[1]]]); err != nil {
				return err
			}
		}
		n++
	}
	fmt.Printf("villages loaded: %d\n", n)
	return tx.Commit()
}

func keyCommand(ctx context.Context, cfg config.Config, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: server key new | server key relock <new-master-key-file>")
	}
	switch args[0] {
	case "new":
		fmt.Println(crypto.NewMasterHex())
		return nil
	case "relock":
		if len(args) != 2 {
			return errors.New("usage: server key relock <new-master-key-file>")
		}
		next, err := crypto.LoadMaster(args[1])
		if err != nil {
			return err
		}
		pool, master, store, err := openOwner(ctx, cfg)
		if err != nil {
			return err
		}
		defer pool.Close()
		app, err := Build(ctx, cfg, pool, master, store, false)
		if err != nil {
			return err
		}
		ctx, unit, err := pool.BeginOwner(ctx)
		if err != nil {
			return err
		}
		defer unit.Rollback()
		n, err := app.Identity.RelockKeys(ctx, next)
		if err != nil {
			return err
		}
		fmt.Printf("keys locked again: %d. Keep the new master key file; the old one no longer opens them.\n", n)
		return unit.Commit()
	}
	return fmt.Errorf("unknown key command %q", args[0])
}

// openOwner connects with the owner login, for commands that span every school.
func openOwner(ctx context.Context, cfg config.Config) (*db.Pool, *crypto.Master, *files.S3, error) {
	owner := cfg
	owner.DatabaseURL = cfg.OwnerDatabaseURL
	return open(ctx, owner)
}

// formulaCommand proposes a formula from a file; the formula workflow's approvers agree to it in the app.
func formulaCommand(ctx context.Context, cfg config.Config, args []string) error {
	fs := flag.NewFlagSet("formula", flag.ContinueOnError)
	school := fs.String("school", "", "school address (slug)")
	by := fs.String("by", "", "login of the assessor who proposes it")
	if len(args) < 2 || args[0] != "load" {
		return errors.New("usage: server formula load <file.json> --school <slug> --by <login>")
	}
	if err := fs.Parse(args[2:]); err != nil {
		return err
	}
	raw, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	var f scoring.Formula
	if err := json.Unmarshal(raw, &f); err != nil {
		return fmt.Errorf("formula file: %w", err)
	}
	pool, master, store, err := open(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	app, err := Build(ctx, cfg, pool, master, store, false)
	if err != nil {
		return err
	}
	return app.asStaff(ctx, *school, *by, func(ctx context.Context, actor contract.Actor) error {
		id, err := app.Scoring.ProposeFormula(ctx, actor, f)
		if err == nil {
			fmt.Printf("formula %s proposed; approve it on the approvals page\n", id)
		}
		return err
	})
}

// asStaff runs fn for one school as one of its staff, for commands.
func (a *App) asStaff(ctx context.Context, slug, login string, fn func(ctx context.Context, actor contract.Actor) error) error {
	return a.Pool.Unscoped(ctx, func(ctx context.Context) error {
		var school, user contract.ID
		if err := db.Tx(ctx).GetContext(ctx, &school, `SELECT id FROM school WHERE slug = $1`, slug); err != nil {
			return fmt.Errorf("school %q: %w", slug, err)
		}
		if err := db.SetSchool(ctx, school); err != nil {
			return err
		}
		if err := db.Tx(ctx).GetContext(ctx, &user, `SELECT id FROM user_account WHERE login = $1`, login); err != nil {
			return fmt.Errorf("user %q: %w", login, err)
		}
		rights, err := a.Identity.RightsOf(ctx, user)
		if err != nil {
			return err
		}
		actor := contract.Actor{UserID: user, SchoolID: school, IsStaff: true, Rights: rights}
		return fn(contract.WithActor(ctx, actor), actor)
	})
}
