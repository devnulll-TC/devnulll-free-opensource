package database

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"devnulll/internal/engine"
)

func TestAnalyticsSummary(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	const bot = "b1"

	rec := func(uid int64, kind, name string, amount int) {
		s.Record(ctx, bot, engine.AnalyticsEvent{UserID: uid, Kind: kind, Name: name, Amount: amount})
	}
	rec(1, engine.EventCommand, "/start", 0)
	rec(1, engine.EventMessage, "", 0)
	rec(2, engine.EventCommand, "/start", 0)
	rec(2, engine.EventCallback, "buy", 0)
	rec(2, engine.EventPayment, "vip", 50)
	rec(3, engine.EventCommand, "/help", 0)
	// An event for a different bot must not leak into b1's stats.
	s.Record(ctx, "other", engine.AnalyticsEvent{UserID: 9, Kind: engine.EventCommand, Name: "/x"})

	from := time.Now().Add(-time.Hour)
	to := time.Now().Add(time.Hour)
	sum, err := s.Analytics(ctx, bot, from, to)
	if err != nil {
		t.Fatal(err)
	}

	checks := []struct {
		name string
		got  int
		want int
	}{
		{"TotalUsers", sum.TotalUsers, 3},
		{"NewUsers", sum.NewUsers, 3},
		{"ActiveUsers", sum.ActiveUsers, 3},
		{"Commands", sum.Commands, 3},
		{"Messages", sum.Messages, 1},
		{"Callbacks", sum.Callbacks, 1},
		{"Payments", sum.Payments, 1},
		{"RevenueXTR", sum.RevenueXTR, 50},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s=%d, want %d", c.name, c.got, c.want)
		}
	}
	if len(sum.TopCommands) == 0 || sum.TopCommands[0].Name != "/start" || sum.TopCommands[0].Count != 2 {
		t.Errorf("TopCommands=%+v, want /start x2 first", sum.TopCommands)
	}
	if len(sum.Daily) != 1 || sum.Daily[0].Count != 6 {
		t.Errorf("Daily=%+v, want a single day with 6 events", sum.Daily)
	}

	// A window entirely in the past keeps TotalUsers (all-time) but zeroes the
	// windowed metrics.
	past, err := s.Analytics(ctx, bot, time.Now().Add(-48*time.Hour), time.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if past.TotalUsers != 3 {
		t.Errorf("past TotalUsers=%d, want 3", past.TotalUsers)
	}
	if past.ActiveUsers != 0 || past.NewUsers != 0 || past.Commands != 0 {
		t.Errorf("past window should be empty, got %+v", past)
	}
}
