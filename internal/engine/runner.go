package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// UpdateKind classifies an incoming event.
type UpdateKind string

const (
	UpdateCommand           UpdateKind = "command"
	UpdateMessage           UpdateKind = "message"
	UpdateCallback          UpdateKind = "callback"
	UpdateMyChatMember      UpdateKind = "my_chat_member"
	UpdateWebAppData        UpdateKind = "web_app_data"
	UpdateGroupEvent        UpdateKind = "group_event"
	UpdatePreCheckout       UpdateKind = "pre_checkout"
	UpdateSuccessfulPayment UpdateKind = "successful_payment"
	UpdateWebhook           UpdateKind = "webhook" // external incoming webhook (Public API)
)

// Update is a normalized incoming event from a transport (real Bot API or the
// offline sandbox).
type Update struct {
	UserID       int64
	ChatID       int64             // destination chat (== UserID in private chats)
	MessageID    int64             // id of the message this update refers to
	UserCtx      map[string]string // user.* fields (first_name, username, ...)
	Kind         UpdateKind
	Command      string // e.g. "/start"
	Payload      string // deep-link payload for /start
	Text         string // message text / collected input
	Callback     string // inline callback data
	CallbackID   string // callback_query id, needed to answer it (empty off-Telegram)
	MediaType    string // photo/video/document/... when the message carries media
	MemberStatus string // my_chat_member: "blocked" | "unblocked"
	WebAppData   string // web_app_data: raw payload sent by the Mini App
	WebhookPayload string // webhook: raw body delivered by an external service (Public API)
	GroupEvent   string // group_event: "member_joined" | "member_left" | "post"
	MediaFileID  string // file_id of an incoming photo (for collect_input photo)

	// Incoming location (collect_input geo). HasLocation distinguishes a real
	// 0,0 from "no location attached".
	Lat         float64
	Lon         float64
	HasLocation bool

	// Payment fields (pre_checkout / successful_payment).
	PreCheckoutID   string // pre_checkout_query id, needed to approve the charge
	PaymentPayload  string // invoice payload set when the invoice was sent
	PaymentChargeID string // telegram_payment_charge_id (successful_payment only)
	PaymentAmount   int    // total amount in the smallest currency unit (XTR: whole stars)
	PaymentCurrency string // e.g. "XTR"
}

// EffectKind classifies an outbound action.
type EffectKind string

const (
	EffSendMessage       EffectKind = "send_message"
	EffSendMedia         EffectKind = "send_media"
	EffEditMessage       EffectKind = "edit_message"
	EffDeleteMessage     EffectKind = "delete_message"
	EffSendInvoice       EffectKind = "send_invoice"
	EffAnswerCallback    EffectKind = "answer_callback"
	EffSendLocation      EffectKind = "send_location"
	EffSendContact       EffectKind = "send_contact"
	EffSendPoll          EffectKind = "send_poll"
	EffSendDice          EffectKind = "send_dice"
	EffChatAction        EffectKind = "chat_action"
	EffPinMessage        EffectKind = "pin_message"
	EffUnpinMessage      EffectKind = "unpin_message"
	EffAnswerPreCheckout EffectKind = "answer_pre_checkout"
	EffSendAlbum         EffectKind = "send_album"
	EffForwardMessage    EffectKind = "forward_message"
	EffCopyMessage       EffectKind = "copy_message"
	EffSetReaction       EffectKind = "set_reaction"
)

// Effect is an outbound action the engine wants a transport to perform. The
// engine itself never talks to Telegram, which keeps it pure and testable.
type Effect struct {
	Kind            EffectKind
	ChatID          int64
	TargetMessageID int64  // edit_message / delete_message target
	CallbackID      string // answer_callback target (callback_query id)
	Text            string
	ParseMode       string
	Alert           bool   // answer_callback: modal alert vs. transient toast
	Action          string // chat_action: typing / upload_photo / ...
	Keyboard        *Keyboard
	Media           *SendMediaData
	Invoice         *StarsInvoiceData
	Location        *SendLocationData
	Contact         *SendContactData
	Poll            *SendPollData
	Dice            *SendDiceData
	PinSilent       bool   // pin_message: pin without notification
	PreCheckoutID   string // answer_pre_checkout target (pre_checkout_query id)
	PreCheckoutError string // answer_pre_checkout: non-empty declines the charge with this message

	Album         []SendMediaData // send_album: 2-10 items
	ToChat        string          // forward_message / copy_message: destination chat
	ReactionEmoji string          // set_reaction: emoji ("" removes the reaction)
	ReactionBig   bool            // set_reaction: large animation
}

// UserState is the FSM position plus session variables for one user in one bot.
type UserState struct {
	CurrentNodeID string            `json:"current_node_id"`
	Vars          map[string]string `json:"vars"`
}

