package service

import (
	"context"
	"time"

	"devnulll/internal/database"
)

// AnalyticsSummary is the aggregated bot-usage report. It aliases the store type
// so the desktop binds a single shape regardless of layer.
type AnalyticsSummary = database.AnalyticsSummary

// Analytics returns usage statistics for a locally-stored bot over the last
// `days` days (UTC, default 30), aggregated from events the running bot records
// in its own database.
func (s *Service) Analytics(ctx context.Context, botID string, days int) (AnalyticsSummary, error) {
	if days <= 0 {
		days = 30
	}
	to := time.Now().UTC()
	from := to.AddDate(0, 0, -days)
	return s.store.Analytics(ctx, botID, from, to)
}
