package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

type fakeSvc struct {
	subscribed bool
	httpOK     bool
	httpVars   map[string]string
	codeOK     bool
	codeErr    error
	codeVars   map[string]string // written into vars by RunCode
	refundErr  error
	refunded   []string // charge ids passed to RefundStarPayment
}

func (f *fakeSvc) IsSubscribed(ctx context.Context, ch []string, uid int64) (bool, error) {
	return f.subscribed, nil
}

func (f *fakeSvc) DoHTTP(ctx context.Context, req HTTPRequestData) (bool, map[string]string, error) {
	return f.httpOK, f.httpVars, nil
}

func (f *fakeSvc) RunCode(ctx context.Context, src string, vars, user map[string]string) (bool, error) {
	for k, v := range f.codeVars {
		vars[k] = v
	}
	return f.codeOK, f.codeErr
}

func (f *fakeSvc) RefundStarPayment(ctx context.Context, userID int64, chargeID string) error {
	f.refunded = append(f.refunded, chargeID)
	return f.refundErr
}

func mkNode(id string, typ NodeType, data any, next map[string]string) Node {
	raw, _ := json.Marshal(data)
	return Node{ID: id, Type: typ, Data: raw, Next: next}
}

func sampleBot() *Bot {
	nodes := map[string]Node{
		"n_start": mkNode("n_start", NodeTriggerCommand, TriggerCommandData{Command: "/start"}, map[string]string{OutDefault: "n_sub"}),
		"n_sub":   mkNode("n_sub", NodeForcedSubscription, ForcedSubscriptionData{Channels: []string{"@chan"}, Message: "Подпишись", RecheckButton: "Я подписался"}, map[string]string{OutSubscribed: "n_msg"}),
		"n_msg":   mkNode("n_msg", NodeSendMessage, SendMessageData{Text: "Привет, {{user.first_name}}!"}, map[string]string{OutDefault: "n_ask"}),
		"n_ask":   mkNode("n_ask", NodeCollectInput, CollectInputData{Prompt: "Сколько тебе лет?", VarName: "age", InputType: "number"}, map[string]string{OutOK: "n_age"}),
		"n_age":   mkNode("n_age", NodeCondition, ConditionData{Left: "{{var.age}}", Op: ">=", Right: "18"}, map[string]string{OutTrue: "n_adult", OutFalse: "n_deny"}),
		"n_adult": mkNode("n_adult", NodeSendMessage, SendMessageData{Text: "Доступ открыт"}, nil),
		"n_deny":  mkNode("n_deny", NodeSendMessage, SendMessageData{Text: "Только 18+"}, nil),
	}
	return &Bot{ID: "bot_test", StartNode: "n_start", Nodes: nodes}
}

func TestValidate(t *testing.T) {
	bot := sampleBot()
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
}

func TestRunnerHappyPath(t *testing.T) {
	bot := sampleBot()
	svc := &fakeSvc{subscribed: false}
	store := NewMemStore()
	r := NewRunner(bot, store, svc)
	ctx := context.Background()
	user := map[string]string{"first_name": "Егор"}

	// 1) /start while not subscribed -> gate, wait at n_sub
	eff, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/start", UserCtx: user})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Подпишись" {
		t.Fatalf("expected gate effect, got %+v", eff)
	}
	st, _, _ := store.Get(ctx, bot.ID, 1)
	if st.CurrentNodeID != "n_sub" {
		t.Fatalf("expected wait at n_sub, got %q", st.CurrentNodeID)
	}

	// 2) subscribe + recheck -> greet (templated) + prompt, wait at n_ask
	svc.subscribed = true
	eff, err = r.Handle(ctx, Update{UserID: 1, Kind: UpdateCallback, Callback: "recheck", UserCtx: user})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 2 {
		t.Fatalf("expected 2 effects, got %d: %+v", len(eff), eff)
	}
	if eff[0].Text != "Привет, Егор!" {
		t.Fatalf("templating failed: %q", eff[0].Text)
	}
	if eff[1].Text != "Сколько тебе лет?" {
		t.Fatalf("expected prompt, got %q", eff[1].Text)
	}
	st, _, _ = store.Get(ctx, bot.ID, 1)
	if st.CurrentNodeID != "n_ask" {
		t.Fatalf("expected wait at n_ask, got %q", st.CurrentNodeID)
	}

	// 3) answer 25 -> adult branch, state cleared, var saved
	eff, err = r.Handle(ctx, Update{UserID: 1, Kind: UpdateMessage, Text: "25", UserCtx: user})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Доступ открыт" {
		t.Fatalf("expected adult effect, got %+v", eff)
	}
	st, _, _ = store.Get(ctx, bot.ID, 1)
	if st.CurrentNodeID != "" {
		t.Fatalf("expected cleared state, got %q", st.CurrentNodeID)
	}
	if st.Vars["age"] != "25" {
		t.Fatalf("expected age var 25, got %q", st.Vars["age"])
	}
}

func TestRunnerDenyBranch(t *testing.T) {
	bot := sampleBot()
	svc := &fakeSvc{subscribed: true}
	store := NewMemStore()
	r := NewRunner(bot, store, svc)
	ctx := context.Background()
	user := map[string]string{"first_name": "Аня"}

	if _, err := r.Handle(ctx, Update{UserID: 2, Kind: UpdateCommand, Command: "/start", UserCtx: user}); err != nil {
		t.Fatal(err)
	}
	eff, err := r.Handle(ctx, Update{UserID: 2, Kind: UpdateMessage, Text: "10", UserCtx: user})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Только 18+" {
		t.Fatalf("expected deny effect, got %+v", eff)
	}
}

