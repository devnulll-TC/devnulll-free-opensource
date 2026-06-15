package botapi

import (
	"encoding/json"
	"testing"

	"devnulll/internal/engine"
)

func TestToEngineUpdateCommand(t *testing.T) {
	eu := parseUpdate(t, `{"update_id":10,"message":{"message_id":5,"from":{"id":42,"first_name":"Егор","username":"egor"},"chat":{"id":42},"text":"/start ref123"}}`)
	if eu.Kind != engine.UpdateCommand || eu.Command != "/start" || eu.Payload != "ref123" {
		t.Fatalf("command parse: %+v", eu)
	}
	if eu.UserID != 42 || eu.ChatID != 42 || eu.MessageID != 5 {
		t.Fatalf("ids: %+v", eu)
	}
	if eu.UserCtx["first_name"] != "Егор" {
		t.Fatalf("userctx: %+v", eu.UserCtx)
	}
}

func TestToEngineUpdatePhotoMessage(t *testing.T) {
	eu := parseUpdate(t, `{"update_id":12,"message":{"message_id":3,"from":{"id":8,"first_name":"P"},"chat":{"id":8},"caption":"смотри","photo":[{"file_id":"x"}]}}`)
	if eu.Kind != engine.UpdateMessage || eu.MediaType != "photo" || eu.Text != "смотри" {
		t.Fatalf("photo update: %+v", eu)
	}
	if eu.MediaFileID != "x" {
		t.Fatalf("expected photo file_id, got %q", eu.MediaFileID)
	}
}

func TestToEngineUpdateLocation(t *testing.T) {
	eu := parseUpdate(t, `{"update_id":40,"message":{"message_id":1,"from":{"id":3,"first_name":"L"},"chat":{"id":3},"location":{"latitude":55.75,"longitude":37.61}}}`)
	if eu.Kind != engine.UpdateMessage || !eu.HasLocation || eu.Lat != 55.75 || eu.Lon != 37.61 {
		t.Fatalf("location: %+v", eu)
	}
}

func TestSendParamsSendToChat(t *testing.T) {
	m, p := sendParams(engine.Effect{Kind: engine.EffSendMessage, ToChat: "@admins", Text: "hi"})
	if m != "sendMessage" || p["chat_id"] != "@admins" || p["text"] != "hi" {
		t.Fatalf("send_to_chat: %s %+v", m, p)
	}
	// without ToChat it still targets the numeric current chat
	_, p = sendParams(engine.Effect{Kind: engine.EffSendMessage, ChatID: 7, Text: "hi"})
	if p["chat_id"] != int64(7) {
		t.Fatalf("expected numeric chat_id, got %+v", p["chat_id"])
	}
}

func TestToEngineUpdateMyChatMember(t *testing.T) {
	eu := parseUpdate(t, `{"update_id":13,"my_chat_member":{"from":{"id":9,"first_name":"B"},"chat":{"id":9},"new_chat_member":{"status":"kicked"}}}`)
	if eu.Kind != engine.UpdateMyChatMember || eu.MemberStatus != "blocked" {
		t.Fatalf("my_chat_member update: %+v", eu)
	}
}

// parseUpdate is a tiny helper so each case gets a fresh struct (json.Unmarshal
// merges into an existing value, which would leak fields between cases).
func parseUpdate(t *testing.T, raw string) engine.Update {
	t.Helper()
	var u tgUpdate
	if err := json.Unmarshal([]byte(raw), &u); err != nil {
		t.Fatal(err)
	}
	eus, ok := toEngineUpdates(u, 0)
	if !ok || len(eus) == 0 {
		t.Fatalf("toEngineUpdates not ok for %s", raw)
	}
	return eus[0]
}

func TestToEngineUpdateWebAppData(t *testing.T) {
	eu := parseUpdate(t, `{"update_id":20,"message":{"message_id":1,"from":{"id":3,"first_name":"W"},"chat":{"id":3},"web_app_data":{"data":"{\"k\":1}","button_text":"Open"}}}`)
	if eu.Kind != engine.UpdateWebAppData || eu.WebAppData != `{"k":1}` {
		t.Fatalf("web_app_data: %+v", eu)
	}
}

