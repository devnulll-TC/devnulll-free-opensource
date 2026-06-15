package service

import (
	"context"
	"fmt"
	"sync"

	"devnulll/internal/engine"
	"devnulll/internal/transport/sandbox"
)

// sandboxUserID is the single simulated user for a sandbox session.
const sandboxUserID = 1

// sandboxSession is one offline test run of a bot. Its mu serializes calls so
// the engine's per-user state (which is read-modify-write and NOT concurrency
// safe — see SCOPE engine contract) is never raced.
type sandboxSession struct {
	bot *engine.Bot
	sb  *sandbox.Sandbox
	mu  sync.Mutex
}

// SandboxInput is a tagged simulated user action (UI chat simulator).
type SandboxInput struct {
	Kind       string `json:"kind"` // command | text | callback | webapp | pay
	Command    string `json:"command,omitempty"`
	Text       string `json:"text,omitempty"`
	Callback   string `json:"callback,omitempty"`
	WebAppData string `json:"web_app_data,omitempty"`
	Payload    string `json:"payload,omitempty"` // pay: invoice payload being "paid"
	Amount     int    `json:"amount,omitempty"`  // pay: amount in XTR
}

// StartSandbox spins up an offline session for a bot (throwaway in-memory state)
// and returns its session id.
func (s *Service) StartSandbox(ctx context.Context, botID string) (string, error) {
	b, err := s.store.LoadBot(ctx, botID)
	if err != nil {
		return "", err
	}
	sid := newID()
	s.mu.Lock()
	s.sandboxes[sid] = &sandboxSession{bot: b, sb: sandbox.New(b, engine.NewMemStore())}
	s.mu.Unlock()
	return sid, nil
}

// SandboxSend feeds one simulated action and returns the effects it produced.
func (s *Service) SandboxSend(ctx context.Context, sid string, in SandboxInput) ([]engine.Effect, error) {
	ss, err := s.session(sid)
	if err != nil {
		return nil, err
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	switch in.Kind {
	case "command":
		return ss.sb.Command(ctx, sandboxUserID, in.Command, nil)
	case "text":
		return ss.sb.Text(ctx, sandboxUserID, in.Text, nil)
	case "callback":
		return ss.sb.Click(ctx, sandboxUserID, in.Callback, nil)
	case "webapp":
		return ss.sb.WebAppData(ctx, sandboxUserID, in.WebAppData, nil)
	case "pay":
		return ss.sb.Pay(ctx, sandboxUserID, in.Payload, in.Amount, nil)
	default:
		return nil, fmt.Errorf("unknown sandbox input kind %q", in.Kind)
	}
}

// SandboxReset clears the session's user state (fresh chat), keeping the bot.
func (s *Service) SandboxReset(sid string) error {
	ss, err := s.session(sid)
	if err != nil {
		return err
	}
	ss.mu.Lock()
	ss.sb = sandbox.New(ss.bot, engine.NewMemStore())
	ss.mu.Unlock()
	return nil
}

// StopSandbox discards a session.
func (s *Service) StopSandbox(sid string) {
	s.mu.Lock()
	delete(s.sandboxes, sid)
	s.mu.Unlock()
}

func (s *Service) session(sid string) (*sandboxSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.sandboxes[sid]
	if !ok {
		return nil, fmt.Errorf("sandbox session %q not found", sid)
	}
	return ss, nil
}