// StateStore persists per-user state. The SQLite adapter lives in
// internal/database; MemStore is an in-memory implementation.
type StateStore interface {
	Get(ctx context.Context, botID string, userID int64) (UserState, bool, error)
	Set(ctx context.Context, botID string, userID int64, st UserState) error
}

// Services is the external-IO boundary: subscription checks, HTTP calls and
// sandboxed code execution. Real implementations live in the transport layer
// (code runs via internal/codebox); tests use fakes. Keeping these behind an
// interface keeps the engine pure — it never imports goja or net/http.
type Services interface {
	IsSubscribed(ctx context.Context, channels []string, userID int64) (bool, error)
	DoHTTP(ctx context.Context, req HTTPRequestData) (ok bool, vars map[string]string, err error)
	// RunCode executes a user code block. It may read/write vars in place and
	// reads user; it returns the block's boolean outcome (ok/error branch).
	RunCode(ctx context.Context, src string, vars, user map[string]string) (ok bool, err error)
	// RefundStarPayment returns a Stars payment to the user who made it.
	RefundStarPayment(ctx context.Context, userID int64, chargeID string) error
}

// Runner executes a single bot's graph.
type Runner struct {
	bot    *Bot
	store  StateStore
	svc    Services
	events EventSink  // optional; nil disables analytics recording
	mu     sync.Mutex // serializes Handle: a host may drive it from several goroutines at once
}

func NewRunner(bot *Bot, store StateStore, svc Services) *Runner {
	return &Runner{bot: bot, store: store, svc: svc}
}

// SetEventSink attaches an analytics sink; updates flowing through Handle are
// recorded best-effort. Passing nil disables recording.
func (r *Runner) SetEventSink(s EventSink) { r.events = s }

const maxSteps = 1000

type execResult struct {
	effects []Effect
	next    string
	wait    bool
}

// Handle processes one update and returns the effects to perform.
func (r *Runner) Handle(ctx context.Context, u Update) ([]Effect, error) {
	// One update at a time: some hosts drive Handle from more than one goroutine
	// (e.g. a Telegram poll loop plus a webhook-inbox poller in the hosted edition),
	// so serialize to keep per-user FSM transitions consistent. Single-threaded
	// callers (sandbox/desktop) pay a negligible uncontended lock.
	r.mu.Lock()
	defer r.mu.Unlock()

	// A pre_checkout_query must be answered within seconds or Telegram cancels
	// the payment. It carries no graph semantics, so answer it directly without
	// touching the FSM. Approve only when the checkout still matches a
	// stars_invoice node: invoices stay clickable in chat history forever, so a
	// stale one (product removed, price changed) must be declined, not charged.
	if u.Kind == UpdatePreCheckout {
		return []Effect{r.answerPreCheckout(u)}, nil
	}

	// Record the interaction for usage analytics (best-effort, before trigger
	// matching so non-matching messages still count as activity).
	if r.events != nil {
		if ev, ok := eventFor(u); ok {
			r.events.Record(ctx, r.bot.ID, ev)
		}
	}

	st, found, err := r.store.Get(ctx, r.bot.ID, u.UserID)
	if err != nil {
		return nil, err
	}
	if !found || st.Vars == nil {
		st.Vars = map[string]string{}
	}

	// The cancel command escapes any waiting node, then falls through to normal
	// trigger handling (so it can also have its own /cancel handler). We persist
	// the reset eagerly: if no trigger matches below, Handle returns without
	// saving, and the escape must still stick.
	if cc := r.bot.Settings.CancelCommand; cc != "" && u.Kind == UpdateCommand && strings.EqualFold(u.Command, cc) && st.CurrentNodeID != "" {
		st.CurrentNodeID = ""
		if err := r.store.Set(ctx, r.bot.ID, u.UserID, st); err != nil {
			return nil, err
		}
	}

	var current string
	resuming := false
	if st.CurrentNodeID != "" && r.isWaiting(st.CurrentNodeID) {
		current = st.CurrentNodeID
		resuming = true
	} else {
		current = r.matchTrigger(u)
		if current == "" {
			return nil, nil // nothing matched; ignore
		}
	}

	// A callback_query must be answered exactly once. The graph may answer it
	// explicitly (answer_callback node, e.g. a toast); otherwise we auto-ack on
	// exit so the client's loading spinner clears. CallbackID is empty off
	// Telegram (sandbox/tests), where no ack is needed.
	answered := false

	var effects []Effect
	for step := 0; step < maxSteps; step++ {
		node, ok := r.bot.Nodes[current]
		if !ok {
			return effects, fmt.Errorf("node %q not found", current)
		}
		res, err := r.exec(ctx, node, u, st.Vars, resuming)
		if err != nil {
			return effects, err
		}
		effects = append(effects, res.effects...)
		for _, e := range res.effects {
			if e.Kind == EffAnswerCallback {
				answered = true
			}
		}
		resuming = false

		if res.wait {
			st.CurrentNodeID = current
			return r.finalize(effects, u, answered), r.store.Set(ctx, r.bot.ID, u.UserID, st)
		}
		if res.next == "" {
			st.CurrentNodeID = ""
			return r.finalize(effects, u, answered), r.store.Set(ctx, r.bot.ID, u.UserID, st)
		}
		current = res.next
	}
	return effects, fmt.Errorf("graph exceeded %d steps (possible loop)", maxSteps)
}

