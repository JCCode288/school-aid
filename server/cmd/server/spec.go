package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/getkin/kin-openapi/openapi3"

	"schoolaid/api"
	"schoolaid/internal/platform/config"
	"schoolaid/internal/platform/crypto"
	"schoolaid/internal/platform/files"
)

// SpecJSON renders the OpenAPI file from the mounted routes.
func (a *App) SpecJSON() ([]byte, error) {
	b, err := json.MarshalIndent(a.Server.Spec("1"), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// checkSpec refuses to start when the committed OpenAPI file is not the one the routes produce.
func (a *App) checkSpec() error {
	spec, err := openapi3.NewLoader().LoadFromData(api.Spec)
	if err != nil {
		return fmt.Errorf("api/openapi.json: %w", err)
	}
	if err := a.Server.CheckSpec(spec); err != nil {
		return fmt.Errorf("%w\nrun `go run ./cmd/server spec` and commit api/openapi.json", err)
	}
	return nil
}

// specCommand writes api/openapi.json, or with --check fails when it is out of date.
func specCommand(ctx context.Context, cfg config.Config, args []string) error {
	master, _ := crypto.LoadMaster(cfg.MasterKeyFile)
	if master == nil {
		key, _ := os.CreateTemp("", "spec-key")
		key.WriteString(crypto.NewMasterHex())
		key.Close()
		defer os.Remove(key.Name())
		master, _ = crypto.LoadMaster(key.Name())
	}
	app, err := Build(ctx, cfg, nil, master, files.NewMemory(), false)
	if err != nil {
		return err
	}
	out, err := app.SpecJSON()
	if err != nil {
		return err
	}
	if missing := app.Server.RoutesWithoutTypes(); len(missing) > 0 {
		return fmt.Errorf("routes without types: %v", missing)
	}
	if len(args) > 0 && args[0] == "--check" {
		if !bytes.Equal(out, api.Spec) {
			return errors.New("api/openapi.json is out of date: run `go run ./cmd/server spec`")
		}
		return nil
	}
	return os.WriteFile("api/openapi.json", out, 0o644)
}
