package database

import (
	"context"
	"time"

	"devnulll/internal/engine"
)

// Store records analytics events (engine.EventSink) into the same SQLite store.
var _ engine.EventSink = (*Store)(nil)

// Record stores one analytics event. Best-effort: any error is swallowed so
// analytics never blocks or breaks bot processing. created_at is written as UTC
// RFC3339Nano, which sorts lexically and is safe to compare as a string range.
func (s *Store) Record(ctx context.Context, botID string, ev engine.AnalyticsEvent) {
	_, _ = s.db.ExecContext(ctx,
		`INSERT INTO bot_events (bot_id, user_id, kind, name, amount, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		botID, ev.UserID, ev.Kind, ev.Name, ev.Amount,
		time.Now().UTC().Format(time.RFC3339Nano))
}

// NameCount is a (name, count) aggregate row (e.g. top commands).
type NameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// DayCount is an events-per-day bucket (day = YYYY-MM-DD, UTC).
type DayCount struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

// AnalyticsSummary is the aggregated usage report for a bot over a time window.
// TotalUsers is all-time; the rest are scoped to [from, to).
type AnalyticsSummary struct {
	TotalUsers  int         `json:"total_users"`
	NewUsers    int         `json:"new_users"`
	ActiveUsers int         `json:"active_users"`
	Messages    int         `json:"messages"`
	Commands    int         `json:"commands"`
	Callbacks   int         `json:"callbacks"`
	Payments    int         `json:"payments"`
	RevenueXTR  int         `json:"revenue_xtr"`
	TopCommands []NameCount `json:"top_commands"`
	Daily       []DayCount  `json:"daily"`
}

// Analytics aggregates a bot's recorded events. The window [from, to) is matched
// against created_at; pass a wide window for "all time".
func (s *Store) Analytics(ctx context.Context, botID string, from, to time.Time) (AnalyticsSummary, error) {
	lo := from.UTC().Format(time.RFC3339Nano)
	hi := to.UTC().Format(time.RFC3339Nano)
	var sum AnalyticsSummary

	// All-time distinct users.
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT user_id) FROM bot_events WHERE bot_id=?`, botID).
		Scan(&sum.TotalUsers); err != nil {
		return sum, err
	}

	// Users whose first-ever event falls inside the window.
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM (
		   SELECT user_id, MIN(created_at) AS first_seen
		     FROM bot_events WHERE bot_id=? GROUP BY user_id
		 ) WHERE first_seen>=? AND first_seen<?`, botID, lo, hi).
		Scan(&sum.NewUsers); err != nil {
		return sum, err
	}

	// Distinct users active in the window.
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT user_id) FROM bot_events
		   WHERE bot_id=? AND created_at>=? AND created_at<?`, botID, lo, hi).
		Scan(&sum.ActiveUsers); err != nil {
		return sum, err
	}

	// Per-kind counts and Stars revenue in the window.
	rows, err := s.db.QueryContext(ctx,
		`SELECT kind, COUNT(*), COALESCE(SUM(amount),0) FROM bot_events
		   WHERE bot_id=? AND created_at>=? AND created_at<? GROUP BY kind`, botID, lo, hi)
	if err != nil {
		return sum, err
	}
	for rows.Next() {
		var kind string
		var count, amount int
		if err := rows.Scan(&kind, &count, &amount); err != nil {
			rows.Close()
			return sum, err
		}
		switch kind {
		case engine.EventMessage:
			sum.Messages = count
		case engine.EventCommand:
			sum.Commands = count
		case engine.EventCallback:
			sum.Callbacks = count
		case engine.EventPayment:
			sum.Payments = count
			sum.RevenueXTR = amount
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return sum, err
	}
	rows.Close()

	// Top commands in the window.
	if sum.TopCommands, err = s.nameCounts(ctx,
		`SELECT name, COUNT(*) AS c FROM bot_events
		   WHERE bot_id=? AND kind='command' AND created_at>=? AND created_at<?
		   GROUP BY name ORDER BY c DESC, name LIMIT 10`, botID, lo, hi); err != nil {
		return sum, err
	}

	// Daily activity buckets.
	drows, err := s.db.QueryContext(ctx,
		`SELECT substr(created_at,1,10) AS day, COUNT(*) FROM bot_events
		   WHERE bot_id=? AND created_at>=? AND created_at<?
		   GROUP BY day ORDER BY day`, botID, lo, hi)
	if err != nil {
		return sum, err
	}
	defer drows.Close()
	for drows.Next() {
		var d DayCount
		if err := drows.Scan(&d.Day, &d.Count); err != nil {
			return sum, err
		}
		sum.Daily = append(sum.Daily, d)
	}
	return sum, drows.Err()
}

func (s *Store) nameCounts(ctx context.Context, query string, args ...any) ([]NameCount, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NameCount
	for rows.Next() {
		var nc NameCount
		if err := rows.Scan(&nc.Name, &nc.Count); err != nil {
			return nil, err
		}
		out = append(out, nc)
	}
	return out, rows.Err()
}