// finalize appends an empty callback ack when the graph handled a real Telegram
// callback without answering it explicitly.
func (r *Runner) finalize(effects []Effect, u Update, answered bool) []Effect {
	if u.Kind == UpdateCallback && u.CallbackID != "" && !answered {
		effects = append(effects, Effect{Kind: EffAnswerCallback, CallbackID: u.CallbackID})
	}
	return effects
}

func (r *Runner) exec(ctx context.Context, n Node, u Update, vars map[string]string, resuming bool) (execResult, error) {
	render := func(s string) string { return Render(s, u.UserCtx, vars) }

	switch n.Type {
	case NodeTriggerCommand:
		d, err := nodeData[TriggerCommandData](n)
		if err != nil {
			return execResult{}, err
		}
		if d.PayloadVar != "" && u.Payload != "" {
			vars[d.PayloadVar] = u.Payload
		}
		return execResult{next: n.Next[OutDefault]}, nil

	case NodeTriggerText:
		return execResult{next: n.Next[OutDefault]}, nil

	case NodeTriggerMedia, NodeTriggerMyChatMember, NodeTriggerGroupEvent:
		return execResult{next: n.Next[OutDefault]}, nil

	case NodeTriggerWebAppData:
		d, err := nodeData[TriggerWebAppDataData](n)
		if err != nil {
			return execResult{}, err
		}
		if d.SaveVar != "" {
			vars[d.SaveVar] = u.WebAppData
		}
		return execResult{next: n.Next[OutDefault]}, nil

	case NodeTriggerWebhook:
		d, err := nodeData[TriggerWebhookData](n)
		if err != nil {
			return execResult{}, err
		}
		if d.SaveVar != "" {
			vars[d.SaveVar] = u.WebhookPayload
		}
		// No-code field mapping: pull dotted JSON paths from the body into vars,
		// same as the HTTP-request block's response handling.
		for k, v := range ExtractJSON([]byte(u.WebhookPayload), d.SaveTo) {
			vars[k] = v
		}
		return execResult{next: n.Next[OutDefault]}, nil

	case NodeTriggerPayment:
		setPaymentVars(vars, u)
		return execResult{next: n.Next[OutDefault]}, nil

	case NodeTriggerCallback:
		d, err := nodeData[TriggerCallbackData](n)
		if err != nil {
			return execResult{}, err
		}
		if d.SaveVar != "" {
			val := u.Callback
			if d.Mode == "prefix" {
				val = strings.TrimPrefix(val, d.Data) // capture just the payload (e.g. "42" from "item:42")
			}
			vars[d.SaveVar] = val
		}
		return execResult{next: n.Next[OutDefault]}, nil

	case NodeSendMessage:
		d, err := nodeData[SendMessageData](n)
		if err != nil {
			return execResult{}, err
		}
		return execResult{
			effects: []Effect{{Kind: EffSendMessage, ChatID: u.ChatID, Text: render(d.Text), ParseMode: d.ParseMode, Keyboard: d.Keyboard}},
			next:    n.Next[OutDefault],
		}, nil

	case NodeDynamicKeyboard:
		d, err := nodeData[DynamicKeyboardData](n)
		if err != nil {
			return execResult{}, err
		}
		text := render(d.Text) // rendered before the item context is injected
		kb := buildDynamicKeyboard(d, getList(vars, d.List), vars, render)
		return execResult{
			effects: []Effect{{Kind: EffSendMessage, ChatID: u.ChatID, Text: text, ParseMode: d.ParseMode, Keyboard: kb}},
			next:    n.Next[OutDefault],
		}, nil

	case NodeSendToChat:
		d, err := nodeData[SendToChatData](n)
		if err != nil {
			return execResult{}, err
		}
		// Reuses EffSendMessage but targets a string chat via ToChat.
		return execResult{
			effects: []Effect{{Kind: EffSendMessage, ToChat: render(d.ToChat), Text: render(d.Text), ParseMode: d.ParseMode, Keyboard: d.Keyboard}},
			next:    n.Next[OutDefault],
		}, nil

	case NodeSendMedia:
		d, err := nodeData[SendMediaData](n)
		if err != nil {
			return execResult{}, err
		}
		md := *d
		md.Caption = render(d.Caption)
		return execResult{
			effects: []Effect{{Kind: EffSendMedia, ChatID: u.ChatID, Media: &md}},
			next:    n.Next[OutDefault],
		}, nil

	case NodeEditMessage:
		d, err := nodeData[EditMessageData](n)
		if err != nil {
			return execResult{}, err
		}
		return execResult{
			effects: []Effect{{Kind: EffEditMessage, ChatID: u.ChatID, TargetMessageID: u.MessageID, Text: render(d.Text), Keyboard: d.Keyboard}},
			next:    n.Next[OutDefault],
		}, nil

	case NodeDeleteMessage:
		return execResult{
			effects: []Effect{{Kind: EffDeleteMessage, ChatID: u.ChatID, TargetMessageID: u.MessageID}},
			next:    n.Next[OutDefault],
		}, nil

	case NodeAnswerCallback:
		d, err := nodeData[AnswerCallbackData](n)
		if err != nil {
			return execResult{}, err
		}
		return execResult{
			effects: []Effect{{Kind: EffAnswerCallback, CallbackID: u.CallbackID, Text: render(d.Text), Alert: d.Alert}},
			next:    n.Next[OutDefault],
		}, nil

	case NodeSendLocation:
		d, err := nodeData[SendLocationData](n)
		if err != nil {
			return execResult{}, err
		}
		loc := *d
		return execResult{effects: []Effect{{Kind: EffSendLocation, ChatID: u.ChatID, Location: &loc}}, next: n.Next[OutDefault]}, nil

	case NodeSendContact:
		d, err := nodeData[SendContactData](n)
		if err != nil {
			return execResult{}, err
		}
		c := SendContactData{Phone: render(d.Phone), FirstName: render(d.FirstName), LastName: render(d.LastName)}
		return execResult{effects: []Effect{{Kind: EffSendContact, ChatID: u.ChatID, Contact: &c}}, next: n.Next[OutDefault]}, nil

	case NodeSendPoll:
		d, err := nodeData[SendPollData](n)
		if err != nil {
			return execResult{}, err
		}
		p := SendPollData{Question: render(d.Question), Anonymous: d.Anonymous, MultipleAnswers: d.MultipleAnswers}
		for _, o := range d.Options {
			p.Options = append(p.Options, render(o))
		}
		return execResult{effects: []Effect{{Kind: EffSendPoll, ChatID: u.ChatID, Poll: &p}}, next: n.Next[OutDefault]}, nil

	case NodeSendDice:
		d, err := nodeData[SendDiceData](n)
		if err != nil {
			return execResult{}, err
		}
		dice := *d
		return execResult{effects: []Effect{{Kind: EffSendDice, ChatID: u.ChatID, Dice: &dice}}, next: n.Next[OutDefault]}, nil

	case NodeChatAction:
		d, err := nodeData[ChatActionData](n)
		if err != nil {
			return execResult{}, err
		}
		return execResult{effects: []Effect{{Kind: EffChatAction, ChatID: u.ChatID, Action: d.Action}}, next: n.Next[OutDefault]}, nil

	case NodePinMessage:
		d, err := nodeData[PinMessageData](n)
		if err != nil {
			return execResult{}, err
		}
		return execResult{effects: []Effect{{Kind: EffPinMessage, ChatID: u.ChatID, TargetMessageID: u.MessageID, PinSilent: d.DisableNotification}}, next: n.Next[OutDefault]}, nil

	case NodeUnpinMessage:
		return execResult{effects: []Effect{{Kind: EffUnpinMessage, ChatID: u.ChatID, TargetMessageID: u.MessageID}}, next: n.Next[OutDefault]}, nil

	case NodeSendAlbum:
		d, err := nodeData[SendAlbumData](n)
		if err != nil {
			return execResult{}, err
		}
		items := make([]SendMediaData, 0, len(d.Items))
		for _, it := range d.Items {
			ci := it
			ci.Caption = render(it.Caption)
			items = append(items, ci)
		}
		return execResult{effects: []Effect{{Kind: EffSendAlbum, ChatID: u.ChatID, Album: items}}, next: n.Next[OutDefault]}, nil

	case NodeForwardMessage:
		d, err := nodeData[ForwardMessageData](n)
		if err != nil {
			return execResult{}, err
		}
		return execResult{effects: []Effect{{Kind: EffForwardMessage, ChatID: u.ChatID, ToChat: render(d.ToChat), TargetMessageID: u.MessageID}}, next: n.Next[OutDefault]}, nil

	case NodeCopyMessage:
		d, err := nodeData[CopyMessageData](n)
		if err != nil {
			return execResult{}, err
		}
		return execResult{effects: []Effect{{Kind: EffCopyMessage, ChatID: u.ChatID, ToChat: render(d.ToChat), TargetMessageID: u.MessageID}}, next: n.Next[OutDefault]}, nil

	case NodeSetReaction:
		d, err := nodeData[SetReactionData](n)
		if err != nil {
			return execResult{}, err
		}
		return execResult{effects: []Effect{{Kind: EffSetReaction, ChatID: u.ChatID, TargetMessageID: u.MessageID, ReactionEmoji: d.Emoji, ReactionBig: d.Big}}, next: n.Next[OutDefault]}, nil

	case NodeSetVariable:
		d, err := nodeData[SetVariableData](n)
		if err != nil {
			return execResult{}, err
		}
		val := render(d.Value)
		switch d.Op {
		case "", "set":
			vars[d.Name] = val
		default:
			vars[d.Name] = applyArithmetic(vars[d.Name], d.Op, val)
		}
		return execResult{next: n.Next[OutDefault]}, nil

	case NodeListOp:
		d, err := nodeData[ListOpData](n)
		if err != nil {
			return execResult{}, err
		}
		applyListOp(vars, d, render)
		return execResult{next: n.Next[OutDefault]}, nil

	case NodeCondition:
		d, err := nodeData[ConditionData](n)
		if err != nil {
			return execResult{}, err
		}
		key := OutFalse
		if evalCondition(render(d.Left), d.Op, render(d.Right)) {
			key = OutTrue
		}
		return execResult{next: n.Next[key]}, nil

	case NodeRandomBranch:
		d, err := nodeData[RandomBranchData](n)
		if err != nil {
			return execResult{}, err
		}
		return execResult{next: n.Next[pickWeighted(d.Weights)]}, nil

	case NodeDelay:
		// Durable, long delays need a persistent scheduler that survives restarts;
		// the in-process engine just passes through to the next node immediately.
		return execResult{next: n.Next[OutDefault]}, nil

	case NodeGoto:
		d, err := nodeData[GotoData](n)
		if err != nil {
			return execResult{}, err
		}
		return execResult{next: d.Target}, nil

	case NodeCollectInput:
		d, err := nodeData[CollectInputData](n)
		if err != nil {
			return execResult{}, err
		}
		if !resuming {
			return execResult{
				effects: []Effect{{Kind: EffSendMessage, ChatID: u.ChatID, Text: render(d.Prompt)}},
				wait:    true,
			}, nil
		}
		if val, ok := collectValue(d.InputType, u); ok {
			vars[d.VarName] = val
			return execResult{next: n.Next[OutOK]}, nil
		}
		if next := n.Next[OutInvalid]; next != "" {
			return execResult{next: next}, nil
		}
		// No invalid branch: re-ask and keep waiting.
		return execResult{
			effects: []Effect{{Kind: EffSendMessage, ChatID: u.ChatID, Text: render(d.Prompt)}},
			wait:    true,
		}, nil

	case NodeForcedSubscription:
		d, err := nodeData[ForcedSubscriptionData](n)
		if err != nil {
			return execResult{}, err
		}
		sub, err := r.svc.IsSubscribed(ctx, d.Channels, u.UserID)
		if err != nil {
			return execResult{}, err
		}
		if sub {
			return execResult{next: n.Next[OutSubscribed]}, nil
		}
		kb := &Keyboard{Kind: "inline", Rows: [][]Button{{{Text: d.RecheckButton, Callback: "recheck"}}}}
		return execResult{
			effects: []Effect{{Kind: EffSendMessage, ChatID: u.ChatID, Text: render(d.Message), Keyboard: kb}},
			wait:    true,
		}, nil

	case NodeHTTPRequest:
		d, err := nodeData[HTTPRequestData](n)
		if err != nil {
			return execResult{}, err
		}
		ok, hv, err := r.svc.DoHTTP(ctx, *d)
		if err != nil {
			return execResult{}, err
		}
		for k, v := range hv {
			vars[k] = v
		}
		key := OutError
		if ok {
			key = OutOK
		}
		return execResult{next: n.Next[key]}, nil

	case NodeStarsInvoice:
		d, err := nodeData[StarsInvoiceData](n)
		if err != nil {
			return execResult{}, err
		}
		if !resuming {
			inv := *d
			if inv.Payload == "" {
				// Bot API requires a non-empty payload, and validation needs a
				// stable product id; the node id is both.
				inv.Payload = n.ID
			}
			return execResult{
				effects: []Effect{{Kind: EffSendInvoice, ChatID: u.ChatID, Invoice: &inv}},
				wait:    true,
			}, nil
		}
		// Only a successful payment advances; any other message while the invoice
		// is open keeps the user parked here (typing ≠ paying).
		if u.Kind != UpdateSuccessfulPayment {
			return execResult{wait: true}, nil
		}
		setPaymentVars(vars, u)
		return execResult{next: n.Next[OutPaid]}, nil

	case NodeRefundPayment:
		d, err := nodeData[RefundPaymentData](n)
		if err != nil {
			return execResult{}, err
		}
		charge := strings.TrimSpace(render(d.ChargeID))
		if charge == "" {
			charge = vars["_payment_charge_id"]
		}
		if charge == "" {
			vars["_refund_error"] = "no payment to refund"
			return execResult{next: n.Next[OutError]}, nil
		}
		if err := r.svc.RefundStarPayment(ctx, u.UserID, charge); err != nil {
			// Telegram rejections (already refunded, charge not found) route to
			// the error branch; the bot stays up.
			vars["_refund_error"] = err.Error()
			return execResult{next: n.Next[OutError]}, nil
		}
		return execResult{next: n.Next[OutOK]}, nil

	case NodeCode:
		d, err := nodeData[CodeData](n)
		if err != nil {
			return execResult{}, err
		}
		ok, runErr := r.svc.RunCode(ctx, d.Source, vars, u.UserCtx)
		if runErr != nil {
			// Execution errors route to the error branch (the bot stays up);
			// the message is exposed for debugging in the sandbox/logs.
			vars["_code_error"] = runErr.Error()
			return execResult{next: n.Next[OutError]}, nil
		}
		key := OutError
		if ok {
			key = OutOK
		}
		return execResult{next: n.Next[key]}, nil

	default:
		return execResult{}, fmt.Errorf("node %q: unsupported type %q", n.ID, n.Type)
	}
}

