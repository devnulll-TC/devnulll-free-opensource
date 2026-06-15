package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"devnulll/internal/database"
	"devnulll/internal/engine"
)

func newService(t *testing.T) *Service {
	t.Helper()
	store, err := database.Open(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return New(store)
}

func TestAnalytics(t *testing.T) {
	svc := newService(t)
	ctx := context.Background()
	const bot = "b1"
	svc.store.Record(ctx, bot, engine.AnalyticsEvent{UserID: 1, Kind: engine.EventCommand, Name: "/start"})
	svc.store.Record(ctx, bot, engine.AnalyticsEvent{UserID: 2, Kind: engine.EventMessage})

	sum, err := svc.Analytics(ctx, bot, 0) // 0 -> default window
	if err != nil {
		t.Fatalf("analytics: %v", err)
	}
	if sum.TotalUsers != 2 || sum.Commands != 1 || sum.Messages != 1 {
		t.Errorf("summary = %+v, want 2 users / 1 command / 1 message", sum)
	}
}

func TestProjectAndBotCRUD(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	p, err := s.CreateProject(ctx, "Мой проект")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID == "" {
		t.Fatal("empty project id")
	}

	bot, err := s.CreateBot(ctx, p.ID, "Бот")
	if err != nil {
		t.Fatal(err)
	}
	// starter graph must be valid
	if err := engine.Validate(&engine.Config{SchemaVersion: engine.SchemaVersion, Bots: []engine.Bot{bot}}); err != nil {
		t.Fatalf("starter graph invalid: %v", err)
	}

	bots, err := s.ListBots(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bots) != 1 || bots[0].ID != bot.ID || bots[0].Title != "Бот" {
		t.Fatalf("list bots: %+v", bots)
	}

	// delete the bot, then the project
	if err := s.DeleteBot(ctx, bot.ID); err != nil {
		t.Fatal(err)
	}
	if bots, _ := s.ListBots(ctx, p.ID); len(bots) != 0 {
		t.Fatalf("expected no bots after delete, got %+v", bots)
	}
	if err := s.DeleteProject(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if ps, _ := s.ListProjects(ctx); len(ps) != 0 {
		t.Fatalf("expected no projects, got %+v", ps)
	}
}

func TestDeleteProjectCascades(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	p, _ := s.CreateProject(ctx, "P")
	b, _ := s.CreateBot(ctx, p.ID, "B")
	// leave some user state behind
	_ = s.store.Set(ctx, b.ID, 7, engine.UserState{CurrentNodeID: "x", Vars: map[string]string{"a": "1"}})

	if err := s.DeleteProject(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetBot(ctx, b.ID); err == nil {
		t.Fatal("bot should be gone after project delete")
	}
	if _, found, _ := s.store.Get(ctx, b.ID, 7); found {
		t.Fatal("user state should be cascaded away")
	}
}

func TestFreeLimits(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	s.SetLimits(Limits{MaxProjects: 1, MaxBots: 1})

	p, err := s.CreateProject(ctx, "one")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateProject(ctx, "two"); !errors.Is(err, ErrFreeLimit) {
		t.Fatalf("expected ErrFreeLimit on 2nd project, got %v", err)
	}
	if _, err := s.CreateBot(ctx, p.ID, "b1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateBot(ctx, p.ID, "b2"); !errors.Is(err, ErrFreeLimit) {
		t.Fatalf("expected ErrFreeLimit on 2nd bot, got %v", err)
	}
}

func TestSaveGraphRejectsInvalid(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	p, _ := s.CreateProject(ctx, "P")
	bot, _ := s.CreateBot(ctx, p.ID, "B")

	// valid edit persists
	got, _ := s.GetBot(ctx, bot.ID)
	if err := s.SaveGraph(ctx, got); err != nil {
		t.Fatalf("valid save: %v", err)
	}
	// dangling start node -> rejected
	bad := got
	bad.StartNode = "nope"
	if err := s.SaveGraph(ctx, bad); err == nil {
		t.Fatal("expected invalid graph to be rejected")
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	s.SetLimits(Limits{MaxProjects: 5, MaxBots: 5})
	p, _ := s.CreateProject(ctx, "P")
	bot, _ := s.CreateBot(ctx, p.ID, "Оригинал")

	raw, err := s.ExportBot(ctx, bot.ID)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := s.ImportBot(ctx, p.ID, raw)
	if err != nil {
		t.Fatal(err)
	}
	if imported.ID == bot.ID {
		t.Fatal("import must assign a fresh id")
	}
	if imported.Title != "Оригинал" || imported.StartNode != bot.StartNode || len(imported.Nodes) != len(bot.Nodes) {
		t.Fatalf("round-trip mismatch: %+v", imported)
	}
}

func TestGetCatalog(t *testing.T) {
	s := newService(t)
	if len(s.GetCatalog()) == 0 {
		t.Fatal("catalog should not be empty")
	}
}

func TestSandboxSession(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	p, _ := s.CreateProject(ctx, "P")
	bot, _ := s.CreateBot(ctx, p.ID, "B")

	sid, err := s.StartSandbox(ctx, bot.ID)
	if err != nil {
		t.Fatal(err)
	}
	// /start hits the starter graph -> "Hello!"
	eff, err := s.SandboxSend(ctx, sid, SandboxInput{Kind: "command", Command: "/start"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Kind != engine.EffSendMessage || eff[0].Text != "Hello!" {
		t.Fatalf("sandbox /start: %+v", eff)
	}
	// reset and re-run works
	if err := s.SandboxReset(sid); err != nil {
		t.Fatal(err)
	}
	if eff, err := s.SandboxSend(ctx, sid, SandboxInput{Kind: "command", Command: "/start"}); err != nil || len(eff) != 1 {
		t.Fatalf("after reset: %+v (%v)", eff, err)
	}
	// stop -> session gone
	s.StopSandbox(sid)
	if _, err := s.SandboxSend(ctx, sid, SandboxInput{Kind: "command", Command: "/start"}); err == nil {
		t.Fatal("expected error after stop")
	}
}

func TestRuntimeUnavailable(t *testing.T) {
	s := newService(t)
	if err := s.RunBot(context.Background(), "x"); !errors.Is(err, ErrRuntimeUnavailable) {
		t.Fatalf("expected ErrRuntimeUnavailable, got %v", err)
	}
	if st := s.BotStatus("x"); st != "stopped" {
		t.Fatalf("expected stopped, got %q", st)
	}
}
