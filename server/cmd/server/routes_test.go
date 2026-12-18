package main

import (
	"context"
	"os"
	"slices"
	"sort"
	"testing"

	"schoolaid/internal/platform/config"
	"schoolaid/internal/platform/crypto"
	"schoolaid/internal/platform/files"
	"schoolaid/internal/platform/web"
)

var knownRights = []string{web.Public, web.SignedIn, "APPLICATION_FILL", "APPLICATION_READ", "CASE_CHECK", "NIK_OPEN", "VISIT_RECORD",
	"VISIT_ASSIGN", "SCORE_OVERRIDE", "FORMULA_PROPOSE", "RESULT_PROPOSE", "RESULT_EXPORT", "REPORT_READ", "STUDENT_LIST",
	"PERIOD_MANAGE", "SETTINGS_MANAGE", "WORKFLOW_MANAGE", "ACCESS_MANAGE"}

func buildForTest(t *testing.T) *App {
	t.Helper()
	key, err := os.CreateTemp(t.TempDir(), "key")
	if err != nil {
		t.Fatal(err)
	}
	key.WriteString(crypto.NewMasterHex())
	key.Close()
	master, err := crypto.LoadMaster(key.Name())
	if err != nil {
		t.Fatal(err)
	}
	app, err := Build(context.Background(), config.Config{}, nil, master, files.NewMemory(), false)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestEveryRouteNamesAKnownRight(t *testing.T) {
	app := buildForTest(t)
	rights := app.Server.Rights()
	if len(rights) < 90 {
		t.Fatalf("only %d routes mounted", len(rights))
	}
	var bad []string
	for route, right := range rights {
		if !slices.Contains(knownRights, right) {
			bad = append(bad, route+" -> "+right)
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Fatalf("routes with an unknown right:\n%v", bad)
	}
}

func TestOnlySetupAndSignInAreOpen(t *testing.T) {
	app := buildForTest(t)
	want := []string{"GET /health", "GET /setup", "POST /setup", "GET /schools/{slug}", "POST /auth/login", "POST /auth/first-login", "POST /auth/refresh", "POST /auth/logout"}
	var open []string
	for route, right := range app.Server.Rights() {
		if right == web.Public {
			open = append(open, route)
		}
	}
	sort.Strings(open)
	sort.Strings(want)
	if !slices.Equal(open, want) {
		t.Fatalf("public routes\n got %v\nwant %v", open, want)
	}
}

func TestOpenAPIFileMatchesTheRoutes(t *testing.T) {
	app := buildForTest(t)
	if err := app.checkSpec(); err != nil {
		t.Fatal(err)
	}
	out, err := app.SpecJSON()
	if err != nil {
		t.Fatal(err)
	}
	committed, err := os.ReadFile("../../api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(committed) {
		t.Fatal("api/openapi.json is out of date: run `go run ./cmd/server spec`")
	}
}

func TestEveryJSONRouteWithABodyHasATypedRequest(t *testing.T) {
	app := buildForTest(t)
	if missing := app.Server.RoutesWithoutTypes(); len(missing) > 0 {
		t.Fatalf("routes without types: %v", missing)
	}
}