func (r *Runner) isWaiting(nodeID string) bool {
	n, ok := r.bot.Nodes[nodeID]
	if !ok {
		return false
	}
	switch n.Type {
	case NodeCollectInput, NodeForcedSubscription, NodeStarsInvoice:
		return true
	}
	return false
}

// matchTrigger picks the trigger node for an update. When several match, the
// most specific wins (lower rank), ties broken by node id — so selection is
// deterministic regardless of map iteration order.
func (r *Runner) matchTrigger(u Update) string {
	best := ""
	bestRank := int(^uint(0) >> 1) // max int
	for id, n := range r.bot.Nodes {
		rank, ok := triggerMatch(n, u)
		if !ok {
			continue
		}
		if rank < bestRank || (rank == bestRank && (best == "" || id < best)) {
			best, bestRank = id, rank
		}
	}
	return best
}

// triggerMatch reports whether node n matches update u, and a specificity rank
// (lower = more specific, so an exact match beats a catch-all "any").
func triggerMatch(n Node, u Update) (int, bool) {
	switch n.Type {
	case NodeTriggerCommand:
		if u.Kind != UpdateCommand {
			return 0, false
		}
		d, err := nodeData[TriggerCommandData](n)
		if err == nil && strings.EqualFold(d.Command, u.Command) {
			return 0, true
		}
	case NodeTriggerCallback:
		if u.Kind != UpdateCallback {
			return 0, false
		}
		d, err := nodeData[TriggerCallbackData](n)
		if err == nil && matchCallback(d, u.Callback) {
			return rankSpecific(d.Mode == "any", 0, 5), true
		}
	case NodeTriggerMyChatMember:
		if u.Kind != UpdateMyChatMember {
			return 0, false
		}
		d, err := nodeData[TriggerMyChatMemberData](n)
		if err == nil && (d.Event == "" || d.Event == u.MemberStatus) {
			return 1, true
		}
	case NodeTriggerText:
		// A text trigger matches only genuine text messages: media (even with a
		// caption) belongs to trigger_media, and a location/empty message is not
		// text. Without this gate a catch-all "any" handler fired on photos,
		// locations and empty updates (all of them arrive as UpdateMessage).
		if u.Kind != UpdateMessage || u.MediaType != "" || u.HasLocation || u.Text == "" {
			return 0, false
		}
		d, err := nodeData[TriggerTextData](n)
		if err == nil && matchText(d, u.Text) {
			return rankSpecific(d.Mode == "any", 2, 7), true
		}
	case NodeTriggerMedia:
		if u.Kind != UpdateMessage || u.MediaType == "" {
			return 0, false
		}
		d, err := nodeData[TriggerMediaData](n)
		if err == nil && (d.MediaType == "" || d.MediaType == u.MediaType) {
			return rankSpecific(d.MediaType == "", 3, 8), true
		}
	case NodeTriggerWebAppData:
		if u.Kind == UpdateWebAppData {
			return 1, true
		}
	case NodeTriggerWebhook:
		if u.Kind == UpdateWebhook {
			return 1, true
		}
	case NodeTriggerGroupEvent:
		if u.Kind != UpdateGroupEvent {
			return 0, false
		}
		d, err := nodeData[TriggerGroupEventData](n)
		if err == nil && (d.Event == "" || d.Event == u.GroupEvent) {
			return rankSpecific(d.Event == "", 1, 6), true
		}
	case NodeTriggerPayment:
		if u.Kind == UpdateSuccessfulPayment {
			return 1, true
		}
	}
	return 0, false
}