func menuBot() *Bot {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/start"}, map[string]string{OutDefault: "menu"}),
		"menu": mkNode("menu", NodeSendMessage, SendMessageData{
			Text:     "Меню",
			Keyboard: &Keyboard{Kind: "inline", Rows: [][]Button{{{Text: "Купить", Callback: "buy"}, {Text: "Товар 42", Callback: "item:42"}}}},
		}, nil),
		"on_buy":  mkNode("on_buy", NodeTriggerCallback, TriggerCallbackData{Data: "buy", Mode: "exact"}, map[string]string{OutDefault: "bought"}),
		"bought":  mkNode("bought", NodeSendMessage, SendMessageData{Text: "Оформляем заказ"}, nil),
		"on_item": mkNode("on_item", NodeTriggerCallback, TriggerCallbackData{Data: "item:", Mode: "prefix", SaveVar: "picked"}, map[string]string{OutDefault: "shown"}),
		"shown":   mkNode("shown", NodeSendMessage, SendMessageData{Text: "Выбрано: {{var.picked}}"}, nil),
	}
	return &Bot{ID: "menu_bot", StartNode: "start", Nodes: nodes}
}

func TestRunnerCallbackExactMatch(t *testing.T) {
	bot := menuBot()
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	ctx := context.Background()

	eff, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCallback, Callback: "buy"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Оформляем заказ" {
		t.Fatalf("expected buy branch, got %+v", eff)
	}
}

func TestRunnerCallbackPrefixCaptures(t *testing.T) {
	bot := menuBot()
	store := NewMemStore()
	r := NewRunner(bot, store, &fakeSvc{})
	ctx := context.Background()

	eff, err := r.Handle(ctx, Update{UserID: 2, Kind: UpdateCallback, Callback: "item:42"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Выбрано: 42" {
		t.Fatalf("expected captured prefix payload, got %+v", eff)
	}
}

func TestRunnerUnmatchedCallbackIgnored(t *testing.T) {
	bot := menuBot()
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	eff, err := r.Handle(context.Background(), Update{UserID: 3, Kind: UpdateCallback, Callback: "nope"})
	if err != nil {
		t.Fatal(err)
	}
	if eff != nil {
		t.Fatalf("expected no effects for unmatched callback, got %+v", eff)
	}
}

func TestRunnerAnswerCallbackToast(t *testing.T) {
	nodes := map[string]Node{
		"start":  mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/start"}, map[string]string{OutDefault: "menu"}),
		"menu":   mkNode("menu", NodeSendMessage, SendMessageData{Text: "Меню"}, nil),
		"on_tap": mkNode("on_tap", NodeTriggerCallback, TriggerCallbackData{Data: "tap", Mode: "exact"}, map[string]string{OutDefault: "toast"}),
		"toast":  mkNode("toast", NodeAnswerCallback, AnswerCallbackData{Text: "Готово!", Alert: true}, nil),
	}
	bot := &Bot{ID: "b", StartNode: "start", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})

	eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateCallback, Callback: "tap", CallbackID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	// Exactly one answer: the explicit toast, never an extra auto-ack on top.
	if len(eff) != 1 {
		t.Fatalf("expected 1 effect, got %d: %+v", len(eff), eff)
	}
	e := eff[0]
	if e.Kind != EffAnswerCallback || e.Text != "Готово!" || !e.Alert || e.CallbackID != "q1" {
		t.Fatalf("unexpected answer effect: %+v", e)
	}
}

func TestRunnerAutoAcksCallback(t *testing.T) {
	bot := menuBot() // "buy" -> send_message, no explicit answer node
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})

	eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateCallback, Callback: "buy", CallbackID: "q9"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 2 {
		t.Fatalf("expected message + auto-ack, got %d: %+v", len(eff), eff)
	}
	ack := eff[len(eff)-1]
	if ack.Kind != EffAnswerCallback || ack.CallbackID != "q9" || ack.Text != "" {
		t.Fatalf("expected empty auto-ack, got %+v", ack)
	}
}

func TestRunnerNoAutoAckOffTelegram(t *testing.T) {
	bot := menuBot()
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})

	// No CallbackID (sandbox/tests): nothing to ack, so no extra effect.
	eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateCallback, Callback: "buy"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Kind != EffSendMessage {
		t.Fatalf("expected only the message effect, got %+v", eff)
	}
}

func TestRunnerCounterPersistsAndIncrements(t *testing.T) {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/add"}, map[string]string{OutDefault: "inc"}),
		"inc":   mkNode("inc", NodeSetVariable, SetVariableData{Name: "counter", Op: "add", Value: "1"}, map[string]string{OutDefault: "show"}),
		"show":  mkNode("show", NodeSendMessage, SendMessageData{Text: "Счёт: {{var.counter}}"}, nil),
	}
	bot := &Bot{ID: "c", StartNode: "start", Nodes: nodes}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	ctx := context.Background()

	for _, want := range []string{"Счёт: 1", "Счёт: 2", "Счёт: 3"} {
		eff, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/add"})
		if err != nil {
			t.Fatal(err)
		}
		if len(eff) != 1 || eff[0].Text != want {
			t.Fatalf("want %q, got %+v", want, eff)
		}
	}
}

func TestApplyArithmetic(t *testing.T) {
	cases := []struct {
		current, op, operand, want string
	}{
		{"", "add", "1", "1"},     // unset reads as 0
		{"abc", "add", "5", "5"},  // non-numeric reads as 0
		{"10", "sub", "3", "7"},   //
		{"4", "mul", "2.5", "10"}, // whole result drops decimals
		{"7", "div", "2", "3.5"},  // fractional result kept
		{"9", "div", "0", "9"},    // division by zero: unchanged
		{"2", "bogus", "8", "8"},  // unknown op behaves like set
	}
	for _, c := range cases {
		if got := applyArithmetic(c.current, c.op, c.operand); got != c.want {
			t.Fatalf("applyArithmetic(%q,%q,%q) = %q, want %q", c.current, c.op, c.operand, got, c.want)
		}
	}
}

func codeBot() *Bot {
	return &Bot{ID: "code", StartNode: "start", Nodes: map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/go"}, map[string]string{OutDefault: "code"}),
		"code":  mkNode("code", NodeCode, CodeData{Lang: "js", Source: "return true"}, map[string]string{OutOK: "ok", OutError: "err"}),
		"ok":    mkNode("ok", NodeSendMessage, SendMessageData{Text: "ok:{{var.x}}"}, nil),
		"err":   mkNode("err", NodeSendMessage, SendMessageData{Text: "err:{{var._code_error}}"}, nil),
	}}
}

