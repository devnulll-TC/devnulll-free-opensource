package runtime

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"devnulll/internal/database"
	"devnulll/internal/engine"
)

// --- fakes ---

type fakeRunner struct {
	pollErr error
	started chan struct{}
}

func (f *fakeRunner) IsSubscribed(context.Context, []string, int64) (bool, error) { return true, nil }
func (f *fakeRunner) DoHTTP(context.Context, engine.HTTPRequestData) (bool, map[string]string, error) {
	return true, nil, nil
}
func (f *fakeRunner) RunCode(context.Context, string, map[string]string, map[string]string) (bool, error) {
	return true, nil
}
func (f *fakeRunner) RefundStarPayment(context.Context, int64, string) error { return nil }
func (f *fakeRunner) Poll(ctx context.Context, _ *engine.Runner) error {
	if f.started != nil {
		close(f.started)
	}
	if f.pollErr != nil {
		return f.pollErr
	}
	<-ctx.Done()
	return ctx.Err()
}

type fakeTokens map[string]string

func (f fakeTokens) Get(_ context.Context, ref string) (string, error) {
	t, ok := f[ref]
	if !ok {
		return "", fmt.Errorf("no token %q", ref)
	}
	return t, nil
}

// --- helpers ---

func newStore(t *testing.T) *database.Store {
	t.Helper()
	s, err := database.Open(filepath.Join(t.TempDir(), "r.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func insertBot(t *testing.T, s *database.Store, id, tokenRef string) {
	t.Helper()
	bot := &engine.Bot{ID: id, Title: id, TokenRef: tokenRef, StartNode: "s", Nodes: map[string]engine.Node{}}
	if err := s.InsertBot(context.Background(), "proj", bot); err != nil {
		t.Fatalf("insert bot: %v", err)
	}
}

func storedStatus(t *testing.T, s *database.Store, id string) string {
	t.Helper()
	bots, err := s.ListBots(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bots {
		if b.ID == id {
			return b.Status
		}
	}
	t.Fatalf("bot %q not found", id)
	return ""
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}

// --- tests ---

func TestManagerStartStop(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	insertBot(t, s, "bot1", "bot1")
	started := make(chan struct{})
	m := New(s, fakeTokens{"bot1": "tok"}, WithFactory(func(string) (BotRunner, error) {
		return &fakeRunner{started: started}, nil
	}))

	if err := m.Start(ctx, "bot1"); err != nil {
		t.Fatal(err)
	}
	<-started // Poll goroutine actually running
	if m.Status("bot1") != StatusRunning {
		t.Fatalf("status = %q, want running", m.Status("bot1"))
	}
	waitFor(t, func() bool { return storedStatus(t, s, "bot1") == StatusRunning })

	if err := m.Stop("bot1"); err != nil {
		t.Fatal(err)
	}
	if m.Status("bot1") != StatusStopped {
		t.Fatalf("status after stop = %q", m.Status("bot1"))
	}
	if got := storedStatus(t, s, "bot1"); got != StatusStopped {
		t.Fatalf("persisted status = %q, want stopped", got)
	}
}

func TestManagerStartUnknownBot(t *testing.T) {
	m := New(newStore(t), fakeTokens{})
	if err := m.Start(context.Background(), "nope"); err == nil {
		t.Fatal("expected error for unknown bot")
	}
}

func TestManagerStartNoToken(t *testing.T) {
	s := newStore(t)
	insertBot(t, s, "bot1", "") // no token ref
	m := New(s, fakeTokens{})
	if err := m.Start(context.Background(), "bot1"); err == nil {
		t.Fatal("expected error when no token set")
	}
}

func TestManagerDoubleStartIdempotent(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	insertBot(t, s, "bot1", "bot1")
	m := New(s, fakeTokens{"bot1": "tok"}, WithFactory(func(string) (BotRunner, error) {
		return &fakeRunner{}, nil
	}))
	if err := m.Start(ctx, "bot1"); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx, "bot1"); err != nil { // second start is a no-op
		t.Fatal(err)
	}
	if m.Status("bot1") != StatusRunning {
		t.Fatal("expected running after double start")
	}
	_ = m.Stop("bot1")
}

func TestManagerPollErrorSetsErrorStatus(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	insertBot(t, s, "bot1", "bot1")
	m := New(s, fakeTokens{"bot1": "tok"}, WithFactory(func(string) (BotRunner, error) {
		return &fakeRunner{pollErr: errors.New("boom")}, nil
	}))
	if err := m.Start(ctx, "bot1"); err != nil {
		t.Fatal(err)
	}
	// supervise sets the persisted status to "error" once Poll dies on its own
	waitFor(t, func() bool { return storedStatus(t, s, "bot1") == StatusError })
}
