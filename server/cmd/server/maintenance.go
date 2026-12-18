package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"schoolaid/internal/platform/db"
)

const (
	maintenanceEvery = time.Hour
	orphanGrace      = 24 * time.Hour
)

func (a *App) maintain(ctx context.Context, pool *db.Pool) {
	run := func() {
		if err := a.cleanUp(ctx, pool); err != nil {
			slog.Error("maintenance failed", "error", err)
		}
	}
	run()
	tick := time.NewTicker(maintenanceEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			run()
		}
	}
}

func (a *App) cleanUp(ctx context.Context, pool *db.Pool) error {
	var schools []uuid.UUID
	if err := pool.Unscoped(ctx, func(ctx context.Context) error {
		return db.Tx(ctx).SelectContext(ctx, &schools, `SELECT id FROM school`)
	}); err != nil {
		return err
	}
	for _, school := range schools {
		err := pool.InSchool(ctx, school, func(ctx context.Context) error {
			attempts, err := a.Identity.PurgeAttempts(ctx)
			if err != nil {
				return err
			}
			orphans, err := a.Evidence.SweepOrphans(ctx, school, time.Now().Add(-orphanGrace))
			if err != nil {
				return err
			}
			if attempts+int64(orphans) > 0 {
				slog.Info("maintenance", "school", school, "attempts_removed", attempts, "orphan_files_removed", orphans)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
