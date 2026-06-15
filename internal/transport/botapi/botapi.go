// Package botapi is the production transport: it talks to the real Telegram Bot
// API over HTTPS (long-polling) and implements the same engine.Services and
// transport.Sender boundary as the offline sandbox.
package botapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"devnulll/internal/codebox"
	"devnulll/internal/engine"
	"devnulll/internal/transport"
)

var (
	_ engine.Services  = (*Transport)(nil)
	_ transport.Sender = (*Transport)(nil)
)

// Transport drives a single bot against the live Bot API.
type Transport struct {
	client     *Client
	httpClient *http.Client // for http_request nodes (separate from API client)
	selfID     int64        // bot's own user id (getMe), to filter its own join/leave
}

func New(token string) *Transport {
	return &Transport{
		client:     &Client{token: token, base: "https://api.telegram.org", http: &http.Client{Timeout: 65 * time.Second}},
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// --- transport.Sender ---

func (t *Transport) Send(ctx context.Context, eff engine.Effect) (int64, error) {
	method, params := sendParams(eff)
	if method == "" {
		return 0, fmt.Errorf("botapi: unsupported effect %q", eff.Kind)
	}
	res, err := t.client.call(ctx, method, params)
	if err != nil {
		return 0, err
	}
	var r struct {
		MessageID int64 `json:"message_id"`
	}
	_ = json.Unmarshal(res, &r)
	return r.MessageID, nil
}

// --- engine.Services ---

func (t *Transport) IsSubscribed(ctx context.Context, channels []string, userID int64) (bool, error) {
	for _, ch := range channels {
		res, err := t.client.call(ctx, "getChatMember", map[string]any{"chat_id": ch, "user_id": userID})
		if err != nil {
			// Bot is likely not an admin of ch (or ch is invalid): gate the user.
			return false, nil
		}
		var m struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(res, &m) != nil {
			return false, nil
		}
		switch m.Status {
		case "creator", "administrator", "member", "restricted":
			// subscribed; keep checking the remaining channels
		default: // left, kicked, ...
			return false, nil
		}
	}
	return true, nil
}

func (t *Transport) DoHTTP(ctx context.Context, req engine.HTTPRequestData) (bool, map[string]string, error) {
	return transport.DoHTTP(ctx, t.httpClient, req)
}

// RefundStarPayment returns a Stars payment (refundStarPayment). Telegram
// rejects unknown or already-refunded charges; the error surfaces to the
// graph's error branch.
func (t *Transport) RefundStarPayment(ctx context.Context, userID int64, chargeID string) error {
	_, err := t.client.call(ctx, "refundStarPayment", map[string]any{
		"user_id":                    userID,
		"telegram_payment_charge_id": chargeID,
	})
	return err
}

func (t *Transport) RunCode(ctx context.Context, src string, vars, user map[string]string) (bool, error) {
	return codebox.Run(ctx, src, vars, user, codebox.DefaultTimeout)
}

// Poll runs the long-polling loop, dispatching updates until ctx is cancelled.
func (t *Transport) Poll(ctx context.Context, r *engine.Runner) error {
	// Learn our own id so we don't fire member_joined/left on the bot itself.
	// A failure here is non-fatal: selfID stays 0 and filtering is simply off.
	if t.selfID == 0 {
		if id, err := t.client.getMe(ctx); err == nil {
			t.selfID = id
		}
	}
	var offset int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		ups, err := t.client.getUpdates(ctx, offset, 30)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			time.Sleep(2 * time.Second)
			continue
		}
		for _, up := range ups {
			offset = up.UpdateID + 1
			eus, ok := toEngineUpdates(up, t.selfID)
			if !ok {
				continue
			}
			// A single Telegram update may fan out into several engine updates
			// (e.g. a batch join with multiple new members). They're dispatched
			// sequentially, preserving the one-update-at-a-time engine contract.
			for _, eu := range eus {
				// The engine emits the answerCallbackQuery effect itself (explicit
				// toast/alert or an auto-ack), so no separate ack is needed here.
				if _, err := transport.Dispatch(ctx, r, t, eu); err != nil {
					log.Printf("botapi dispatch (update %d): %v", up.UpdateID, err)
				}
			}
		}
	}
}