func rankSpecific(isCatchAll bool, specific, catchAll int) int {
	if isCatchAll {
		return catchAll
	}
	return specific
}

func matchCallback(d *TriggerCallbackData, data string) bool {
	switch d.Mode {
	case "any":
		return true
	case "prefix":
		return strings.HasPrefix(data, d.Data)
	default: // exact
		return data == d.Data
	}
}

func matchText(d *TriggerTextData, text string) bool {
	switch d.Mode {
	case "any":
		return true
	case "contains":
		return strings.Contains(text, d.Match)
	case "regex":
		re, err := regexp.Compile(d.Match)
		return err == nil && re.MatchString(text)
	default: // exact
		return text == d.Match
	}
}

func evalCondition(left, op, right string) bool {
	switch op {
	case "==":
		return left == right
	case "!=":
		return left != right
	case "contains":
		return strings.Contains(left, right)
	}
	lf, lerr := strconv.ParseFloat(strings.TrimSpace(left), 64)
	rf, rerr := strconv.ParseFloat(strings.TrimSpace(right), 64)
	if lerr != nil || rerr != nil {
		return false
	}
	switch op {
	case ">":
		return lf > rf
	case ">=":
		return lf >= rf
	case "<":
		return lf < rf
	case "<=":
		return lf <= rf
	}
	return false
}