func TestToEngineUpdateGroupEvents(t *testing.T) {
	eu := parseUpdate(t, `{"update_id":21,"message":{"message_id":1,"from":{"id":1,"first_name":"Admin"},"chat":{"id":-100},"new_chat_members":[{"id":55,"first_name":"Newbie"}]}}`)
	if eu.Kind != engine.UpdateGroupEvent || eu.GroupEvent != "member_joined" || eu.UserID != 55 || eu.UserCtx["first_name"] != "Newbie" {
		t.Fatalf("member_joined: %+v", eu)
	}

	eu = parseUpdate(t, `{"update_id":22,"message":{"message_id":1,"from":{"id":1,"first_name":"X"},"chat":{"id":-100},"left_chat_member":{"id":66,"first_name":"Gone"}}}`)
	if eu.Kind != engine.UpdateGroupEvent || eu.GroupEvent != "member_left" || eu.UserID != 66 {
		t.Fatalf("member_left: %+v", eu)
	}

	eu = parseUpdate(t, `{"update_id":23,"channel_post":{"message_id":9,"chat":{"id":-200},"text":"новость"}}`)
	if eu.Kind != engine.UpdateGroupEvent || eu.GroupEvent != "post" || eu.ChatID != -200 || eu.MessageID != 9 || eu.Text != "новость" {
		t.Fatalf("channel post: %+v", eu)
	}
}

func TestToEngineUpdateBotSelfJoinIgnored(t *testing.T) {
	parse := func(raw string, self int64) ([]engine.Update, bool) {
		var u tgUpdate // fresh per call to avoid json.Unmarshal field leakage
		if err := json.Unmarshal([]byte(raw), &u); err != nil {
			t.Fatal(err)
		}
		return toEngineUpdates(u, self)
	}

	// Only the bot (id 77) is in new_chat_members -> ignored entirely.
	if _, ok := parse(`{"update_id":30,"message":{"message_id":1,"from":{"id":1,"first_name":"Adder"},"chat":{"id":-100},"new_chat_members":[{"id":77,"first_name":"MyBot"}]}}`, 77); ok {
		t.Fatal("bot self-join must be ignored")
	}

	// Bot + a real user joined together -> greet the real user, skip the bot.
	eus, ok := parse(`{"update_id":31,"message":{"message_id":1,"from":{"id":1,"first_name":"Adder"},"chat":{"id":-100},"new_chat_members":[{"id":77,"first_name":"MyBot"},{"id":88,"first_name":"Real"}]}}`, 77)
	if !ok || len(eus) != 1 || eus[0].UserID != 88 || eus[0].UserCtx["first_name"] != "Real" {
		t.Fatalf("expected only the real user greeted, got %+v", eus)
	}

	// Bot itself removed -> ignored (it's a my_chat_member concern).
	if _, ok := parse(`{"update_id":32,"message":{"message_id":1,"from":{"id":1,"first_name":"X"},"chat":{"id":-100},"left_chat_member":{"id":77,"first_name":"MyBot"}}}`, 77); ok {
		t.Fatal("bot self-removal must be ignored")
	}

	// A batch join of several real users -> one greeting per user, in order.
	eus, ok = parse(`{"update_id":33,"message":{"message_id":1,"from":{"id":1,"first_name":"Adder"},"chat":{"id":-100},"new_chat_members":[{"id":88,"first_name":"Real"},{"id":99,"first_name":"Second"}]}}`, 77)
	if !ok || len(eus) != 2 {
		t.Fatalf("expected 2 greetings for a 2-member join, got %+v", eus)
	}
	if eus[0].UserID != 88 || eus[1].UserID != 99 {
		t.Fatalf("member ids/order wrong: %+v", eus)
	}
	for _, eu := range eus {
		if eu.Kind != engine.UpdateGroupEvent || eu.GroupEvent != "member_joined" {
			t.Fatalf("each batch-join update must be member_joined, got %+v", eu)
		}
	}
}