// --- Effect -> Bot API method mapping (pure, unit-testable) ---

func sendParams(eff engine.Effect) (string, map[string]any) {
	switch eff.Kind {
	case engine.EffSendMessage:
		// ToChat (a string chat_id/@username) targets another chat (send_to_chat);
		// otherwise the message goes to the current numeric chat.
		p := map[string]any{"text": eff.Text}
		if eff.ToChat != "" {
			p["chat_id"] = eff.ToChat
		} else {
			p["chat_id"] = eff.ChatID
		}
		if eff.ParseMode != "" {
			p["parse_mode"] = eff.ParseMode
		}
		if rm := replyMarkup(eff.Keyboard); rm != nil {
			p["reply_markup"] = rm
		}
		return "sendMessage", p
	case engine.EffSendMedia:
		method, field := mediaMethod(eff.Media)
		p := map[string]any{"chat_id": eff.ChatID}
		if eff.Media != nil {
			p[field] = eff.Media.FileRef
			if eff.Media.Caption != "" {
				p["caption"] = eff.Media.Caption
			}
		}
		return method, p
	case engine.EffEditMessage:
		p := map[string]any{"chat_id": eff.ChatID, "message_id": eff.TargetMessageID, "text": eff.Text}
		if rm := replyMarkup(eff.Keyboard); rm != nil {
			p["reply_markup"] = rm
		}
		return "editMessageText", p
	case engine.EffDeleteMessage:
		return "deleteMessage", map[string]any{"chat_id": eff.ChatID, "message_id": eff.TargetMessageID}
	case engine.EffAnswerCallback:
		p := map[string]any{"callback_query_id": eff.CallbackID}
		if eff.Text != "" {
			p["text"] = eff.Text
		}
		if eff.Alert {
			p["show_alert"] = true
		}
		return "answerCallbackQuery", p
	case engine.EffSendLocation:
		p := map[string]any{"chat_id": eff.ChatID}
		if l := eff.Location; l != nil {
			p["latitude"] = l.Lat
			p["longitude"] = l.Lon
		}
		return "sendLocation", p
	case engine.EffSendContact:
		p := map[string]any{"chat_id": eff.ChatID}
		if c := eff.Contact; c != nil {
			p["phone_number"] = c.Phone
			p["first_name"] = c.FirstName
			if c.LastName != "" {
				p["last_name"] = c.LastName
			}
		}
		return "sendContact", p
	case engine.EffSendPoll:
		p := map[string]any{"chat_id": eff.ChatID}
		if poll := eff.Poll; poll != nil {
			p["question"] = poll.Question
			p["options"] = poll.Options
			p["is_anonymous"] = poll.Anonymous
			p["allows_multiple_answers"] = poll.MultipleAnswers
		}
		return "sendPoll", p
	case engine.EffSendDice:
		p := map[string]any{"chat_id": eff.ChatID}
		if eff.Dice != nil && eff.Dice.Emoji != "" {
			p["emoji"] = eff.Dice.Emoji
		}
		return "sendDice", p
	case engine.EffChatAction:
		return "sendChatAction", map[string]any{"chat_id": eff.ChatID, "action": eff.Action}
	case engine.EffPinMessage:
		return "pinChatMessage", map[string]any{"chat_id": eff.ChatID, "message_id": eff.TargetMessageID, "disable_notification": eff.PinSilent}
	case engine.EffUnpinMessage:
		return "unpinChatMessage", map[string]any{"chat_id": eff.ChatID, "message_id": eff.TargetMessageID}
	case engine.EffAnswerPreCheckout:
		p := map[string]any{"pre_checkout_query_id": eff.PreCheckoutID, "ok": eff.PreCheckoutError == ""}
		if eff.PreCheckoutError != "" {
			p["error_message"] = eff.PreCheckoutError
		}
		return "answerPreCheckoutQuery", p
	case engine.EffSendAlbum:
		media := make([]map[string]any, 0, len(eff.Album))
		for _, m := range eff.Album {
			item := map[string]any{"type": albumType(m.Kind), "media": m.FileRef}
			if m.Caption != "" {
				item["caption"] = m.Caption
			}
			media = append(media, item)
		}
		return "sendMediaGroup", map[string]any{"chat_id": eff.ChatID, "media": media}
	case engine.EffForwardMessage:
		return "forwardMessage", map[string]any{"chat_id": eff.ToChat, "from_chat_id": eff.ChatID, "message_id": eff.TargetMessageID}
	case engine.EffCopyMessage:
		return "copyMessage", map[string]any{"chat_id": eff.ToChat, "from_chat_id": eff.ChatID, "message_id": eff.TargetMessageID}
	case engine.EffSetReaction:
		p := map[string]any{"chat_id": eff.ChatID, "message_id": eff.TargetMessageID}
		if eff.ReactionEmoji != "" {
			p["reaction"] = []map[string]any{{"type": "emoji", "emoji": eff.ReactionEmoji}}
		} else {
			p["reaction"] = []any{} // empty list removes the bot's reaction
		}
		if eff.ReactionBig {
			p["is_big"] = true
		}
		return "setMessageReaction", p
	case engine.EffSendInvoice:
		p := map[string]any{"chat_id": eff.ChatID}
		if inv := eff.Invoice; inv != nil {
			p["title"] = inv.Title
			p["description"] = inv.Description
			p["payload"] = inv.Payload
			p["currency"] = "XTR"
			p["prices"] = []map[string]any{{"label": inv.Title, "amount": inv.AmountXTR}}
		}
		return "sendInvoice", p
	default:
		return "", nil
	}
}