func TestRunnerCodeOKBranchAndVars(t *testing.T) {
	bot := codeBot()
	r := NewRunner(bot, NewMemStore(), &fakeSvc{codeOK: true, codeVars: map[string]string{"x": "42"}})
	eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateCommand, Command: "/go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "ok:42" {
		t.Fatalf("expected ok branch with var, got %+v", eff)
	}
}

func TestRunnerCodeErrorBranchCapturesMessage(t *testing.T) {
	bot := codeBot()
	r := NewRunner(bot, NewMemStore(), &fakeSvc{codeErr: errors.New("boom")})
	eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateCommand, Command: "/go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "err:boom" {
		t.Fatalf("expected error branch with captured message, got %+v", eff)
	}
}

func TestRunnerRichSendEffects(t *testing.T) {
	nodes := map[string]Node{
		"start":   mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/rich"}, map[string]string{OutDefault: "loc"}),
		"loc":     mkNode("loc", NodeSendLocation, SendLocationData{Lat: 55.75, Lon: 37.61}, map[string]string{OutDefault: "contact"}),
		"contact": mkNode("contact", NodeSendContact, SendContactData{Phone: "+7000", FirstName: "{{user.first_name}}"}, map[string]string{OutDefault: "poll"}),
		"poll":    mkNode("poll", NodeSendPoll, SendPollData{Question: "Цвет?", Options: []string{"Красный", "Синий"}}, map[string]string{OutDefault: "dice"}),
		"dice":    mkNode("dice", NodeSendDice, SendDiceData{Emoji: "🎯"}, map[string]string{OutDefault: "act"}),
		"act":     mkNode("act", NodeChatAction, ChatActionData{Action: "typing"}, map[string]string{OutDefault: "pin"}),
		"pin":     mkNode("pin", NodePinMessage, PinMessageData{}, map[string]string{OutDefault: "unpin"}),
		"unpin":   mkNode("unpin", NodeUnpinMessage, UnpinMessageData{}, nil),
	}
	bot := &Bot{ID: "r", StartNode: "start", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	eff, err := r.Handle(context.Background(), Update{UserID: 1, ChatID: 1, MessageID: 50, Kind: UpdateCommand, Command: "/rich", UserCtx: map[string]string{"first_name": "Ника"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []EffectKind{EffSendLocation, EffSendContact, EffSendPoll, EffSendDice, EffChatAction, EffPinMessage, EffUnpinMessage}
	if len(eff) != len(want) {
		t.Fatalf("got %d effects: %+v", len(eff), eff)
	}
	for i, k := range want {
		if eff[i].Kind != k {
			t.Fatalf("eff[%d]=%s, want %s", i, eff[i].Kind, k)
		}
	}
	if eff[0].Location == nil || eff[0].Location.Lat != 55.75 {
		t.Fatalf("location: %+v", eff[0].Location)
	}
	if eff[1].Contact == nil || eff[1].Contact.FirstName != "Ника" {
		t.Fatalf("contact name not templated: %+v", eff[1].Contact)
	}
	if eff[2].Poll == nil || len(eff[2].Poll.Options) != 2 {
		t.Fatalf("poll: %+v", eff[2].Poll)
	}
	if eff[5].TargetMessageID != 50 {
		t.Fatalf("pin should target update message, got %d", eff[5].TargetMessageID)
	}
}

func TestRunnerMediaAndMemberTriggers(t *testing.T) {
	nodes := map[string]Node{
		"on_photo":  mkNode("on_photo", NodeTriggerMedia, TriggerMediaData{MediaType: "photo"}, map[string]string{OutDefault: "got_photo"}),
		"got_photo": mkNode("got_photo", NodeSendMessage, SendMessageData{Text: "Фото принято"}, nil),
		"on_block":  mkNode("on_block", NodeTriggerMyChatMember, TriggerMyChatMemberData{Event: "blocked"}, map[string]string{OutDefault: "bye"}),
		"bye":       mkNode("bye", NodeSendMessage, SendMessageData{Text: "bye"}, nil),
	}
	bot := &Bot{ID: "m", StartNode: "on_photo", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	ctx := context.Background()

	// photo matches the specific photo trigger; a document does not
	eff, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateMessage, MediaType: "photo"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Фото принято" {
		t.Fatalf("photo trigger: %+v", eff)
	}
	if eff, _ := r.Handle(ctx, Update{UserID: 1, Kind: UpdateMessage, MediaType: "document"}); eff != nil {
		t.Fatalf("document should not match photo trigger, got %+v", eff)
	}

	// blocked event
	eff, err = r.Handle(ctx, Update{UserID: 2, Kind: UpdateMyChatMember, MemberStatus: "blocked"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "bye" {
		t.Fatalf("blocked trigger: %+v", eff)
	}

	// unblocked event has no matching trigger -> ignored
	eff, err = r.Handle(ctx, Update{UserID: 2, Kind: UpdateMyChatMember, MemberStatus: "unblocked"})
	if err != nil {
		t.Fatal(err)
	}
	if eff != nil {
		t.Fatalf("unblocked should be ignored, got %+v", eff)
	}
}

func TestTriggerPrioritySpecificOverCatchAll(t *testing.T) {
	nodes := map[string]Node{
		"any_text": mkNode("any_text", NodeTriggerText, TriggerTextData{Mode: "any"}, map[string]string{OutDefault: "t"}),
		"t":        mkNode("t", NodeSendMessage, SendMessageData{Text: "текст"}, nil),
		"photo":    mkNode("photo", NodeTriggerMedia, TriggerMediaData{MediaType: "photo"}, map[string]string{OutDefault: "p"}),
		"p":        mkNode("p", NodeSendMessage, SendMessageData{Text: "фото"}, nil),
	}
	bot := &Bot{ID: "pri", StartNode: "any_text", Nodes: nodes}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})

	// A photo with a caption matches both any-text and photo-media; the specific
	// media trigger must win, deterministically across runs.
	for i := 0; i < 20; i++ {
		eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateMessage, MediaType: "photo", Text: "подпись"})
		if err != nil {
			t.Fatal(err)
		}
		if len(eff) != 1 || eff[0].Text != "фото" {
			t.Fatalf("iter %d: expected media trigger to win, got %+v", i, eff)
		}
	}
	// A plain text message still hits the catch-all text trigger.
	if eff, _ := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateMessage, Text: "привет"}); len(eff) != 1 || eff[0].Text != "текст" {
		t.Fatalf("text fallthrough: %+v", eff)
	}
}

