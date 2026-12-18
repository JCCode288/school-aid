package events

import (
	"context"

	"schoolaid/internal/contract"
)

type Bus struct {
	handlers map[string][]func(ctx context.Context, e contract.Event) error
}

func New() *Bus { return &Bus{handlers: map[string][]func(context.Context, contract.Event) error{}} }

func (b *Bus) Subscribe(name string, handle func(ctx context.Context, e contract.Event) error) {
	b.handlers[name] = append(b.handlers[name], handle)
}

func (b *Bus) Publish(ctx context.Context, e contract.Event) error {
	for _, h := range b.handlers[e.EventName()] {
		if err := h(ctx, e); err != nil {
			return err
		}
	}
	return nil
}
