package engine

import "context"

// Analytics event kinds recorded for bot-usage statistics.
const (
	EventMessage  = "message"
	EventCommand  = "command"
	EventCallback = "callback"
	EventPayment  = "payment"
)

// AnalyticsEvent is one recorded interaction between a user and a bot. It is
// deliberately minimal and PII-light: only the Telegram user id, the kind of
// interaction, an optional name (command text / callback data / payment payload)
// and, for payments, the amount in Stars (XTR).
type AnalyticsEvent struct {
	UserID int64
	Kind   string
	Name   string
	Amount int
}

// EventSink records analytics events. Implementations must be safe for concurrent
// use and best-effort: recording must never block or fail bot processing.
type EventSink interface {
	Record(ctx context.Context, botID string, ev AnalyticsEvent)
}

// eventFor maps an update to the analytics event to record. ok is false for
// service updates (my_chat_member, group events, pre_checkout) that are not
// user-facing interactions and should not count toward usage stats.
func eventFor(u Update) (AnalyticsEvent, bool) {
	switch u.Kind {
	case UpdateCommand:
		return AnalyticsEvent{UserID: u.UserID, Kind: EventCommand, Name: u.Command}, true
	case UpdateCallback:
		return AnalyticsEvent{UserID: u.UserID, Kind: EventCallback, Name: u.Callback}, true
	case UpdateSuccessfulPayment:
		return AnalyticsEvent{UserID: u.UserID, Kind: EventPayment, Name: u.PaymentPayload, Amount: u.PaymentAmount}, true
	case UpdateMessage:
		return AnalyticsEvent{UserID: u.UserID, Kind: EventMessage}, true
	default:
		return AnalyticsEvent{}, false
	}
}