func TestTriggerTextIgnoresNonText(t *testing.T) {
	nodes := map[string]Node{
		"any_text": mkNode("any_text", NodeTriggerText, TriggerTextData{Mode: "any"}, map[string]string{OutDefault: "t"}),
		"t":        mkNode("t", NodeSendMessage, SendMessageData{Text: "текст"}, nil),
	}
	bot := &Bot{ID: "txt", StartNode: "any_text", Nodes: nodes}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	ctx := context.Background()

	// A catch-all "any" text trigger must NOT fire on media, location or empty
	// updates — all of those arrive as UpdateMessage but are not text.
	for i, u := range []Update{
		{UserID: 1, Kind: UpdateMessage, MediaType: "photo", Text: "подпись"},
		{UserID: 1, Kind: UpdateMessage, HasLocation: true, Lat: 1, Lon: 2},
		{UserID: 1, Kind: UpdateMessage, Text: ""},
	} {
		if eff, _ := r.Handle(ctx, u); eff != nil {
			t.Fatalf("case %d: text(any) must not match non-text update, got %+v", i, eff)
		}
	}
	// A real text message still matches.
	if eff, _ := r.Handle(ctx, Update{UserID: 1, Kind: UpdateMessage, Text: "привет"}); len(eff) != 1 || eff[0].Text != "текст" {
		t.Fatalf("plain text should match, got %+v", eff)
	}
}

func TestRunnerAnyMediaTrigger(t *testing.T) {
	nodes := map[string]Node{
		"any": mkNode("any", NodeTriggerMedia, TriggerMediaData{}, map[string]string{OutDefault: "ok"}),
		"ok":  mkNode("ok", NodeSendMessage, SendMessageData{Text: "Медиа принято"}, nil),
	}
	bot := &Bot{ID: "am", StartNode: "any", Nodes: nodes}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})

	for _, mt := range []string{"photo", "video", "voice", "sticker"} {
		eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateMessage, MediaType: mt})
		if err != nil {
			t.Fatal(err)
		}
		if len(eff) != 1 || eff[0].Text != "Медиа принято" {
			t.Fatalf("any-media for %q: %+v", mt, eff)
		}
	}
	// a plain text message must not trigger a media node
	if eff, _ := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateMessage, Text: "hello"}); eff != nil {
		t.Fatalf("text should not match media trigger, got %+v", eff)
	}
}

func TestRunnerCollectPhotoGeo(t *testing.T) {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/reg"}, map[string]string{OutDefault: "p"}),
		"p":     mkNode("p", NodeCollectInput, CollectInputData{Prompt: "Фото?", VarName: "pic", InputType: "photo"}, map[string]string{OutOK: "g"}),
		"g":     mkNode("g", NodeCollectInput, CollectInputData{Prompt: "Гео?", VarName: "loc", InputType: "geo"}, map[string]string{OutOK: "done"}),
		"done":  mkNode("done", NodeSendMessage, SendMessageData{Text: "{{var.pic}}|{{var.loc}}"}, nil),
	}
	bot := &Bot{ID: "reg", StartNode: "start", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	store := NewMemStore()
	r := NewRunner(bot, store, &fakeSvc{})
	ctx := context.Background()

	if _, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/reg"}); err != nil {
		t.Fatal(err)
	}
	// text while a photo is expected -> rejected, re-asked, still parked
	eff, _ := r.Handle(ctx, Update{UserID: 1, Kind: UpdateMessage, Text: "не фото"})
	if len(eff) != 1 || eff[0].Text != "Фото?" {
		t.Fatalf("expected photo re-ask, got %+v", eff)
	}
	if st, _, _ := store.Get(ctx, bot.ID, 1); st.CurrentNodeID != "p" {
		t.Fatalf("expected still parked at p, got %q", st.CurrentNodeID)
	}
	// a photo -> accepted (file_id stored), advance to geo prompt
	eff, _ = r.Handle(ctx, Update{UserID: 1, Kind: UpdateMessage, MediaType: "photo", MediaFileID: "ph1"})
	if len(eff) != 1 || eff[0].Text != "Гео?" {
		t.Fatalf("expected geo prompt, got %+v", eff)
	}
	// text while geo expected -> rejected
	eff, _ = r.Handle(ctx, Update{UserID: 1, Kind: UpdateMessage, Text: "не гео"})
	if len(eff) != 1 || eff[0].Text != "Гео?" {
		t.Fatalf("expected geo re-ask, got %+v", eff)
	}
	// a location -> accepted ("lat,lon" stored), done
	eff, _ = r.Handle(ctx, Update{UserID: 1, Kind: UpdateMessage, HasLocation: true, Lat: 55.75, Lon: 37.61})
	if len(eff) != 1 || eff[0].Text != "ph1|55.75,37.61" {
		t.Fatalf("expected collected values, got %+v", eff)
	}
}