func mediaMethod(m *engine.SendMediaData) (method, field string) {
	kind := ""
	if m != nil {
		kind = m.Kind
	}
	switch kind {
	case "video":
		return "sendVideo", "video"
	case "animation":
		return "sendAnimation", "animation"
	case "document":
		return "sendDocument", "document"
	case "audio":
		return "sendAudio", "audio"
	case "voice":
		return "sendVoice", "voice"
	default:
		return "sendPhoto", "photo"
	}
}

// albumType maps a media kind to the InputMedia type used in sendMediaGroup.
// Albums support photo/video/document/audio (not voice/animation/sticker).
func albumType(kind string) string {
	switch kind {
	case "video":
		return "video"
	case "document":
		return "document"
	case "audio":
		return "audio"
	default:
		return "photo"
	}
}

func replyMarkup(kb *engine.Keyboard) map[string]any {
	if kb == nil || len(kb.Rows) == 0 {
		return nil
	}
	rows := make([][]map[string]any, 0, len(kb.Rows))
	for _, row := range kb.Rows {
		cells := make([]map[string]any, 0, len(row))
		for _, b := range row {
			cell := map[string]any{"text": b.Text}
			if kb.Kind == "reply" {
				if b.RequestContact {
					cell["request_contact"] = true
				}
				if b.RequestLocation {
					cell["request_location"] = true
				}
			} else {
				switch {
				case b.Pay:
					cell["pay"] = true
				case b.Callback != "":
					cell["callback_data"] = b.Callback
				case b.URL != "":
					cell["url"] = b.URL
				case b.WebApp != "":
					cell["web_app"] = map[string]any{"url": b.WebApp}
				case b.LoginURL != "":
					cell["login_url"] = map[string]any{"url": b.LoginURL}
				case b.SwitchInline != nil:
					cell["switch_inline_query"] = *b.SwitchInline
				case b.SwitchInlineCurrent != nil:
					cell["switch_inline_query_current_chat"] = *b.SwitchInlineCurrent
				}
			}
			cells = append(cells, cell)
		}
		rows = append(rows, cells)
	}
	if kb.Kind == "reply" {
		return map[string]any{"keyboard": rows, "resize_keyboard": true}
	}
	return map[string]any{"inline_keyboard": rows}
}

