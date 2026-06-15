package service

import (
	"context"
	"testing"
	"time"

	"devnulll/internal/engine"
	"devnulll/internal/runtime"
	"devnulll/internal/secrets"
)

// fakeRunner is a network-free BotRunner whose Poll blocks until cancelled.
type fakeRunner struct{}

func (fakeRunner) IsSubscribed(context.Context, []string, int64) (bool, error) { return true, nil }
func (fakeRunner) DoHTTP(context.Context, engine.HTTPRequestData) (bool, map[string]string, error) {
	return true, nil, nil
}
func (fakeRunner) RunCode(context.Context, string, map[string]string, map[string]string) (bool, error) {
	return true, nil
}
func (fakeRunner) RefundStarPayment(context.Context, int64, string) error { return nil }
func (fakeRunner) Poll(ctx context.Context, _ *engine.Runner) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestServiceRuntimeIntegration(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	var key [32]byte
	key[1] = 9
	ts := secrets.NewStore(s.store, key) // satisfies TokenStore and runtime.TokenGetter
	s.SetTokens(ts)
	mgr := runtime.New(s.store, ts, runtime.WithFactory(func(string) (runtime.BotRunner, error) {
		return fakeRunner{}, nil
	}))
	s.SetRuntime(mgr)

	p, _ := s.CreateProject(ctx, "P")
	bot, _ := s.CreateBot(ctx, p.ID, "B")

	// no token yet -> Start fails
	if err := s.RunBot(ctx, bot.ID); err == nil {
		t.Fatal("expected error running a bot without a token")
	}

	if err := s.SetToken(ctx, bot.ID, "123:abc"); err != nil {
		t.Fatal(err)
	}
	if err := s.RunBot(ctx, bot.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for s.BotStatus(bot.ID) != "running" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if st := s.BotStatus(bot.ID); st != "running" {
		t.Fatalf("status = %q, want running", st)
	}

	if err := s.StopBot(bot.ID); err != nil {
		t.Fatal(err)
	}
	if st := s.BotStatus(bot.ID); st != "stopped" {
		t.Fatalf("status after stop = %q", st)
	}
}

// TestSaveGraphPreservesToken guards the wedge regression: the graph editor
// rebuilds the bot WITHOUT the backend-owned token ref, so a graph save must not
// wipe an attached token (otherwise Run fails with "has no token set").
func TestSaveGraphPreservesToken(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	var key [32]byte
	key[1] = 7
	s.SetTokens(secrets.NewStore(s.store, key))

	p, _ := s.CreateProject(ctx, "P")
	bot, _ := s.CreateBot(ctx, p.ID, "B")
	if err := s.SetToken(ctx, bot.ID, "123:abc"); err != nil {
		t.Fatal(err)
	}

	// Simulate the editor save: token ref (and username) dropped by toBot().
	edited := bot
	edited.TokenRef = ""
	edited.Username = ""
	if err := s.SaveGraph(ctx, edited); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetBot(ctx, bot.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.TokenRef == "" {
		t.Fatal("SaveGraph wiped the token ref — Run would fail with 'has no token set'")
	}
}