func TestToEngineUpdatePayments(t *testing.T) {
	eu := parseUpdate(t, `{"update_id":24,"pre_checkout_query":{"id":"pc9","from":{"id":4,"first_name":"P"},"currency":"XTR","total_amount":50,"invoice_payload":"vip"}}`)
	if eu.Kind != engine.UpdatePreCheckout || eu.PreCheckoutID != "pc9" || eu.PaymentPayload != "vip" {
		t.Fatalf("pre_checkout: %+v", eu)
	}

	eu = parseUpdate(t, `{"update_id":25,"message":{"message_id":1,"from":{"id":4,"first_name":"P"},"chat":{"id":4},"successful_payment":{"currency":"XTR","total_amount":50,"invoice_payload":"vip","telegram_payment_charge_id":"ch_1"}}}`)
	if eu.Kind != engine.UpdateSuccessfulPayment || eu.PaymentChargeID != "ch_1" || eu.PaymentAmount != 50 {
		t.Fatalf("successful_payment: %+v", eu)
	}
}

func TestSplitCommandStripsBotName(t *testing.T) {
	cmd, payload := splitCommand("/help@my_bot")
	if cmd != "/help" || payload != "" {
		t.Fatalf("got cmd=%q payload=%q", cmd, payload)
	}
}

func TestToEngineUpdateCallback(t *testing.T) {
	eu := parseUpdate(t, `{"update_id":11,"callback_query":{"id":"cb1","from":{"id":7,"first_name":"A"},"data":"open","message":{"message_id":99,"chat":{"id":7}}}}`)
	if eu.Kind != engine.UpdateCallback || eu.Callback != "open" {
		t.Fatalf("callback: %+v", eu)
	}
	if eu.ChatID != 7 || eu.MessageID != 99 {
		t.Fatalf("callback ids: %+v", eu)
	}
	if eu.CallbackID != "cb1" {
		t.Fatalf("expected callback id cb1, got %q", eu.CallbackID)
	}
}

func TestSendParamsMessage(t *testing.T) {
	eff := engine.Effect{
		Kind: engine.EffSendMessage, ChatID: 5, Text: "hi", ParseMode: "HTML",
		Keyboard: &engine.Keyboard{Kind: "inline", Rows: [][]engine.Button{{{Text: "Go", Callback: "go"}}}},
	}
	method, p := sendParams(eff)
	if method != "sendMessage" {
		t.Fatalf("method: %s", method)
	}
	if p["chat_id"] != int64(5) || p["text"] != "hi" || p["parse_mode"] != "HTML" {
		t.Fatalf("params: %+v", p)
	}
	rm, ok := p["reply_markup"].(map[string]any)
	if !ok {
		t.Fatalf("no reply_markup: %+v", p)
	}
	if _, ok := rm["inline_keyboard"]; !ok {
		t.Fatalf("expected inline_keyboard: %+v", rm)
	}
}

func TestSendParamsEditDelete(t *testing.T) {
	m, p := sendParams(engine.Effect{Kind: engine.EffEditMessage, ChatID: 1, TargetMessageID: 8, Text: "x"})
	if m != "editMessageText" || p["message_id"] != int64(8) {
		t.Fatalf("edit: %s %+v", m, p)
	}
	m, p = sendParams(engine.Effect{Kind: engine.EffDeleteMessage, ChatID: 1, TargetMessageID: 8})
	if m != "deleteMessage" || p["message_id"] != int64(8) {
		t.Fatalf("delete: %s %+v", m, p)
	}
}

func firstCell(t *testing.T, rm map[string]any, key string) map[string]any {
	t.Helper()
	rows, ok := rm[key].([][]map[string]any)
	if !ok || len(rows) == 0 || len(rows[0]) == 0 {
		t.Fatalf("no %s rows: %+v", key, rm)
	}
	return rows[0][0]
}

func TestReplyMarkupRequestContactLocation(t *testing.T) {
	rm := replyMarkup(&engine.Keyboard{Kind: "reply", Rows: [][]engine.Button{{
		{Text: "Телефон", RequestContact: true},
		{Text: "Гео", RequestLocation: true},
	}}})
	rows := rm["keyboard"].([][]map[string]any)
	if rows[0][0]["request_contact"] != true {
		t.Fatalf("request_contact missing: %+v", rows[0][0])
	}
	if rows[0][1]["request_location"] != true {
		t.Fatalf("request_location missing: %+v", rows[0][1])
	}
	if rm["resize_keyboard"] != true {
		t.Fatalf("reply keyboard should resize: %+v", rm)
	}
}