// applyArithmetic computes `current <op> operand` numerically. Unparseable
// operands read as 0; division by zero leaves the current value unchanged.
func applyArithmetic(current, op, operand string) string {
	cur := parseNum(current)
	val := parseNum(operand)
	var res float64
	switch op {
	case "add":
		res = cur + val
	case "sub":
		res = cur - val
	case "mul":
		res = cur * val
	case "div":
		if val == 0 {
			return formatNum(cur)
		}
		res = cur / val
	default:
		return operand // unknown op: behave like "set"
	}
	return formatNum(res)
}

func parseNum(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f // 0 on empty/non-numeric
}

// getList and setList are the entire storage boundary for collections. Lists
// live as a JSON array of strings inside the user's vars, so they persist with
// state for free and need no schema change. If a specific collection ever needs
// a different backend (e.g. a table for cross-user queries), swap these two
// functions — the list_op block contract and graph logic stay untouched.
func getList(vars map[string]string, name string) []string {
	raw := vars[name]
	if raw == "" {
		return nil
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil // malformed value reads as empty; the bot never crashes on it
	}
	return list
}

func setList(vars map[string]string, name string, list []string) {
	if list == nil {
		list = []string{}
	}
	b, _ := json.Marshal(list)
	vars[name] = string(b)
}

