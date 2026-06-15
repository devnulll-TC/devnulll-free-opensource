package service

import "context"

// Runtime is the live bot lifecycle port. Its implementation is pillar 3 (the
// Runtime Manager: token store, per-bot supervised Poll loops with per-user
// serialization — see the engine contract in SCOPE). The service only holds the
// port so the facade surface is stable before pillar 3 lands.
type Runtime interface {
	Start(ctx context.Context, botID string) error
	Stop(botID string) error
	Status(botID string) string // running | stopped | error
}

// SetRuntime wires the live runtime (pillar 3).
func (s *Service) SetRuntime(rt Runtime) { s.runtime = rt }

// RunBot starts a bot live. Returns ErrRuntimeUnavailable until pillar 3 wires a Runtime.
func (s *Service) RunBot(ctx context.Context, botID string) error {
	if s.runtime == nil {
		return ErrRuntimeUnavailable
	}
	return s.runtime.Start(ctx, botID)
}

// StopBot stops a live bot.
func (s *Service) StopBot(botID string) error {
	if s.runtime == nil {
		return ErrRuntimeUnavailable
	}
	return s.runtime.Stop(botID)
}

// BotStatus reports a bot's live status ("stopped" when no runtime is wired).
func (s *Service) BotStatus(botID string) string {
	if s.runtime == nil {
		return "stopped"
	}
	return s.runtime.Status(botID)
}