func TestReplyMarkupInlineLoginAndSwitch(t *testing.T) {
	anyChat := ""
	cur := "найти "
	rm := replyMarkup(&engine.Keyboard{Kind: "inline", Rows: [][]engine.Button{{
		{Text: "Войти", LoginURL: "https://x/login"},
		{Text: "Поделиться", SwitchInline: &anyChat},
		{Text: "Искать тут", SwitchInlineCurrent: &cur},
	}}})
	rows := rm["inline_keyboard"].([][]map[string]any)
	login, ok := rows[0][0]["login_url"].(map[string]any)
	if !ok || login["url"] != "https://x/login" {
		t.Fatalf("login_url: %+v", rows[0][0])
	}
	if v, ok := rows[0][1]["switch_inline_query"]; !ok || v != "" {
		t.Fatalf("switch_inline_query (empty) missing: %+v", rows[0][1])
	}
	if rows[0][2]["switch_inline_query_current_chat"] != "найти " {
		t.Fatalf("switch current: %+v", rows[0][2])
	}
}

func TestReplyMarkupPayButton(t *testing.T) {
	rm := replyMarkup(&engine.Keyboard{Kind: "inline", Rows: [][]engine.Button{{
		{Text: "Оплатить ⭐50", Pay: true},
	}}})
	cell := firstCell(t, rm, "inline_keyboard")
	if cell["pay"] != true {
		t.Fatalf("expected pay button, got %+v", cell)
	}
	if _, ok := cell["callback_data"]; ok {
		t.Fatalf("pay button must not carry callback_data: %+v", cell)
	}
}

func TestSendParamsAnswerCallback(t *testing.T) {
	m, p := sendParams(engine.Effect{Kind: engine.EffAnswerCallback, CallbackID: "q1", Text: "Готово", Alert: true})
	if m != "answerCallbackQuery" {
		t.Fatalf("method: %s", m)
	}
	if p["callback_query_id"] != "q1" || p["text"] != "Готово" || p["show_alert"] != true {
		t.Fatalf("answer params: %+v", p)
	}

	// Empty auto-ack: id only, no text / show_alert keys.
	m, p = sendParams(engine.Effect{Kind: engine.EffAnswerCallback, CallbackID: "q2"})
	if m != "answerCallbackQuery" || p["callback_query_id"] != "q2" {
		t.Fatalf("empty ack: %s %+v", m, p)
	}
	if _, ok := p["text"]; ok {
		t.Fatalf("empty ack must omit text: %+v", p)
	}
	if _, ok := p["show_alert"]; ok {
		t.Fatalf("empty ack must omit show_alert: %+v", p)
	}
}

func TestSendParamsRichTypes(t *testing.T) {
	if m, p := sendParams(engine.Effect{Kind: engine.EffSendLocation, ChatID: 1, Location: &engine.SendLocationData{Lat: 1.5, Lon: 2.5}}); m != "sendLocation" || p["latitude"] != 1.5 || p["longitude"] != 2.5 {
		t.Fatalf("location: %s %+v", m, p)
	}
	if m, p := sendParams(engine.Effect{Kind: engine.EffSendContact, ChatID: 1, Contact: &engine.SendContactData{Phone: "+7", FirstName: "A"}}); m != "sendContact" || p["phone_number"] != "+7" || p["first_name"] != "A" {
		t.Fatalf("contact: %s %+v", m, p)
	}
	if m, p := sendParams(engine.Effect{Kind: engine.EffSendPoll, ChatID: 1, Poll: &engine.SendPollData{Question: "Q", Options: []string{"a", "b"}, MultipleAnswers: true}}); m != "sendPoll" || p["question"] != "Q" || p["allows_multiple_answers"] != true {
		t.Fatalf("poll: %s %+v", m, p)
	}
	if m, p := sendParams(engine.Effect{Kind: engine.EffSendDice, ChatID: 1, Dice: &engine.SendDiceData{Emoji: "🎯"}}); m != "sendDice" || p["emoji"] != "🎯" {
		t.Fatalf("dice: %s %+v", m, p)
	}
	if m, p := sendParams(engine.Effect{Kind: engine.EffChatAction, ChatID: 1, Action: "typing"}); m != "sendChatAction" || p["action"] != "typing" {
		t.Fatalf("chat action: %s %+v", m, p)
	}
	if m, p := sendParams(engine.Effect{Kind: engine.EffPinMessage, ChatID: 1, TargetMessageID: 9}); m != "pinChatMessage" || p["message_id"] != int64(9) {
		t.Fatalf("pin: %s %+v", m, p)
	}
	if m, p := sendParams(engine.Effect{Kind: engine.EffUnpinMessage, ChatID: 1, TargetMessageID: 9}); m != "unpinChatMessage" || p["message_id"] != int64(9) {
		t.Fatalf("unpin: %s %+v", m, p)
	}
}

