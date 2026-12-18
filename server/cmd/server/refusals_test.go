package main

import (
	"context"
	"strings"
	"testing"

	"schoolaid/internal/platform/db"
)

func TestDatabaseRefusesToChangeWhatMustStay(t *testing.T) {
	pool := seededPool(t)
	school := schoolIDs(t, pool)["sma-contoh-1"]
	cases := []struct{ name, statement, want string }{
		{"events are append-only: update", `UPDATE application_event SET school_id = school_id`, "append-only"},
		{"events are append-only: delete", `DELETE FROM application_event`, "append-only"},
		{"documents keep the original: update", `UPDATE document SET sha256 = sha256`, "keeps originals"},
		{"documents keep the original: delete", `DELETE FROM document`, "keeps originals"},
		{"location readings keep the original: update", `UPDATE location_reading SET school_id = school_id`, "keeps originals"},
		{"location readings keep the original: delete", `DELETE FROM location_reading`, "keeps originals"},
		{"overrides are revoked, not deleted", `DELETE FROM score_override`, "revoked, not deleted"},
		{"case features are frozen", `UPDATE case_feature SET school_id = school_id`, "frozen"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := pool.InSchool(context.Background(), school, func(ctx context.Context) error {
				_, err := db.Tx(ctx).ExecContext(ctx, c.statement)
				return err
			})
			if err == nil {
				t.Fatalf("%s was accepted", c.statement)
			}
			if !strings.Contains(err.Error(), c.want) && !strings.Contains(err.Error(), "permission denied") {
				t.Fatalf("refused for another reason:\n got %v\nwant text %q or a missing grant", err, c.want)
			}
		})
	}
}
