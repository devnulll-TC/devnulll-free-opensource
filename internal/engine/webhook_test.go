package engine

import (
	"context"
	"testing"
)

func webhookBot() *Bot {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/start"}, nil),
		"hook":  mkNode("hook", NodeTriggerWebhook, TriggerWebhookData{SaveVar: "body"}, map[string]string{OutDefault: "say"}),
		"say":   mkNode("say", NodeSendMessage, SendMessageData{Text: "got {{var.body}}"}, nil),
	}
	return &Bot{ID: "hook_bot", StartNode: "start", Nodes: nodes}
}

func TestRunnerWebhookTrigger(t *testing.T) {
	bot := webhookBot()
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})

	eff, err := r.Handle(context.Background(), Update{
		UserID: 555, ChatID: 555, Kind: UpdateWebhook, WebhookPayload: `{"order":42}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != `got {"order":42}` {
		t.Fatalf("expected webhook branch with payload in body var, got %+v", eff)
	}
}

func TestRunnerWebhookUnmatchedIgnored(t *testing.T) {
	// A bot with no webhook trigger ignores a webhook update.
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/start"},
			map[string]string{OutDefault: "say"}),
		"say": mkNode("say", NodeSendMessage, SendMessageData{Text: "hi"}, nil),
	}
	bot := &Bot{ID: "no_hook", StartNode: "start", Nodes: nodes}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateWebhook, WebhookPayload: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if eff != nil {
		t.Fatalf("expected no effects, got %+v", eff)
	}
}

func TestRunnerWebhookJSONMapping(t *testing.T) {
	// save_to maps dotted JSON paths in the incoming body straight to variables
	// (no Code block needed).
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/start"}, nil),
		"hook": mkNode("hook", NodeTriggerWebhook,
			TriggerWebhookData{SaveTo: map[string]string{"order.id": "oid", "order.total": "amt"}},
			map[string]string{OutDefault: "say"}),
		"say": mkNode("say", NodeSendMessage, SendMessageData{Text: "order {{var.oid}} = {{var.amt}}"}, nil),
	}
	bot := &Bot{ID: "hook_bot2", StartNode: "start", Nodes: nodes}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	eff, err := r.Handle(context.Background(), Update{
		UserID: 9, ChatID: 9, Kind: UpdateWebhook, WebhookPayload: `{"order":{"id":42,"total":"9.99"}}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "order 42 = 9.99" {
		t.Fatalf("expected mapped JSON fields, got %+v", eff)
	}
}