// --- Telegram update -> engine.Update (pure, unit-testable) ---

func toEngineUpdates(u tgUpdate, selfID int64) ([]engine.Update, bool) {
	switch {
	case u.Message != nil && u.Message.From != nil:
		m := u.Message
		eu := engine.Update{
			UserID:    m.From.ID,
			ChatID:    m.Chat.ID,
			MessageID: m.MessageID,
			UserCtx:   userCtx(m.From),
		}
		switch {
		case len(m.NewChatMembers) > 0:
			// Greet/log every joined member: emit one group_event per guest, each
			// exposing the joined member as the update's user. Skip the bot's own
			// join (that's a my_chat_member event, not a guest).
			var out []engine.Update
			for i := range m.NewChatMembers {
				nm := &m.NewChatMembers[i]
				if nm.ID == selfID {
					continue
				}
				ev := eu
				ev.Kind = engine.UpdateGroupEvent
				ev.GroupEvent = "member_joined"
				ev.UserID = nm.ID
				ev.UserCtx = userCtx(nm)
				out = append(out, ev)
			}
			if len(out) == 0 {
				return nil, false
			}
			return out, true
		case m.LeftChatMember != nil:
			lm := m.LeftChatMember
			if lm.ID == selfID { // the bot itself was removed -> my_chat_member territory
				return nil, false
			}
			eu.Kind = engine.UpdateGroupEvent
			eu.GroupEvent = "member_left"
			eu.UserID = lm.ID
			eu.UserCtx = userCtx(lm)
		case m.SuccessfulPayment != nil:
			sp := m.SuccessfulPayment
			eu.Kind = engine.UpdateSuccessfulPayment
			eu.PaymentPayload = sp.InvoicePayload
			eu.PaymentChargeID = sp.TelegramPaymentChargeID
			eu.PaymentAmount = sp.TotalAmount
			eu.PaymentCurrency = sp.Currency
		case m.WebAppData != nil:
			eu.Kind = engine.UpdateWebAppData
			eu.WebAppData = m.WebAppData.Data
		case mediaType(m) != "":
			eu.Kind = engine.UpdateMessage
			eu.MediaType = mediaType(m)
			eu.Text = m.Caption
			if len(m.Photo) > 0 { // largest size is last
				eu.MediaFileID = m.Photo[len(m.Photo)-1].FileID
			}
		case m.Location != nil:
			eu.Kind = engine.UpdateMessage
			eu.Lat = m.Location.Latitude
			eu.Lon = m.Location.Longitude
			eu.HasLocation = true
		case strings.HasPrefix(m.Text, "/"):
			eu.Kind = engine.UpdateCommand
			eu.Command, eu.Payload = splitCommand(m.Text)
		default:
			eu.Kind = engine.UpdateMessage
			eu.Text = m.Text
		}
		return []engine.Update{eu}, true
	case u.ChannelPost != nil:
		// Channel posts have no "from"; key state at the channel level (UserID 0)
		// and target the post itself so the graph can reply/react/pin it.
		cp := u.ChannelPost
		text := cp.Text
		if text == "" {
			text = cp.Caption
		}
		return []engine.Update{{
			ChatID:     cp.Chat.ID,
			MessageID:  cp.MessageID,
			Kind:       engine.UpdateGroupEvent,
			GroupEvent: "post",
			Text:       text,
		}}, true
	case u.PreCheckoutQuery != nil:
		pcq := u.PreCheckoutQuery
		return []engine.Update{{
			UserID:          pcq.From.ID,
			ChatID:          pcq.From.ID,
			UserCtx:         userCtx(&pcq.From),
			Kind:            engine.UpdatePreCheckout,
			PreCheckoutID:   pcq.ID,
			PaymentPayload:  pcq.InvoicePayload,
			PaymentAmount:   pcq.TotalAmount,
			PaymentCurrency: pcq.Currency,
		}}, true
	case u.MyChatMember != nil:
		mcm := u.MyChatMember
		return []engine.Update{{
			UserID:       mcm.From.ID,
			ChatID:       mcm.Chat.ID,
			UserCtx:      userCtx(&mcm.From),
			Kind:         engine.UpdateMyChatMember,
			MemberStatus: memberStatus(mcm.NewChatMember.Status),
		}}, true
	case u.CallbackQuery != nil:
		cq := u.CallbackQuery
		eu := engine.Update{
			UserID:     cq.From.ID,
			UserCtx:    userCtx(&cq.From),
			Kind:       engine.UpdateCallback,
			Callback:   cq.Data,
			CallbackID: cq.ID,
		}
		if cq.Message != nil {
			eu.ChatID = cq.Message.Chat.ID
			eu.MessageID = cq.Message.MessageID
		} else {
			eu.ChatID = cq.From.ID
		}
		return []engine.Update{eu}, true
	}
	return nil, false
}

