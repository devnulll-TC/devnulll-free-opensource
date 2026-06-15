package bootstrap

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"devnulll/internal/engine"
	"devnulll/internal/runtime"
)

// fakeRunner is a network-free BotRunner whose Poll blocks until cancelled, so
// the wiring can be exercised without touching Telegram.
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

func newApp(t *testing.T, dir string) *App {
	t.Helper()
	app, err := New(Config{
		DBPath:  filepath.Join(dir, "app.db"),
		KeyPath: filepath.Join(dir, "key"),
		Factory: func(string) (runtime.BotRunner, error) { return fakeRunner{}, nil },
	})
	if err != nil {
		t.Fatalf("bootstrap.New: %v", err)
	}
	return app
}

// TestBootstrapWiring exercises the full assembled stack headlessly: CRUD via
// the facade, token storage via secrets, and live start/stop via the runtime.
func TestBootstrapWiring(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	app := newApp(t, dir)

	p, err := app.Service.CreateProject(ctx, "P")
	if err != nil {
		t.Fatal(err)
	}
	bot, err := app.Service.CreateBot(ctx, p.ID, "B")
	if err != nil {
		t.Fatal(err)
	}

	// Token store (secrets) is wired -> SetToken then a live start succeeds.
	if err := app.Service.SetToken(ctx, bot.ID, "123:abc"); err != nil {
		t.Fatal(err)
	}
	if err := app.Service.RunBot(ctx, bot.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for app.Service.BotStatus(bot.ID) != runtime.StatusRunning && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if st := app.Service.BotStatus(bot.ID); st != runtime.StatusRunning {
		t.Fatalf("status = %q, want running", st)
	}

	if err := app.Service.StopBot(bot.ID); err != nil {
		t.Fatal(err)
	}
	if st := app.Service.BotStatus(bot.ID); st != runtime.StatusStopped {
		t.Fatalf("status after stop = %q", st)
	}
	if err := app.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// Reopening the same dir reuses the persisted key and DB: the project is
	// still there (key round-trip and store persistence both wired).
	app2 := newApp(t, dir)
	defer app2.Close()
	ps, err := app2.Service.ListProjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 || ps[0].ID != p.ID {
		t.Fatalf("expected the persisted project after reopen, got %+v", ps)
	}
}