// applyListOp runs one list_op against the user's vars. Mutations rewrite the
// list; queries write their result into SaveTo (no-op if SaveTo is empty).
func applyListOp(vars map[string]string, d *ListOpData, render func(string) string) {
	list := getList(vars, d.List)
	switch d.Op {
	case "append":
		setList(vars, d.List, append(list, render(d.Value)))
	case "prepend":
		setList(vars, d.List, append([]string{render(d.Value)}, list...))
	case "remove":
		target := render(d.Value)
		next := make([]string, 0, len(list))
		for _, x := range list {
			if x != target {
				next = append(next, x)
			}
		}
		setList(vars, d.List, next)
	case "clear":
		setList(vars, d.List, []string{})
	case "length":
		if d.SaveTo != "" {
			vars[d.SaveTo] = strconv.Itoa(len(list))
		}
	case "get":
		if d.SaveTo != "" {
			idx := int(parseNum(render(d.Value)))
			v := ""
			if idx >= 0 && idx < len(list) {
				v = list[idx]
			}
			vars[d.SaveTo] = v
		}
	case "join":
		if d.SaveTo != "" {
			sep := d.Separator
			if sep == "" {
				sep = ", "
			}
			vars[d.SaveTo] = strings.Join(list, sep)
		}
	case "contains":
		if d.SaveTo != "" {
			target := render(d.Value)
			found := false
			for _, x := range list {
				if x == target {
					found = true
					break
				}
			}
			vars[d.SaveTo] = strconv.FormatBool(found)
		}
	}
}

// maxCallbackBytes is Telegram's hard limit on inline button callback_data;
// exceeding it rejects the whole sendMessage, so dynamic callbacks are capped.
const maxCallbackBytes = 64