// mediaType returns the media kind of a message, or "" for a plain text message.
func mediaType(m *tgMessage) string {
	switch {
	case len(m.Photo) > 0:
		return "photo"
	case len(m.Video) > 0:
		return "video"
	case len(m.Document) > 0:
		return "document"
	case len(m.Audio) > 0:
		return "audio"
	case len(m.Voice) > 0:
		return "voice"
	case len(m.Animation) > 0:
		return "animation"
	case len(m.Sticker) > 0:
		return "sticker"
	default:
		return ""
	}
}

// memberStatus maps a Telegram membership status to the bot's blocked/unblocked
// view (in private chats, blocking the bot reports "kicked").
func memberStatus(status string) string {
	switch status {
	case "member", "administrator", "creator", "restricted":
		return "unblocked"
	default: // kicked, left
		return "blocked"
	}
}

func userCtx(u *tgUser) map[string]string {
	if u == nil {
		return nil
	}
	return map[string]string{
		"id":         strconv.FormatInt(u.ID, 10),
		"first_name": u.FirstName,
		"last_name":  u.LastName,
		"username":   u.Username,
	}
}

func splitCommand(text string) (cmd, payload string) {
	parts := strings.SplitN(strings.TrimSpace(text), " ", 2)
	cmd = parts[0]
	if i := strings.Index(cmd, "@"); i >= 0 { // strip @botusername
		cmd = cmd[:i]
	}
	if len(parts) > 1 {
		payload = strings.TrimSpace(parts[1])
	}
	return cmd, payload
}

// --- minimal Telegram API types + HTTP client ---

type tgUpdate struct {
	UpdateID         int64               `json:"update_id"`
	Message          *tgMessage          `json:"message"`
	ChannelPost      *tgMessage          `json:"channel_post"`
	CallbackQuery    *tgCallback         `json:"callback_query"`
	MyChatMember     *tgChatMemberUpdate `json:"my_chat_member"`
	PreCheckoutQuery *tgPreCheckout      `json:"pre_checkout_query"`
}

