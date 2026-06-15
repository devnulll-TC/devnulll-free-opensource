package engine

import (
	"context"
	"testing"
)

type captureSink struct {
	botIDs []string
	events []AnalyticsEvent
}

func (c *captureSink) Record(ctx context.Context, botID string, ev AnalyticsEvent) {
	c.botIDs = append(c.botIDs, botID)
	c.events = append(c.events, ev)
}

func TestEventFor(t *testing.T) {
	cases := []struct {
		u      Update
		wantOK bool
		want   AnalyticsEvent
	}{
		{Update{UserID: 1, Kind: UpdateCommand, Command: "/start"}, true, AnalyticsEvent{UserID: 1, Kind: EventCommand, Name: "/start"}},
		{Update{UserID: 2, Kind: UpdateCallback, Callback: "buy"}, true, AnalyticsEvent{UserID: 2, Kind: EventCallback, Name: "buy"}},
		{Update{UserID: 3, Kind: UpdateMessage, Text: "hi"}, true, AnalyticsEvent{UserID: 3, Kind: EventMessage}},
		{Update{UserID: 4, Kind: UpdateSuccessfulPayment, PaymentPayload: "vip", PaymentAmount: 50}, true, AnalyticsEvent{UserID: 4, Kind: EventPayment, Name: "vip", Amount: 50}},
		{Update{UserID: 5, Kind: UpdateMyChatMember, MemberStatus: "blocked"}, false, AnalyticsEvent{}},
		{Update{UserID: 6, Kind: UpdatePreCheckout, PreCheckoutID: "p"}, false, AnalyticsEvent{}},
	}
	for _, c := range cases {
		got, ok := eventFor(c.u)
		if ok != c.wantOK || got != c.want {
			t.Errorf("eventFor(%s) = %+v,%v; want %+v,%v", c.u.Kind, got, ok, c.want, c.wantOK)
		}
	}
}

func TestRunnerEmitsEvents(t *testing.T) {
	bot := sampleBot()
	sink := &captureSink{}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	r.SetEventSink(sink)
	ctx := context.Background()

	if _, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/start", UserCtx: map[string]string{"first_name": "X"}}); err != nil {
		t.Fatal(err)
	}
	// A pre_checkout returns early and must NOT be recorded as an interaction.
	if _, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdatePreCheckout, PreCheckoutID: "pc1"}); err != nil {
		t.Fatal(err)
	}

	if len(sink.events) != 1 {
		t.Fatalf("recorded %d events, want 1: %+v", len(sink.events), sink.events)
	}
	if sink.botIDs[0] != "bot_test" || sink.events[0].Kind != EventCommand || sink.events[0].Name != "/start" {
		t.Errorf("event = %s / %+v", sink.botIDs[0], sink.events[0])
	}
}