// buildDynamicKeyboard renders one inline button per list element, exposing the
// element as {{var._item}} and its position as {{var._index}} while rendering.
// Those reserved vars are restored afterwards so iteration leaves no trace.
// Callbacks are capped at 64 bytes (Telegram's limit) — prefer {{var._index}}
// over {{var._item}} in callbacks for long values.
func buildDynamicKeyboard(d *DynamicKeyboardData, list []string, vars map[string]string, render func(string) string) *Keyboard {
	cols := d.Columns
	if cols < 1 {
		cols = 1
	}
	origItem, hadItem := vars["_item"]
	origIdx, hadIdx := vars["_index"]

	kb := &Keyboard{Kind: "inline"}
	var row []Button
	for i, el := range list {
		vars["_item"] = el
		vars["_index"] = strconv.Itoa(i)
		b := Button{Text: render(d.ButtonText)}
		if cb := render(d.ButtonCallback); cb != "" {
			b.Callback = truncateBytes(cb, maxCallbackBytes)
		}
		row = append(row, b)
		if len(row) >= cols {
			kb.Rows = append(kb.Rows, row)
			row = nil
		}
	}
	if len(row) > 0 {
		kb.Rows = append(kb.Rows, row)
	}

	if hadItem {
		vars["_item"] = origItem
	} else {
		delete(vars, "_item")
	}
	if hadIdx {
		vars["_index"] = origIdx
	} else {
		delete(vars, "_index")
	}
	return kb
}

// truncateBytes caps s at max bytes without splitting a UTF-8 rune.
func truncateBytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

// setPaymentVars exposes a successful payment's details under the reserved
// _payment_* variables so the graph can branch on what was bought / how much.
// answerPreCheckout approves the checkout only when its payload, price and
// currency match a stars_invoice node in the current graph; anything else is
// declined with a user-facing message (Telegram shows it as an alert).
func (r *Runner) answerPreCheckout(u Update) Effect {
	eff := Effect{Kind: EffAnswerPreCheckout, PreCheckoutID: u.PreCheckoutID}
	for _, n := range r.bot.Nodes {
		if n.Type != NodeStarsInvoice {
			continue
		}
		d, err := nodeData[StarsInvoiceData](n)
		if err != nil {
			continue
		}
		payload := d.Payload
		if payload == "" {
			payload = n.ID
		}
		if payload == u.PaymentPayload && d.AmountXTR == u.PaymentAmount && u.PaymentCurrency == "XTR" {
			return eff
		}
	}
	eff.PreCheckoutError = "This invoice is no longer valid. Please request a fresh one from the bot."
	return eff
}

func setPaymentVars(vars map[string]string, u Update) {
	vars["_payment_payload"] = u.PaymentPayload
	vars["_payment_amount"] = strconv.Itoa(u.PaymentAmount)
	vars["_payment_charge_id"] = u.PaymentChargeID
	vars["_payment_currency"] = u.PaymentCurrency
}

// formatNum renders whole numbers without a decimal point so counters read as
// "1", "2", ... rather than "1.000000".
func formatNum(f float64) string {
	if !math.IsInf(f, 0) && !math.IsNaN(f) && f == math.Trunc(f) {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// collectValue validates an incoming update against the requested input type
// and returns the value to store. Text-like types (text/number/email/phone)
// read u.Text; photo stores the file_id; geo stores "lat,lon". A failed check
// returns ok=false so collect_input routes to its invalid/re-ask path.
func collectValue(inputType string, u Update) (string, bool) {
	switch inputType {
	case "photo":
		if u.MediaType == "photo" && u.MediaFileID != "" {
			return u.MediaFileID, true
		}
		return "", false
	case "geo":
		if u.HasLocation {
			return fmt.Sprintf("%g,%g", u.Lat, u.Lon), true
		}
		return "", false
	default:
		v := strings.TrimSpace(u.Text)
		return v, validateInput(inputType, v)
	}
}

func validateInput(typ, v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	switch typ {
	case "number":
		_, err := strconv.ParseFloat(v, 64)
		return err == nil
	case "email":
		at := strings.Index(v, "@")
		return at > 0 && strings.LastIndex(v, ".") > at && !strings.ContainsAny(v, " \t")
	case "phone":
		digits := 0
		for _, c := range v {
			if c >= '0' && c <= '9' {
				digits++
			}
		}
		return digits >= 7
	default:
		return true
	}
}

func pickWeighted(weights map[string]int) string {
	total := 0
	for _, w := range weights {
		if w > 0 {
			total += w
		}
	}
	if total == 0 {
		return OutDefault
	}
	x := rand.Intn(total)
	for k, w := range weights {
		if w <= 0 {
			continue
		}
		if x < w {
			return k
		}
		x -= w
	}
	return OutDefault
}

// nodeData decodes a node's Data into the typed struct *T.
func nodeData[T any](n Node) (*T, error) {
	d, err := n.DecodeData()
	if err != nil {
		return nil, err
	}
	t, ok := d.(*T)
	if !ok {
		return nil, fmt.Errorf("node %q: unexpected data shape", n.ID)
	}
	return t, nil
}
