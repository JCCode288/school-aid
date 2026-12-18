// Command server starts the program and connects the modules.
//
//	server serve          run the API (and the job workers)
//	server migrate        apply database scripts with the owner login
//	server seed           fill an empty development database with mock data
//	server formula load   propose a formula from a JSON file
//	server regions load   load villages from a CSV file
//	server key new        print a new master key
//	server key relock     lock every key again with a new master key
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"
	_ "time/tzdata" // the container has no zone files; WIB, WITA and WIT must not become UTC

	"schoolaid/internal/platform/config"
	"schoolaid/internal/platform/crypto"
	"schoolaid/internal/platform/db"
	"schoolaid/internal/platform/files"
	"schoolaid/internal/platform/logging"
	"schoolaid/internal/platform/web"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: server serve|migrate|seed|formula|regions|key")
		os.Exit(2)
	}
	cfg, cfgErr := config.Load()
	logging.Setup(cfg.Env)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch os.Args[1] {
	case "serve":
		err = need(cfgErr, func() error { return serve(ctx, cfg) })
	case "migrate":
		err = migrate(ctx, cfg)
	case "seed":
		err = need(cfgErr, func() error { return seed(ctx, cfg, os.Args[2:]) })
	case "formula":
		err = need(cfgErr, func() error { return formulaCommand(ctx, cfg, os.Args[2:]) })
	case "regions":
		err = regionsCommand(ctx, cfg, os.Args[2:])
	case "key":
		err = keyCommand(ctx, cfg, os.Args[2:])
	case "spec":
		err = specCommand(ctx, cfg, os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		slog.Error("stopped", "error", err.Error())
		os.Exit(1)
	}
}

func need(cfgErr error, run func() error) error {
	if cfgErr != nil {
		return cfgErr
	}
	return run()
}

func open(ctx context.Context, cfg config.Config) (*db.Pool, *crypto.Master, *files.S3, error) {
	master, err := crypto.LoadMaster(cfg.MasterKeyFile)
	if err != nil {
		return nil, nil, nil, err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("database: %w", err)
	}
	store := files.NewS3(cfg.S3Endpoint, cfg.S3Region, cfg.S3Bucket, cfg.S3AccessKey, cfg.S3SecretKey)
	return pool, master, store, nil
}

func serve(ctx context.Context, cfg config.Config) error {
	pool, master, store, err := open(ctx, cfg)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := store.EnsureBucket(ctx); err != nil {
		return fmt.Errorf("file storage: %w", err)
	}
	app, err := Build(ctx, cfg, pool, master, store, true)
	if err != nil {
		return err
	}
	defer app.Jobs.Stop(context.Background())
	if err := pool.Unscoped(ctx, app.Identity.CheckMaster); err != nil {
		return err
	}
	if err := app.checkSpec(); err != nil {
		return err
	}
	if err := pool.Unscoped(ctx, func(ctx context.Context) error {
		code, err := app.Identity.PrepareSetup(ctx)
		if code != "" {
			fmt.Printf("\n  This server has no school yet. Open the setup page and enter this code (valid 24 hours):\n\n      %s\n\n", code)
		}
		return err
	}); err != nil {
		return err
	}
	app.serveStatic()

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: app.Server.Echo, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		srv.Shutdown(shut)
	}()
	slog.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env, "version", cfg.AppVersion)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// serveStatic serves the built web app and the map file; the API stays under /api.
func (a *App) serveStatic() {
	e := a.Server.Echo
	if a.cfg.TilesDir != "" {
		e.Static("/tiles", a.cfg.TilesDir)
	}
	if a.cfg.WebDir == "" {
		return
	}
	e.Static("/assets", a.cfg.WebDir+"/assets")
	index := a.cfg.WebDir + "/index.html"
	for _, f := range []string{"/manifest.webmanifest", "/sw.js", "/favicon.svg", "/icon-192.png", "/icon-512.png"} {
		e.File(f, a.cfg.WebDir+f)
	}
	e.GET("/*", func(c echo.Context) error {
		if len(c.Request().URL.Path) >= 4 && c.Request().URL.Path[:4] == "/api" {
			return echo.ErrNotFound
		}
		c.Response().Header().Set("Cache-Control", "no-cache")
		return c.File(index)
	})
}

func health(c echo.Context) error { return web.OK(c, map[string]string{"status": "ok"}) }
