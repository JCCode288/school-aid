// Package logging writes structured logs that can't carry personal data by accident:
// only attribute keys on the allow list are written.
package logging

import (
	"context"
	"log/slog"
	"os"
)

var allowed = map[string]bool{
	"request_id": true,
	"method":     true,
	"route":      true,
	"status":     true,
	"ms":         true,
	"code":       true,
	"error":      true,
	"school":     true,
	"user":       true,
	"job":        true,
	"attempt":    true,
	"version":    true,
	"addr":       true,
	"env":        true,
	"migrations": true,
	"count":      true,
	"step":       true,
	"kind":       true,
}

type handler struct{ slog.Handler }

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		if allowed[a.Key] {
			clean.AddAttrs(a)
		} else {
			clean.AddAttrs(slog.String(a.Key, "[removed]"))
		}
		return true
	})
	return h.Handler.Handle(ctx, clean)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	var keep []slog.Attr
	for _, a := range attrs {
		if allowed[a.Key] {
			keep = append(keep, a)
		}
	}
	return handler{h.Handler.WithAttrs(keep)}
}

func (h handler) WithGroup(name string) slog.Handler { return handler{h.Handler.WithGroup(name)} }

func Setup(env string) {
	var base slog.Handler = slog.NewJSONHandler(os.Stdout, nil)
	if env == "dev" {
		base = slog.NewTextHandler(os.Stdout, nil)
	}
	slog.SetDefault(slog.New(handler{base}))
}
