// Package sandbox is an offline transport: it runs a bot fully in-process with
// no Telegram connection. It implements engine.Services and transport.Sender,
// recording bot output so a UI chat simulator (or tests) can display it. This
// powers the Free "test locally" experience.
package sandbox

import (
	"context"
	"net/http"
	"sync"
	"time"

	"devnulll/internal/codebox"
	"devnulll/internal/engine"
	"devnulll/internal/transport"
)

// Sandbox satisfies the same boundary as the real Bot API transport.
var (
	_ engine.Services  = (*Sandbox)(nil)
	_ transport.Sender = (*Sandbox)(nil)
)

type Sandbox struct {
	runner     *engine.Runner
	httpClient *http.Client

	mu         sync.Mutex
	subscribed bool
	out        []engine.Effect
	refunds    []string // charge ids "refunded" offline
}

// New builds a sandbox for the given bot. The state store is usually an
// engine.MemStore for throwaway local sessions.
func New(bot *engine.Bot, store engine.StateStore) *Sandbox {
	s := &Sandbox{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		subscribed: true,
	}
	s.runner = engine.NewRunner(bot, store, s)
	return s
}

// SetSubscribed toggles the simulated forced-subscription result.
func (s *Sandbox) SetSubscribed(b bool) {
	s.mu.Lock()
	s.subscribed = b
	s.mu.Unlock()
}

// Out returns a copy of everything the bot has sent so far.
func (s *Sandbox) Out() []engine.Effect {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]engine.Effect, len(s.out))
	copy(cp, s.out)
	return cp
}

// --- transport.Sender ---

func (s *Sandbox) Send(ctx context.Context, eff engine.Effect) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.out = append(s.out, eff)
	return int64(len(s.out)), nil // fake monotonic message id
}

// --- engine.Services ---

func (s *Sandbox) IsSubscribed(ctx context.Context, channels []string, userID int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.subscribed, nil
}

func (s *Sandbox) DoHTTP(ctx context.Context, req engine.HTTPRequestData) (bool, map[string]string, error) {
	return transport.DoHTTP(ctx, s.httpClient, req)
}

func (s *Sandbox) RunCode(ctx context.Context, src string, vars, user map[string]string) (bool, error) {
	return codebox.Run(ctx, src, vars, user, codebox.DefaultTimeout)
}

// RefundStarPayment always succeeds offline; the refunded charge ids are kept
// so tests (and the UI, if it ever wants to) can observe them.
func (s *Sandbox) RefundStarPayment(ctx context.Context, userID int64, chargeID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refunds = append(s.refunds, chargeID)
	return nil
}

// --- driving the sandbox (UI simulator / tests) ---

// Feed runs one update through the bot and returns the effects it produced.
func (s *Sandbox) Feed(ctx context.Context, u engine.Update) ([]engine.Effect, error) {
	if u.ChatID == 0 {
		u.ChatID = u.UserID
	}
	return transport.Dispatch(ctx, s.runner, s, u)
}

func (s *Sandbox) Command(ctx context.Context, userID int64, cmd string, userCtx map[string]string) ([]engine.Effect, error) {
	return s.Feed(ctx, engine.Update{UserID: userID, Kind: engine.UpdateCommand, Command: cmd, UserCtx: userCtx})
}

func (s *Sandbox) Text(ctx context.Context, userID int64, text string, userCtx map[string]string) ([]engine.Effect, error) {
	return s.Feed(ctx, engine.Update{UserID: userID, Kind: engine.UpdateMessage, Text: text, UserCtx: userCtx})
}

func (s *Sandbox) Click(ctx context.Context, userID int64, callback string, userCtx map[string]string) ([]engine.Effect, error) {
	return s.Feed(ctx, engine.Update{UserID: userID, Kind: engine.UpdateCallback, Callback: callback, UserCtx: userCtx})
}

// WebAppData simulates a Mini App sending data back to the bot.
func (s *Sandbox) WebAppData(ctx context.Context, userID int64, data string, userCtx map[string]string) ([]engine.Effect, error) {
	return s.Feed(ctx, engine.Update{UserID: userID, Kind: engine.UpdateWebAppData, WebAppData: data, UserCtx: userCtx})
}

// Pay simulates a successful payment (advances a waiting stars_invoice or fires
// a trigger_payment). chargeID may be empty in the simulator.
func (s *Sandbox) Pay(ctx context.Context, userID int64, payload string, amount int, userCtx map[string]string) ([]engine.Effect, error) {
	return s.Feed(ctx, engine.Update{
		UserID: userID, Kind: engine.UpdateSuccessfulPayment,
		PaymentPayload: payload, PaymentAmount: amount, PaymentCurrency: "XTR", UserCtx: userCtx,
	})
}
