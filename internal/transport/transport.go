// Package transport connects the pure engine to the outside world. The engine
// produces Effects and consumes Updates; a Sender executes Effects. The offline
// sandbox and the real Bot API are two implementations of the same boundary, so
// switching between them requires no engine changes.
package transport

import (
	"context"

	"devnulll/internal/engine"
)

// Sender executes one outbound effect, returning the resulting message id where
// applicable (e.g. send_message) so later edits/deletes can target it.
type Sender interface {
	Send(ctx context.Context, eff engine.Effect) (messageID int64, err error)
}

// Dispatch runs one update through the runner and sends every produced effect.
// This wiring is shared by all transports.
func Dispatch(ctx context.Context, r *engine.Runner, s Sender, u engine.Update) ([]engine.Effect, error) {
	effects, err := r.Handle(ctx, u)
	if err != nil {
		return nil, err
	}
	for _, eff := range effects {
		if _, err := s.Send(ctx, eff); err != nil {
			return effects, err
		}
	}
	return effects, nil
}