func TestRunnerSendToChat(t *testing.T) {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/lead"}, map[string]string{OutDefault: "notify"}),
		"notify": mkNode("notify", NodeSendToChat, SendToChatData{
			ToChat: "{{var.admin}}", Text: "Лид: {{user.first_name}}",
		}, nil),
	}
	bot := &Bot{ID: "lead", StartNode: "start", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	store := NewMemStore()
	r := NewRunner(bot, store, &fakeSvc{})
	ctx := context.Background()
	_ = store.Set(ctx, bot.ID, 1, UserState{Vars: map[string]string{"admin": "-100500"}})

	eff, err := r.Handle(ctx, Update{UserID: 1, ChatID: 1, Kind: UpdateCommand, Command: "/lead", UserCtx: map[string]string{"first_name": "Боб"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Kind != EffSendMessage || eff[0].ToChat != "-100500" || eff[0].Text != "Лид: Боб" {
		t.Fatalf("send_to_chat: %+v", eff)
	}
}

func TestRunnerDynamicKeyboard(t *testing.T) {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/menu"}, map[string]string{OutDefault: "kb"}),
		"kb": mkNode("kb", NodeDynamicKeyboard, DynamicKeyboardData{
			Text: "Выбери:", List: "items", ButtonText: "{{var._item}}", ButtonCallback: "pick:{{var._item}}:{{var._index}}", Columns: 2,
		}, nil),
	}
	bot := &Bot{ID: "dk", StartNode: "start", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	store := NewMemStore()
	r := NewRunner(bot, store, &fakeSvc{})
	ctx := context.Background()
	// preload the collection
	_ = store.Set(ctx, bot.ID, 1, UserState{Vars: map[string]string{"items": `["a","b","c"]`}})

	eff, err := r.Handle(ctx, Update{UserID: 1, ChatID: 1, Kind: UpdateCommand, Command: "/menu"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Выбери:" || eff[0].Keyboard == nil {
		t.Fatalf("expected message with keyboard, got %+v", eff)
	}
	kb := eff[0].Keyboard
	// 3 items, 2 columns -> rows [[a,b],[c]]
	if kb.Kind != "inline" || len(kb.Rows) != 2 || len(kb.Rows[0]) != 2 || len(kb.Rows[1]) != 1 {
		t.Fatalf("layout: %+v", kb.Rows)
	}
	if kb.Rows[0][0].Text != "a" || kb.Rows[0][0].Callback != "pick:a:0" {
		t.Fatalf("button 0: %+v", kb.Rows[0][0])
	}
	if kb.Rows[0][1].Callback != "pick:b:1" || kb.Rows[1][0].Callback != "pick:c:2" {
		t.Fatalf("callbacks: %+v / %+v", kb.Rows[0][1], kb.Rows[1][0])
	}
	// iteration must leave no reserved vars behind
	st, _, _ := store.Get(ctx, bot.ID, 1)
	if _, ok := st.Vars["_item"]; ok {
		t.Fatalf("_item var leaked: %+v", st.Vars)
	}
	if _, ok := st.Vars["_index"]; ok {
		t.Fatalf("_index var leaked: %+v", st.Vars)
	}
}

func TestDynamicKeyboardCallbackCapped(t *testing.T) {
	// a long element must not produce a callback over Telegram's 64-byte limit
	long := strings.Repeat("ы", 100) // 200 bytes in UTF-8
	d := &DynamicKeyboardData{List: "x", ButtonText: "{{var._item}}", ButtonCallback: "{{var._item}}"}
	vars := map[string]string{}
	render := func(s string) string { return Render(s, nil, vars) }
	kb := buildDynamicKeyboard(d, []string{long}, vars, render)
	cb := kb.Rows[0][0].Callback
	if len(cb) > maxCallbackBytes {
		t.Fatalf("callback %d bytes, want <= %d", len(cb), maxCallbackBytes)
	}
	if !utf8.ValidString(cb) {
		t.Fatalf("truncation split a rune: %q", cb)
	}
}

func TestRunnerListOps(t *testing.T) {
	li := func(id, op, value, saveTo string, next string) Node {
		nx := map[string]string{}
		if next != "" {
			nx[OutDefault] = next
		}
		return mkNode(id, NodeListOp, ListOpData{List: "cart", Op: op, Value: value, SaveTo: saveTo}, nx)
	}
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/list"}, map[string]string{OutDefault: "a1"}),
		"a1":    li("a1", "append", "яблоко", "", "a2"),
		"a2":    li("a2", "append", "банан", "", "a3"),
		"a3":    li("a3", "append", "яблоко", "", "len"),
		"len":   li("len", "length", "", "count", "hasB"),
		"hasB":  li("hasB", "contains", "банан", "has_b", "hasZ"),
		"hasZ":  li("hasZ", "contains", "ананас", "has_z", "join"),
		"join":  li("join", "join", "", "joined", "get1"),
		"get1":  li("get1", "get", "1", "got", "rm"),
		"rm":    li("rm", "remove", "яблоко", "", "join2"),
		"join2": li("join2", "join", "", "after_rm", "clr"),
		"clr":   li("clr", "clear", "", "", "lenA"),
		"lenA":  li("lenA", "length", "", "count_after", ""),
	}
	bot := &Bot{ID: "lst", StartNode: "start", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	store := NewMemStore()
	r := NewRunner(bot, store, &fakeSvc{})
	ctx := context.Background()

	if _, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/list"}); err != nil {
		t.Fatal(err)
	}
	st, _, _ := store.Get(ctx, bot.ID, 1)
	want := map[string]string{
		"count":       "3",
		"has_b":       "true",
		"has_z":       "false",
		"joined":      "яблоко, банан, яблоко",
		"got":         "банан", // index 1 of [яблоко, банан, яблоко]
		"after_rm":    "банан", // remove "яблоко" drops both occurrences
		"cart":        "[]",    // cleared at the end
		"count_after": "0",
	}
	for k, v := range want {
		if st.Vars[k] != v {
			t.Fatalf("var %q = %q, want %q (all vars: %+v)", k, st.Vars[k], v, st.Vars)
		}
	}
}

func TestListStorageHelpers(t *testing.T) {
	vars := map[string]string{}
	// empty / malformed reads as empty list
	if l := getList(vars, "x"); l != nil {
		t.Fatalf("empty should be nil, got %+v", l)
	}
	vars["bad"] = "{not json"
	if l := getList(vars, "bad"); l != nil {
		t.Fatalf("malformed should read as empty, got %+v", l)
	}
	// round-trip
	setList(vars, "x", []string{"a", "b"})
	if vars["x"] != `["a","b"]` {
		t.Fatalf("setList encoding: %q", vars["x"])
	}
	if l := getList(vars, "x"); len(l) != 2 || l[0] != "a" || l[1] != "b" {
		t.Fatalf("round-trip: %+v", l)
	}
	// nil normalizes to "[]"
	setList(vars, "y", nil)
	if vars["y"] != "[]" {
		t.Fatalf("nil should encode as []: %q", vars["y"])
	}
}

func TestValidateAlbumSize(t *testing.T) {
	mk := func(items []SendMediaData) *Config {
		nodes := map[string]Node{
			"a": mkNode("a", NodeSendAlbum, SendAlbumData{Items: items}, nil),
		}
		return &Config{SchemaVersion: SchemaVersion, Bots: []Bot{{ID: "b", StartNode: "a", Nodes: nodes}}}
	}
	if err := Validate(mk([]SendMediaData{{Kind: "photo", FileRef: "1"}})); err == nil {
		t.Fatal("expected error for 1-item album")
	}
	two := []SendMediaData{{Kind: "photo", FileRef: "1"}, {Kind: "photo", FileRef: "2"}}
	if err := Validate(mk(two)); err != nil {
		t.Fatalf("2-item album should validate: %v", err)
	}
}

func TestRunnerCancelCommandEscapesWait(t *testing.T) {
	nodes := map[string]Node{
		"start":    mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/start"}, map[string]string{OutDefault: "ask"}),
		"ask":      mkNode("ask", NodeCollectInput, CollectInputData{Prompt: "Имя?", VarName: "name", InputType: "text"}, map[string]string{OutOK: "done"}),
		"done":     mkNode("done", NodeSendMessage, SendMessageData{Text: "Готово"}, nil),
		"on_canc":  mkNode("on_canc", NodeTriggerCommand, TriggerCommandData{Command: "/cancel"}, map[string]string{OutDefault: "canceled"}),
		"canceled": mkNode("canceled", NodeSendMessage, SendMessageData{Text: "Отменено"}, nil),
	}
	bot := &Bot{ID: "cx", StartNode: "start", Nodes: nodes, Settings: BotSettings{CancelCommand: "/cancel"}}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	store := NewMemStore()
	r := NewRunner(bot, store, &fakeSvc{})
	ctx := context.Background()

	// /start -> ask, parked at the form
	if _, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/start"}); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := store.Get(ctx, bot.ID, 1); st.CurrentNodeID != "ask" {
		t.Fatalf("expected parked at ask, got %q", st.CurrentNodeID)
	}

	// /cancel escapes the wait AND runs its own handler
	eff, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/cancel"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Отменено" {
		t.Fatalf("expected cancel handler, got %+v", eff)
	}
	if st, _, _ := store.Get(ctx, bot.ID, 1); st.CurrentNodeID != "" {
		t.Fatalf("expected state cleared after cancel, got %q", st.CurrentNodeID)
	}
}

func TestRunnerCancelCommandWithoutHandlerStillClears(t *testing.T) {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/start"}, map[string]string{OutDefault: "ask"}),
		"ask":   mkNode("ask", NodeCollectInput, CollectInputData{Prompt: "Имя?", VarName: "name", InputType: "text"}, map[string]string{OutOK: "start"}),
	}
	bot := &Bot{ID: "cx2", StartNode: "start", Nodes: nodes, Settings: BotSettings{CancelCommand: "/cancel"}}
	store := NewMemStore()
	r := NewRunner(bot, store, &fakeSvc{})
	ctx := context.Background()

	_, _ = r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/start"})
	// No /cancel trigger node: no effects, but the wait must still be cleared.
	eff, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/cancel"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 0 {
		t.Fatalf("expected no effects, got %+v", eff)
	}
	if st, _, _ := store.Get(ctx, bot.ID, 1); st.CurrentNodeID != "" {
		t.Fatalf("expected state cleared, got %q", st.CurrentNodeID)
	}
}

