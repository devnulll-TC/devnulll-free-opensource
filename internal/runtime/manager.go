// Package runtime is pillar 3: the live bot lifecycle manager. It implements the
// service.Runtime port — start/stop/status of bots — by running one supervised
// botapi long-poll goroutine per bot. One Poll loop per bot serializes that
// bot's updates, which satisfies the engine contract that Runner.Handle is not
// concurrency-safe per (bot,user). Token resolution and the poller are behind
// interfaces, so the manager is testable without a network or real tokens.
package runtime

import (
	"context"
	"fmt"
	"sync"

	"devnulll/internal/engine"
	"devnulll/internal/transport/botapi"
)

// Lifecycle statuses persisted to the bot row.
const (
	StatusRunning = "running"
	StatusStopped = "stopped"
	StatusError   = "error"
)

// BotRunner is both the engine's external-IO boundary and the long-poll loop —
// *botapi.Transport satisfies it. The factory lets tests inject a fake.
type BotRunner interface {
	engine.Services
	Poll(ctx context.Context, r *engine.Runner) error
}

// Factory builds a BotRunner for a token.
type Factory func(token string) (BotRunner, error)

func defaultFactory(token string) (BotRunner, error) { return botapi.New(token), nil }

// Store is the persistence the manager needs (database.Store satisfies it).
type Store interface {
	engine.StateStore
	LoadBot(ctx context.Context, id string) (*engine.Bot, error)
	UpdateBotStatus(ctx context.Context, id, status string) error
}

// TokenGetter resolves a bot's token by its ref (secrets.Store satisfies it).
type TokenGetter interface {
	Get(ctx context.Context, ref string) (string, error)
}

type proc struct {
	cancel context.CancelFunc
	status string
}

// Manager supervises running bots.
type Manager struct {
	store     Store
	tokens    TokenGetter
	newRunner Factory

	mu      sync.Mutex
	running map[string]*proc
}

// Option configures a Manager.
type Option func(*Manager)

// WithFactory overrides the BotRunner factory (tests inject a network-free fake).
func WithFactory(f Factory) Option { return func(m *Manager) { m.newRunner = f } }

func New(store Store, tokens TokenGetter, opts ...Option) *Manager {
	m := &Manager{store: store, tokens: tokens, newRunner: defaultFactory, running: map[string]*proc{}}
	for _, o := range opts {
		o(m)
	}
	return m
}

// Start brings a bot live (idempotent). The bot's lifetime is bound to its own
// context, not the caller's request ctx.
func (m *Manager) Start(ctx context.Context, botID string) error {
	m.mu.Lock()
	if _, ok := m.running[botID]; ok {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()

	bot, err := m.store.LoadBot(ctx, botID)
	if err != nil {
		return err
	}
	if bot.TokenRef == "" {
		return fmt.Errorf("bot %q has no token set", botID)
	}
	token, err := m.tokens.Get(ctx, bot.TokenRef)
	if err != nil {
		return fmt.Errorf("resolve token: %w", err)
	}
	br, err := m.newRunner(token)
	if err != nil {
		return err
	}
	runner := engine.NewRunner(bot, m.store, br)
	if sink, ok := m.store.(engine.EventSink); ok {
		runner.SetEventSink(sink)
	}
	botCtx, cancel := context.WithCancel(context.Background())

	m.mu.Lock()
	if _, ok := m.running[botID]; ok { // lost a concurrent Start race
		m.mu.Unlock()
		cancel()
		return nil
	}
	m.running[botID] = &proc{cancel: cancel, status: StatusRunning}
	m.mu.Unlock()

	_ = m.store.UpdateBotStatus(context.Background(), botID, StatusRunning)
	go m.supervise(botCtx, botID, br, runner)
	return nil
}

func (m *Manager) supervise(ctx context.Context, botID string, br BotRunner, runner *engine.Runner) {
	err := br.Poll(ctx, runner)

	m.mu.Lock()
	_, present := m.running[botID]
	if present {
		delete(m.running, botID)
	}
	m.mu.Unlock()
	if !present {
		return // Stop already cleaned up and set the status
	}
	status := StatusStopped
	if err != nil && ctx.Err() == nil { // Poll died on its own, not via Stop
		status = StatusError
	}
	_ = m.store.UpdateBotStatus(context.Background(), botID, status)
}

// Stop halts a running bot (no-op if not running).
func (m *Manager) Stop(botID string) error {
	m.mu.Lock()
	p, ok := m.running[botID]
	if ok {
		p.cancel()
		delete(m.running, botID)
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	return m.store.UpdateBotStatus(context.Background(), botID, StatusStopped)
}

// Status reports a bot's live status.
func (m *Manager) Status(botID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.running[botID]; ok {
		return p.status
	}
	return StatusStopped
}