type tgMessage struct {
	MessageID int64   `json:"message_id"`
	From      *tgUser `json:"from"`
	Chat      tgChat  `json:"chat"`
	Text      string  `json:"text"`
	Caption   string  `json:"caption"`
	// Photo is typed so we can extract the largest size's file_id; the other
	// media are presence markers (we only need the type, not the contents).
	Photo     []tgPhotoSize   `json:"photo"`
	Video     json.RawMessage `json:"video"`
	Document  json.RawMessage `json:"document"`
	Audio     json.RawMessage `json:"audio"`
	Voice     json.RawMessage `json:"voice"`
	Animation json.RawMessage `json:"animation"`
	Sticker   json.RawMessage `json:"sticker"`
	Location  *tgLocation     `json:"location"`
	// Service messages and special payloads.
	NewChatMembers    []tgUser             `json:"new_chat_members"`
	LeftChatMember    *tgUser              `json:"left_chat_member"`
	WebAppData        *tgWebAppData        `json:"web_app_data"`
	SuccessfulPayment *tgSuccessfulPayment `json:"successful_payment"`
}

type tgPhotoSize struct {
	FileID string `json:"file_id"`
}

type tgLocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type tgWebAppData struct {
	Data       string `json:"data"`
	ButtonText string `json:"button_text"`
}

type tgSuccessfulPayment struct {
	Currency                string `json:"currency"`
	TotalAmount             int    `json:"total_amount"`
	InvoicePayload          string `json:"invoice_payload"`
	TelegramPaymentChargeID string `json:"telegram_payment_charge_id"`
}

type tgPreCheckout struct {
	ID             string `json:"id"`
	From           tgUser `json:"from"`
	Currency       string `json:"currency"`
	TotalAmount    int    `json:"total_amount"`
	InvoicePayload string `json:"invoice_payload"`
}

type tgChatMemberUpdate struct {
	From          tgUser `json:"from"`
	Chat          tgChat `json:"chat"`
	NewChatMember struct {
		Status string `json:"status"`
	} `json:"new_chat_member"`
}

type tgUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type tgChat struct {
	ID int64 `json:"id"`
}

type tgCallback struct {
	ID      string     `json:"id"`
	From    tgUser     `json:"from"`
	Message *tgMessage `json:"message"`
	Data    string     `json:"data"`
}

// Client is a thin Bot API HTTP client.
type Client struct {
	token string
	base  string
	http  *http.Client
}