func TestRunnerAlbumForwardCopyReaction(t *testing.T) {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/share"}, map[string]string{OutDefault: "album"}),
		"album": mkNode("album", NodeSendAlbum, SendAlbumData{Items: []SendMediaData{
			{Kind: "photo", FileRef: "f1", Caption: "Привет, {{user.first_name}}"},
			{Kind: "video", FileRef: "f2"},
		}}, map[string]string{OutDefault: "fwd"}),
		"fwd":     mkNode("fwd", NodeForwardMessage, ForwardMessageData{ToChat: "{{var.admin}}"}, map[string]string{OutDefault: "copy"}),
		"copy":    mkNode("copy", NodeCopyMessage, CopyMessageData{ToChat: "@channel"}, map[string]string{OutDefault: "react"}),
		"react":   mkNode("react", NodeSetReaction, SetReactionData{Emoji: "🔥", Big: true}, map[string]string{OutDefault: "unreact"}),
		"unreact": mkNode("unreact", NodeSetReaction, SetReactionData{}, nil),
	}
	bot := &Bot{ID: "b2", StartNode: "start", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})

	st := UserState{Vars: map[string]string{"admin": "999"}}
	_ = r.store.Set(context.Background(), bot.ID, 1, st)
	eff, err := r.Handle(context.Background(), Update{
		UserID: 1, ChatID: 1, MessageID: 70, Kind: UpdateCommand, Command: "/share",
		UserCtx: map[string]string{"first_name": "Ким"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []EffectKind{EffSendAlbum, EffForwardMessage, EffCopyMessage, EffSetReaction, EffSetReaction}
	if len(eff) != len(want) {
		t.Fatalf("got %d effects: %+v", len(eff), eff)
	}
	for i, k := range want {
		if eff[i].Kind != k {
			t.Fatalf("eff[%d]=%s, want %s", i, eff[i].Kind, k)
		}
	}
	if len(eff[0].Album) != 2 || eff[0].Album[0].Caption != "Привет, Ким" {
		t.Fatalf("album caption not templated: %+v", eff[0].Album)
	}
	if eff[1].ToChat != "999" || eff[1].TargetMessageID != 70 || eff[1].ChatID != 1 {
		t.Fatalf("forward target wrong: %+v", eff[1])
	}
	if eff[2].ToChat != "@channel" {
		t.Fatalf("copy to_chat wrong: %+v", eff[2])
	}
	if eff[3].ReactionEmoji != "🔥" || !eff[3].ReactionBig {
		t.Fatalf("reaction wrong: %+v", eff[3])
	}
	if eff[4].ReactionEmoji != "" { // empty removes the reaction
		t.Fatalf("expected reaction removal, got %+v", eff[4])
	}
}

func TestRunnerWebAppDataTrigger(t *testing.T) {
	nodes := map[string]Node{
		"on_data": mkNode("on_data", NodeTriggerWebAppData, TriggerWebAppDataData{SaveVar: "order"}, map[string]string{OutDefault: "echo"}),
		"echo":    mkNode("echo", NodeSendMessage, SendMessageData{Text: "Заказ: {{var.order}}"}, nil),
	}
	bot := &Bot{ID: "wa", StartNode: "on_data", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})

	eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateWebAppData, WebAppData: `{"sku":7}`})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != `Заказ: {"sku":7}` {
		t.Fatalf("web_app_data trigger: %+v", eff)
	}
}

