package sandbox

import (
	"context"
	"encoding/json"
	"testing"

	"devnulll/internal/engine"
)

func mkNode(id string, typ engine.NodeType, data any, next map[string]string) engine.Node {
	raw, _ := json.Marshal(data)
	return engine.Node{ID: id, Type: typ, Data: raw, Next: next}
}

func sampleBot() *engine.Bot {
	return &engine.Bot{
		ID: "b", StartNode: "n_start",
		Nodes: map[string]engine.Node{
			"n_start": mkNode("n_start", engine.NodeTriggerCommand, engine.TriggerCommandData{Command: "/start"}, map[string]string{engine.OutDefault: "n_sub"}),
			"n_sub":   mkNode("n_sub", engine.NodeForcedSubscription, engine.ForcedSubscriptionData{Channels: []string{"@c"}, Message: "Подпишись", RecheckButton: "Готово"}, map[string]string{engine.OutSubscribed: "n_hi"}),
			"n_hi":    mkNode("n_hi", engine.NodeSendMessage, engine.SendMessageData{Text: "Привет, {{user.first_name}}!"}, nil),
		},
	}
}

func TestSandboxCodeBlockEndToEnd(t *testing.T) {
	bot := &engine.Bot{
		ID: "c", StartNode: "start",
		Nodes: map[string]engine.Node{
			"start": mkNode("start", engine.NodeTriggerCommand, engine.TriggerCommandData{Command: "/buy"}, map[string]string{engine.OutDefault: "seed"}),
			"seed":  mkNode("seed", engine.NodeSetVariable, engine.SetVariableData{Name: "total", Value: "2000"}, map[string]string{engine.OutDefault: "calc"}),
			"calc": mkNode("calc", engine.NodeCode, engine.CodeData{Lang: "js", Source: `
				let t = Number(vars.total || 0);
				vars.discount = Math.round(t * 0.1);
				return t > 1000;
			`}, map[string]string{engine.OutOK: "big", engine.OutError: "small"}),
			"big":   mkNode("big", engine.NodeSendMessage, engine.SendMessageData{Text: "Скидка: {{var.discount}}"}, nil),
			"small": mkNode("small", engine.NodeSendMessage, engine.SendMessageData{Text: "Без скидки"}, nil),
		},
	}
	sb := New(bot, engine.NewMemStore())

	// total=2000 -> ok branch; discount=200 computed by real goja.
	eff, err := sb.Command(context.Background(), 1, "/buy", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Скидка: 200" {
		t.Fatalf("expected discount branch from goja, got %+v", eff)
	}
}

func TestSandboxFlow(t *testing.T) {
	sb := New(sampleBot(), engine.NewMemStore())
	ctx := context.Background()
	user := map[string]string{"first_name": "Лена"}

	// not subscribed -> gate, addressed to the user's chat
	sb.SetSubscribed(false)
	eff, err := sb.Command(ctx, 1, "/start", user)
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Подпишись" {
		t.Fatalf("gate: %+v", eff)
	}
	if eff[0].ChatID != 1 {
		t.Fatalf("expected ChatID=1, got %d", eff[0].ChatID)
	}

	// subscribe + recheck -> templated greeting
	sb.SetSubscribed(true)
	eff, err = sb.Click(ctx, 1, "recheck", user)
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Привет, Лена!" {
		t.Fatalf("greet: %+v", eff)
	}

	if len(sb.Out()) != 2 {
		t.Fatalf("expected 2 recorded effects, got %d", len(sb.Out()))
	}
}