func (c *Client) call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	body, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	url := c.base + "/bot" + c.token + "/" + method
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var env struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
		ErrorCode   int             `json:"error_code"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("botapi %s: bad response: %w", method, err)
	}
	if !env.OK {
		return nil, fmt.Errorf("botapi %s: %d %s", method, env.ErrorCode, env.Description)
	}
	return env.Result, nil
}

func (c *Client) getMe(ctx context.Context) (int64, error) {
	res, err := c.call(ctx, "getMe", map[string]any{})
	if err != nil {
		return 0, err
	}
	var me struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(res, &me); err != nil {
		return 0, err
	}
	return me.ID, nil
}

// BotCommand is one entry in a bot's command list (the "/" menu).
type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// Profile is a bot's public identity editable via the Bot API (everything except
// the avatar, which only @BotFather can set — see internal/mtproto).
type Profile struct {
	Name             string       `json:"name"`
	Description      string       `json:"description"`       // shown in the empty chat ("What can this bot do?")
	ShortDescription string       `json:"short_description"` // shown on the profile page
	Commands         []BotCommand `json:"commands"`
}

func profileClient(token string) *Client {
	return &Client{token: token, base: "https://api.telegram.org", http: &http.Client{Timeout: 30 * time.Second}}
}

// GetUsername returns the bot's @username (without @), needed to select the bot
// in the @BotFather /setuserpic dialogue when setting its avatar.
func GetUsername(ctx context.Context, token string) (string, error) {
	res, err := profileClient(token).call(ctx, "getMe", map[string]any{})
	if err != nil {
		return "", err
	}
	var me struct {
		Username string `json:"username"`
	}
	if err := json.Unmarshal(res, &me); err != nil {
		return "", err
	}
	if me.Username == "" {
		return "", fmt.Errorf("bot has no username")
	}
	return me.Username, nil
}

// GetStarBalance returns the bot's current Telegram Stars balance
// (getMyStarBalance) — what the owner can withdraw via Fragment.
func GetStarBalance(ctx context.Context, token string) (int, error) {
	res, err := profileClient(token).call(ctx, "getMyStarBalance", map[string]any{})
	if err != nil {
		return 0, err
	}
	var bal struct {
		Amount int `json:"amount"`
	}
	if err := json.Unmarshal(res, &bal); err != nil {
		return 0, err
	}
	return bal.Amount, nil
}

// GetProfile reads a bot's current identity so the settings panel can show it.
func GetProfile(ctx context.Context, token string) (Profile, error) {
	c := profileClient(token)
	var p Profile
	get := func(method, field string, dst *string) error {
		res, err := c.call(ctx, method, map[string]any{})
		if err != nil {
			return err
		}
		m := map[string]string{}
		if err := json.Unmarshal(res, &m); err != nil {
			return err
		}
		*dst = m[field]
		return nil
	}
	if err := get("getMyName", "name", &p.Name); err != nil {
		return p, err
	}
	if err := get("getMyDescription", "description", &p.Description); err != nil {
		return p, err
	}
	if err := get("getMyShortDescription", "short_description", &p.ShortDescription); err != nil {
		return p, err
	}
	res, err := c.call(ctx, "getMyCommands", map[string]any{})
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(res, &p.Commands); err != nil {
		return p, err
	}
	return p, nil
}

// SetProfile writes a bot's identity (name, descriptions, commands) via the Bot
// API. The panel loads current values first, so save-all semantics are correct:
// what the user sees is what gets applied (clearing a field clears it).
func SetProfile(ctx context.Context, token string, p Profile) error {
	c := profileClient(token)
	if _, err := c.call(ctx, "setMyName", map[string]any{"name": p.Name}); err != nil {
		return err
	}
	if _, err := c.call(ctx, "setMyDescription", map[string]any{"description": p.Description}); err != nil {
		return err
	}
	if _, err := c.call(ctx, "setMyShortDescription", map[string]any{"short_description": p.ShortDescription}); err != nil {
		return err
	}
	cmds := p.Commands
	if cmds == nil {
		cmds = []BotCommand{}
	}
	if _, err := c.call(ctx, "setMyCommands", map[string]any{"commands": cmds}); err != nil {
		return err
	}
	return nil
}

// SetMenuButton points the bot's default chat menu button at a web app (the
// published Mini App). Telegram caps the button text at 64 characters.
func SetMenuButton(ctx context.Context, token, text, url string) error {
	if r := []rune(text); len(r) > 64 {
		text = string(r[:64])
	}
	if text == "" {
		text = "Open"
	}
	_, err := profileClient(token).call(ctx, "setChatMenuButton", map[string]any{
		"menu_button": map[string]any{"type": "web_app", "text": text, "web_app": map[string]any{"url": url}},
	})
	return err
}

// ResetMenuButton restores the bot's default menu button (the commands list),
// used when the last published Mini App is unpublished.
func ResetMenuButton(ctx context.Context, token string) error {
	_, err := profileClient(token).call(ctx, "setChatMenuButton", map[string]any{
		"menu_button": map[string]any{"type": "default"},
	})
	return err
}

func (c *Client) getUpdates(ctx context.Context, offset int64, timeoutSec int) ([]tgUpdate, error) {
	// my_chat_member, channel_post and pre_checkout_query are not delivered
	// unless explicitly requested. (web_app_data, service join/leave messages and
	// successful_payment all arrive within "message".)
	res, err := c.call(ctx, "getUpdates", map[string]any{
		"offset":          offset,
		"timeout":         timeoutSec,
		"allowed_updates": []string{"message", "channel_post", "callback_query", "my_chat_member", "pre_checkout_query"},
	})
	if err != nil {
		return nil, err
	}
	var ups []tgUpdate
	if err := json.Unmarshal(res, &ups); err != nil {
		return nil, err
	}
	return ups, nil
}