func TestRunnerGroupEventTriggers(t *testing.T) {
	nodes := map[string]Node{
		"on_join": mkNode("on_join", NodeTriggerGroupEvent, TriggerGroupEventData{Event: "member_joined"}, map[string]string{OutDefault: "welcome"}),
		"welcome": mkNode("welcome", NodeSendMessage, SendMessageData{Text: "Привет, {{user.first_name}}!"}, nil),
		"on_any":  mkNode("on_any", NodeTriggerGroupEvent, TriggerGroupEventData{}, map[string]string{OutDefault: "noted"}),
		"noted":   mkNode("noted", NodeSendMessage, SendMessageData{Text: "событие"}, nil),
	}
	bot := &Bot{ID: "ge", StartNode: "on_join", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	ctx := context.Background()

	// member_joined hits the specific trigger over the catch-all.
	eff, err := r.Handle(ctx, Update{UserID: 5, ChatID: -100, Kind: UpdateGroupEvent, GroupEvent: "member_joined", UserCtx: map[string]string{"first_name": "Лена"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Привет, Лена!" {
		t.Fatalf("member_joined: %+v", eff)
	}
	// a post has no specific node -> catch-all.
	if eff, _ := r.Handle(ctx, Update{ChatID: -100, Kind: UpdateGroupEvent, GroupEvent: "post"}); len(eff) != 1 || eff[0].Text != "событие" {
		t.Fatalf("post catch-all: %+v", eff)
	}
}

func TestRunnerPreCheckoutValidation(t *testing.T) {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/buy"}, map[string]string{OutDefault: "inv"}),
		"inv":   mkNode("inv", NodeStarsInvoice, StarsInvoiceData{Title: "VIP", AmountXTR: 50, Payload: "vip"}, map[string]string{OutPaid: "done"}),
		"free":  mkNode("free", NodeStarsInvoice, StarsInvoiceData{Title: "Tip", AmountXTR: 5}, map[string]string{OutPaid: "done"}), // empty payload -> node id
		"done":  mkNode("done", NodeSendMessage, SendMessageData{Text: "ok"}, nil),
	}
	bot := &Bot{ID: "pay", StartNode: "start", Nodes: nodes}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	ctx := context.Background()

	cases := []struct {
		name    string
		u       Update
		approve bool
	}{
		{"matching payload+amount", Update{PaymentPayload: "vip", PaymentAmount: 50, PaymentCurrency: "XTR"}, true},
		{"empty payload matches node id", Update{PaymentPayload: "free", PaymentAmount: 5, PaymentCurrency: "XTR"}, true},
		{"price changed", Update{PaymentPayload: "vip", PaymentAmount: 10, PaymentCurrency: "XTR"}, false},
		{"unknown product", Update{PaymentPayload: "gone", PaymentAmount: 50, PaymentCurrency: "XTR"}, false},
		{"wrong currency", Update{PaymentPayload: "vip", PaymentAmount: 50, PaymentCurrency: "USD"}, false},
	}
	for _, tc := range cases {
		tc.u.UserID = 1
		tc.u.Kind = UpdatePreCheckout
		tc.u.PreCheckoutID = "pc1"
		eff, err := r.Handle(ctx, tc.u)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(eff) != 1 || eff[0].Kind != EffAnswerPreCheckout || eff[0].PreCheckoutID != "pc1" {
			t.Fatalf("%s: expected one pre_checkout answer, got %+v", tc.name, eff)
		}
		if approved := eff[0].PreCheckoutError == ""; approved != tc.approve {
			t.Fatalf("%s: approve=%v, want %v (%q)", tc.name, approved, tc.approve, eff[0].PreCheckoutError)
		}
	}
}

func TestRunnerRefundPayment(t *testing.T) {
	nodes := map[string]Node{
		"start":  mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/refund"}, map[string]string{OutDefault: "ref"}),
		"ref":    mkNode("ref", NodeRefundPayment, RefundPaymentData{}, map[string]string{OutOK: "okmsg", OutError: "errmsg"}),
		"okmsg":  mkNode("okmsg", NodeSendMessage, SendMessageData{Text: "refunded"}, nil),
		"errmsg": mkNode("errmsg", NodeSendMessage, SendMessageData{Text: "failed: {{var._refund_error}}"}, nil),
	}
	bot := &Bot{ID: "pay", StartNode: "start", Nodes: nodes}
	ctx := context.Background()

	// No payment on record -> error branch, transport never called.
	svc := &fakeSvc{}
	r := NewRunner(bot, NewMemStore(), svc)
	eff, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/refund"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "failed: no payment to refund" {
		t.Fatalf("expected no-payment error, got %+v", eff)
	}
	if len(svc.refunded) != 0 {
		t.Fatalf("refund must not be attempted without a charge, got %v", svc.refunded)
	}

	// With a recorded charge -> ok branch, charge id passed through.
	store := NewMemStore()
	_ = store.Set(ctx, bot.ID, 1, UserState{Vars: map[string]string{"_payment_charge_id": "ch_42"}})
	svc = &fakeSvc{}
	r = NewRunner(bot, store, svc)
	eff, err = r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/refund"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "refunded" {
		t.Fatalf("expected ok branch, got %+v", eff)
	}
	if len(svc.refunded) != 1 || svc.refunded[0] != "ch_42" {
		t.Fatalf("expected refund of ch_42, got %v", svc.refunded)
	}

	// Telegram rejects -> error branch with the message captured.
	store = NewMemStore()
	_ = store.Set(ctx, bot.ID, 1, UserState{Vars: map[string]string{"_payment_charge_id": "ch_43"}})
	svc = &fakeSvc{refundErr: errors.New("CHARGE_ALREADY_REFUNDED")}
	r = NewRunner(bot, store, svc)
	eff, err = r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/refund"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "failed: CHARGE_ALREADY_REFUNDED" {
		t.Fatalf("expected telegram-error branch, got %+v", eff)
	}
}

