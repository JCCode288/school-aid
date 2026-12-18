package main

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"

	"schoolaid/internal/platform/db"
)

func seededPool(t *testing.T) *db.Pool {
	t.Helper()
	url := os.Getenv("AID_DATABASE_URL")
	if url == "" {
		t.Skip("AID_DATABASE_URL is not set: needs the seeded development database")
	}
	pool, err := db.Open(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func schoolIDs(t *testing.T, pool *db.Pool) map[string]uuid.UUID {
	t.Helper()
	ids := map[string]uuid.UUID{}
	err := pool.Unscoped(context.Background(), func(ctx context.Context) error {
		rows, err := db.Tx(ctx).QueryxContext(ctx, `SELECT slug, id FROM school`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var slug string
			var id uuid.UUID
			if err := rows.Scan(&slug, &id); err != nil {
				return err
			}
			ids[slug] = id
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func countIn(t *testing.T, pool *db.Pool, school uuid.UUID, query string, args ...any) int {
	t.Helper()
	var n int
	err := pool.InSchool(context.Background(), school, func(ctx context.Context) error {
		return db.Tx(ctx).GetContext(ctx, &n, query, args...)
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSchoolASeesOnlySchoolA(t *testing.T) {
	pool := seededPool(t)
	ids := schoolIDs(t, pool)
	a, b := ids["sma-contoh-1"], ids["smk-contoh-2"]
	if a == uuid.Nil || b == uuid.Nil {
		t.Skip("the two mock schools are not seeded")
	}
	for _, table := range []string{"student", "application", "document", "user_account", "aid_period", "survey_question", "evidence_type", "approval_workflow", "encryption_key"} {
		onlyOwn := countIn(t, pool, a, "SELECT count(*) FROM "+table+" WHERE school_id <> $1", a)
		if onlyOwn != 0 {
			t.Errorf("%s: school A sees %d rows of another school", table, onlyOwn)
		}
		if countIn(t, pool, a, "SELECT count(*) FROM "+table) == 0 {
			t.Errorf("%s: school A sees nothing of its own", table)
		}
	}
	var bStudent uuid.UUID
	if err := pool.InSchool(context.Background(), b, func(ctx context.Context) error {
		return db.Tx(ctx).GetContext(ctx, &bStudent, `SELECT id FROM student LIMIT 1`)
	}); err != nil {
		t.Fatal(err)
	}
	if n := countIn(t, pool, a, `SELECT count(*) FROM student WHERE id = $1`, bStudent); n != 0 {
		t.Errorf("school A reads a student of school B")
	}
}

func TestWritingAsSchoolACannotTouchSchoolB(t *testing.T) {
	pool := seededPool(t)
	ids := schoolIDs(t, pool)
	a, b := ids["sma-contoh-1"], ids["smk-contoh-2"]
	if a == uuid.Nil || b == uuid.Nil {
		t.Skip("the two mock schools are not seeded")
	}
	err := pool.InSchool(context.Background(), a, func(ctx context.Context) error {
		_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO survey_question (school_id, code, label, kind) VALUES ($1, 'LEAK', 'x', 'TEXT')`, b)
		return err
	})
	if err == nil {
		t.Fatal("a row for school B was written as school A")
	}
	res := countIn(t, pool, b, `SELECT count(*) FROM survey_question WHERE code = 'LEAK'`)
	if res != 0 {
		t.Fatal("the row exists in school B")
	}
}

func TestWithoutASchoolNothingIsVisible(t *testing.T) {
	pool := seededPool(t)
	var n int
	err := pool.Unscoped(context.Background(), func(ctx context.Context) error {
		return db.Tx(ctx).GetContext(ctx, &n, `SELECT (SELECT count(*) FROM student) + (SELECT count(*) FROM application) + (SELECT count(*) FROM document)`)
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d rows visible with no school set", n)
	}
}

func TestTheServerLoginCannotWriteRoles(t *testing.T) {
	pool := seededPool(t)
	ids := schoolIDs(t, pool)
	a := ids["sma-contoh-1"]
	if a == uuid.Nil {
		t.Skip("the mock school is not seeded")
	}
	err := pool.InSchool(context.Background(), a, func(ctx context.Context) error {
		_, err := db.Tx(ctx).ExecContext(ctx, `INSERT INTO role (school_id, code, label, kind) VALUES ($1, 'KEPALA_SEKOLAH', 'x', 'STAFF')`, a)
		return err
	})
	if err == nil {
		t.Fatal("the server's login created a role")
	}
}