func TestSendParamsAnswerPreCheckout(t *testing.T) {
	m, p := sendParams(engine.Effect{Kind: engine.EffAnswerPreCheckout, PreCheckoutID: "pc1"})
	if m != "answerPreCheckoutQuery" || p["pre_checkout_query_id"] != "pc1" || p["ok"] != true {
		t.Fatalf("answer pre_checkout: %s %+v", m, p)
	}
}

func TestSendParamsAlbum(t *testing.T) {
	m, p := sendParams(engine.Effect{Kind: engine.EffSendAlbum, ChatID: 1, Album: []engine.SendMediaData{
		{Kind: "photo", FileRef: "f1", Caption: "cap"},
		{Kind: "video", FileRef: "f2"},
	}})
	if m != "sendMediaGroup" {
		t.Fatalf("method: %s", m)
	}
	media, ok := p["media"].([]map[string]any)
	if !ok || len(media) != 2 {
		t.Fatalf("media: %+v", p["media"])
	}
	if media[0]["type"] != "photo" || media[0]["media"] != "f1" || media[0]["caption"] != "cap" {
		t.Fatalf("item 0: %+v", media[0])
	}
	if media[1]["type"] != "video" {
		t.Fatalf("item 1: %+v", media[1])
	}
	if _, hasCaption := media[1]["caption"]; hasCaption {
		t.Fatalf("item 1 should have no caption: %+v", media[1])
	}
}

func TestSendParamsForwardCopy(t *testing.T) {
	if m, p := sendParams(engine.Effect{Kind: engine.EffForwardMessage, ChatID: 5, ToChat: "999", TargetMessageID: 7}); m != "forwardMessage" || p["chat_id"] != "999" || p["from_chat_id"] != int64(5) || p["message_id"] != int64(7) {
		t.Fatalf("forward: %s %+v", m, p)
	}
	if m, p := sendParams(engine.Effect{Kind: engine.EffCopyMessage, ChatID: 5, ToChat: "@ch", TargetMessageID: 7}); m != "copyMessage" || p["chat_id"] != "@ch" {
		t.Fatalf("copy: %s %+v", m, p)
	}
}

func TestSendParamsReaction(t *testing.T) {
	m, p := sendParams(engine.Effect{Kind: engine.EffSetReaction, ChatID: 1, TargetMessageID: 8, ReactionEmoji: "🔥", ReactionBig: true})
	if m != "setMessageReaction" {
		t.Fatalf("method: %s", m)
	}
	r, ok := p["reaction"].([]map[string]any)
	if !ok || len(r) != 1 || r[0]["type"] != "emoji" || r[0]["emoji"] != "🔥" {
		t.Fatalf("reaction: %+v", p["reaction"])
	}
	if p["is_big"] != true {
		t.Fatalf("expected is_big: %+v", p)
	}

	// empty emoji removes the reaction (empty list, no is_big)
	_, p = sendParams(engine.Effect{Kind: engine.EffSetReaction, ChatID: 1, TargetMessageID: 8})
	if r, ok := p["reaction"].([]any); !ok || len(r) != 0 {
		t.Fatalf("expected empty reaction list, got %+v", p["reaction"])
	}
	if _, ok := p["is_big"]; ok {
		t.Fatalf("removal must omit is_big: %+v", p)
	}
}

func TestSendParamsInvoiceXTR(t *testing.T) {
	m, p := sendParams(engine.Effect{Kind: engine.EffSendInvoice, ChatID: 1, Invoice: &engine.StarsInvoiceData{Title: "VIP", AmountXTR: 50, Payload: "vip"}})
	if m != "sendInvoice" || p["currency"] != "XTR" {
		t.Fatalf("invoice: %s %+v", m, p)
	}
}