func TestRunnerStarsInvoiceDefaultPayload(t *testing.T) {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/tip"}, map[string]string{OutDefault: "inv"}),
		"inv":   mkNode("inv", NodeStarsInvoice, StarsInvoiceData{Title: "Tip", AmountXTR: 5}, map[string]string{OutPaid: "done"}),
		"done":  mkNode("done", NodeSendMessage, SendMessageData{Text: "ok"}, nil),
	}
	bot := &Bot{ID: "pay", StartNode: "start", Nodes: nodes}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})
	eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateCommand, Command: "/tip"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Kind != EffSendInvoice || eff[0].Invoice == nil || eff[0].Invoice.Payload != "inv" {
		t.Fatalf("expected invoice with node-id payload, got %+v", eff)
	}
}

func TestRunnerStarsInvoiceWaitsForPayment(t *testing.T) {
	nodes := map[string]Node{
		"start": mkNode("start", NodeTriggerCommand, TriggerCommandData{Command: "/buy"}, map[string]string{OutDefault: "inv"}),
		"inv":   mkNode("inv", NodeStarsInvoice, StarsInvoiceData{Title: "VIP", AmountXTR: 50, Payload: "vip"}, map[string]string{OutPaid: "done"}),
		"done":  mkNode("done", NodeSendMessage, SendMessageData{Text: "Спасибо! {{var._payment_payload}} за {{var._payment_amount}}"}, nil),
	}
	bot := &Bot{ID: "pay", StartNode: "start", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	store := NewMemStore()
	r := NewRunner(bot, store, &fakeSvc{})
	ctx := context.Background()

	// /buy -> invoice sent, parked at inv
	eff, err := r.Handle(ctx, Update{UserID: 1, Kind: UpdateCommand, Command: "/buy"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Kind != EffSendInvoice {
		t.Fatalf("expected invoice, got %+v", eff)
	}

	// a stray text while the invoice is open must NOT complete the purchase
	eff, err = r.Handle(ctx, Update{UserID: 1, Kind: UpdateMessage, Text: "когда?"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 0 {
		t.Fatalf("typing must not complete payment, got %+v", eff)
	}
	if st, _, _ := store.Get(ctx, bot.ID, 1); st.CurrentNodeID != "inv" {
		t.Fatalf("expected still parked at inv, got %q", st.CurrentNodeID)
	}

	// successful payment advances to OutPaid and exposes _payment_* vars
	eff, err = r.Handle(ctx, Update{UserID: 1, Kind: UpdateSuccessfulPayment, PaymentPayload: "vip", PaymentAmount: 50, PaymentCurrency: "XTR"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Спасибо! vip за 50" {
		t.Fatalf("expected paid branch with payment vars, got %+v", eff)
	}
}

func TestRunnerTriggerPaymentStandalone(t *testing.T) {
	nodes := map[string]Node{
		"on_pay": mkNode("on_pay", NodeTriggerPayment, TriggerPaymentData{}, map[string]string{OutDefault: "thanks"}),
		"thanks": mkNode("thanks", NodeSendMessage, SendMessageData{Text: "Оплачено: {{var._payment_payload}}"}, nil),
	}
	bot := &Bot{ID: "tp", StartNode: "on_pay", Nodes: nodes}
	if err := Validate(&Config{SchemaVersion: SchemaVersion, Bots: []Bot{*bot}}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	r := NewRunner(bot, NewMemStore(), &fakeSvc{})

	eff, err := r.Handle(context.Background(), Update{UserID: 1, Kind: UpdateSuccessfulPayment, PaymentPayload: "sub_month", PaymentAmount: 100, PaymentCurrency: "XTR"})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Оплачено: sub_month" {
		t.Fatalf("trigger_payment: %+v", eff)
	}
}

func TestRunnerInvalidInputReasks(t *testing.T) {
	bot := sampleBot()
	svc := &fakeSvc{subscribed: true}
	store := NewMemStore()
	r := NewRunner(bot, store, svc)
	ctx := context.Background()
	user := map[string]string{"first_name": "Х"}

	_, _ = r.Handle(ctx, Update{UserID: 3, Kind: UpdateCommand, Command: "/start", UserCtx: user})
	// non-number -> re-ask, still waiting at n_ask
	eff, err := r.Handle(ctx, Update{UserID: 3, Kind: UpdateMessage, Text: "abc", UserCtx: user})
	if err != nil {
		t.Fatal(err)
	}
	if len(eff) != 1 || eff[0].Text != "Сколько тебе лет?" {
		t.Fatalf("expected re-ask, got %+v", eff)
	}
	st, _, _ := store.Get(ctx, bot.ID, 3)
	if st.CurrentNodeID != "n_ask" {
		t.Fatalf("expected still waiting at n_ask, got %q", st.CurrentNodeID)
	}
}
