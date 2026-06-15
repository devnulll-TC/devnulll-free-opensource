// Package engine defines the bot configuration contract and the interpreter
// that executes it. The config is a config-driven runtime (no codegen): a bot
// is fully described as data, and one engine executes that data.
//
// This file is the LOCKED schema contract (see SCOPE.md → "Constructor").
// Editor and runtime read the same structures, so they never drift.
package engine

import (
	"encoding/json"
	"fmt"
)

// SchemaVersion is the current config schema version.
const SchemaVersion = 1

// Config is the top-level envelope persisted per project.
type Config struct {
	SchemaVersion int     `json:"schema_version"`
	Project       Project `json:"project"`
	Bots          []Bot   `json:"bots"`
}

type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Bot is a single Telegram bot built in the constructor.
type Bot struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Username string `json:"username"`
	// TokenRef points to the raw token in the encrypted store (keyring://...).
	// The raw token is NEVER stored in the config so it is safe to export/share.
	TokenRef  string          `json:"token_ref"`
	StartNode string          `json:"start_node"`
	Settings  BotSettings     `json:"settings"`
	Nodes     map[string]Node `json:"nodes"`
}

type BotSettings struct {
	RateLimit *RateLimit `json:"rate_limit,omitempty"`
	// CancelCommand, when set (e.g. "/cancel"), lets a user escape any waiting
	// node (a form, a subscription gate, an open invoice): the command resets the
	// FSM position and is then handled normally (so it may have its own trigger).
	CancelCommand string `json:"cancel_command,omitempty"`
}

// RateLimit is the per-user token bucket (anti /start-spam), enforced by the host
// runtime.
type RateLimit struct {
	RPS   float64 `json:"rps"`
	Burst int     `json:"burst"`
}

// Node is one block in the graph. Edges live in Next, keyed by outcome name
// (e.g. "default", "true"/"false", "ok"/"error"). Type-specific fields live in
// Data and are decoded via DecodeData.
type Node struct {
	ID       string            `json:"id"`
	Type     NodeType          `json:"type"`
	Data     json.RawMessage   `json:"data"`
	Next     map[string]string `json:"next"`
	Position Position          `json:"position"`
}

type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// NodeType discriminates the block kind and which Data struct applies.
type NodeType string

const (
	NodeTriggerCommand      NodeType = "trigger_command"
	NodeTriggerText         NodeType = "trigger_text"
	NodeTriggerCallback     NodeType = "trigger_callback"
	NodeTriggerMedia        NodeType = "trigger_media"
	NodeTriggerMyChatMember NodeType = "trigger_my_chat_member"
	NodeTriggerWebAppData   NodeType = "trigger_web_app_data"
	NodeTriggerGroupEvent   NodeType = "trigger_group_event"
	NodeTriggerPayment      NodeType = "trigger_payment" // Telegram Stars payment received
	// NodeTriggerWebhook fires on an incoming webhook update. That update is only
	// produced by the hosted edition's Public API (it enqueues external requests
	// for the bot to pick up). This open build has no such source, so the type is
	// kept for config round-tripping but never triggers — it is not in the palette
	// catalog (see catalog.serverOnlyTypes).
	NodeTriggerWebhook NodeType = "trigger_webhook"
	NodeSendMessage         NodeType = "send_message"
	NodeSendMedia           NodeType = "send_media"
	NodeEditMessage         NodeType = "edit_message"
	NodeDeleteMessage       NodeType = "delete_message"
	NodeAnswerCallback      NodeType = "answer_callback"
	NodeSendLocation        NodeType = "send_location"
	NodeSendContact         NodeType = "send_contact"
	NodeSendPoll            NodeType = "send_poll"
	NodeSendDice            NodeType = "send_dice"
	NodeChatAction          NodeType = "chat_action"
	NodePinMessage          NodeType = "pin_message"
	NodeUnpinMessage        NodeType = "unpin_message"
	NodeSendAlbum           NodeType = "send_album"
	NodeForwardMessage      NodeType = "forward_message"
	NodeCopyMessage         NodeType = "copy_message"
	NodeSetReaction         NodeType = "set_reaction"
	NodeDynamicKeyboard     NodeType = "dynamic_keyboard"
	NodeSendToChat          NodeType = "send_to_chat"
	NodeCollectInput        NodeType = "collect_input"
	NodeCondition           NodeType = "condition"
	NodeSetVariable         NodeType = "set_variable"
	NodeListOp              NodeType = "list_op"
	NodeRandomBranch        NodeType = "random_branch"
	NodeDelay               NodeType = "delay"
	NodeForcedSubscription  NodeType = "forced_subscription"
	NodeHTTPRequest         NodeType = "http_request"
	NodeCode                NodeType = "code"
	NodeStarsInvoice        NodeType = "stars_invoice"  // Telegram Stars invoice (XTR)
	NodeRefundPayment       NodeType = "refund_payment" // refund a Stars payment
	NodeGoto                NodeType = "goto"
)

// AllNodeTypes lists every supported node type. It is the canonical registry:
// DecodeData must handle each, and the block catalog must describe each (a test
// enforces both), so adding a block without wiring it up fails loudly.
var AllNodeTypes = []NodeType{
	NodeTriggerCommand, NodeTriggerText, NodeTriggerCallback, NodeTriggerMedia, NodeTriggerMyChatMember,
	NodeTriggerWebAppData, NodeTriggerGroupEvent, NodeTriggerPayment, NodeTriggerWebhook,
	NodeSendMessage, NodeSendMedia, NodeEditMessage, NodeDeleteMessage, NodeAnswerCallback,
	NodeSendLocation, NodeSendContact, NodeSendPoll, NodeSendDice, NodeChatAction,
	NodePinMessage, NodeUnpinMessage,
	NodeSendAlbum, NodeForwardMessage, NodeCopyMessage, NodeSetReaction, NodeDynamicKeyboard, NodeSendToChat,
	NodeCollectInput, NodeCondition, NodeSetVariable, NodeListOp, NodeRandomBranch, NodeDelay,
	NodeForcedSubscription, NodeHTTPRequest, NodeCode, NodeStarsInvoice, NodeRefundPayment, NodeGoto,
}

// Common outcome (edge) keys used in Node.Next.
const (
	OutDefault       = "default"
	OutTrue          = "true"
	OutFalse         = "false"
	OutOK            = "ok"
	OutInvalid       = "invalid"
	OutError         = "error"
	OutSubscribed    = "subscribed"
	OutNotSubscribed = "not_subscribed"
	OutPaid          = "paid"
	OutFailed        = "failed"
)

// --- Keyboards -------------------------------------------------------------

// Button is a single keyboard button. Which action field applies depends on the
// keyboard kind: reply keyboards use RequestContact/RequestLocation; inline
// keyboards use Callback/URL/WebApp/LoginURL/SwitchInline*. The renderer ignores
// fields that don't match the keyboard kind.
type Button struct {
	Text     string `json:"text"`
	Callback string `json:"callback,omitempty"`
	URL      string `json:"url,omitempty"`
	WebApp   string `json:"web_app,omitempty"`

	// Reply-keyboard requests (ask the user to share data).
	RequestContact  bool `json:"request_contact,omitempty"`
	RequestLocation bool `json:"request_location,omitempty"`

	// Inline-only. LoginURL is the Telegram Login widget target. SwitchInline*
	// are pointers so an empty query (open the picker with no text) is
	// distinguishable from "not set". Pay marks the invoice pay button (only
	// valid as the first button of a sendInvoice keyboard).
	LoginURL            string  `json:"login_url,omitempty"`
	SwitchInline        *string `json:"switch_inline,omitempty"`         // switch to another chat
	SwitchInlineCurrent *string `json:"switch_inline_current,omitempty"` // switch within the current chat
	Pay                 bool    `json:"pay,omitempty"`                   // invoice pay button
}

// Keyboard kind is "inline" or "reply".
type Keyboard struct {
	Kind string     `json:"kind"`
	Rows [][]Button `json:"rows"`
}

// --- Per-node Data structs -------------------------------------------------
// Text fields support {{user.x}} / {{var.x}} templating from the user context.

type TriggerCommandData struct {
	Command    string `json:"command"`               // e.g. "/start"
	PayloadVar string `json:"payload_var,omitempty"` // deep-link payload → var
}

type TriggerTextData struct {
	Match string `json:"match"` // pattern, ignored when Mode == "any"
	Mode  string `json:"mode"`  // exact | contains | regex | any
}

// TriggerMediaData fires when the user sends media. MediaType "" matches any
// media; otherwise a specific kind (photo/video/document/audio/voice/animation/
// sticker).
type TriggerMediaData struct {
	MediaType string `json:"media_type,omitempty"`
}

// TriggerMyChatMemberData fires when the bot's membership changes. Event is
// "blocked" (user blocked/removed the bot) or "unblocked" (re-added); "" matches
// either.
type TriggerMyChatMemberData struct {
	Event string `json:"event,omitempty"` // "" | blocked | unblocked
}

// TriggerCallbackData fires when a user taps an inline button. Mode "prefix"
// enables dynamic buttons (e.g. callback "item:42" matched by prefix "item:").
// SaveVar captures the payload: in prefix mode the part after the prefix
// ("42"), otherwise the full callback data.
type TriggerCallbackData struct {
	Data    string `json:"data"`               // pattern, ignored when Mode == "any"
	Mode    string `json:"mode"`               // exact | prefix | any
	SaveVar string `json:"save_var,omitempty"` // capture callback payload into this var
}

// TriggerWebAppDataData fires when a Telegram Mini App sends data back to the
// bot (Telegram.WebApp.sendData). SaveVar captures the raw data payload.
type TriggerWebAppDataData struct {
	SaveVar string `json:"save_var,omitempty"`
}

// TriggerWebhookData fires when an external service calls the bot's webhook URL
// (Public API). SaveVar captures the raw request body. SaveTo maps dotted JSON
// paths in the body to variables (e.g. {"order.id": "oid"}) — the same no-code
// mapping the HTTP-request block uses, so a flow can read incoming fields without
// a Code block. The target chat comes from the webhook delivery.
type TriggerWebhookData struct {
	SaveVar string            `json:"save_var,omitempty"`
	SaveTo  map[string]string `json:"save_to,omitempty"`
}

// TriggerGroupEventData fires on a group/channel event. Event is
// "member_joined" / "member_left" (the affected user is exposed via user.*) or
// "post" (a new channel post; the post is the update's target message). ""
// matches any of them. The bot must be a member/admin to receive these.
type TriggerGroupEventData struct {
	Event string `json:"event,omitempty"` // "" | member_joined | member_left | post
}

// TriggerPaymentData fires on a successful payment that is not awaited by a
// stars_invoice node (e.g. after a restart, or a global payment hook). The
// payment details are exposed via the _payment_* variables.
type TriggerPaymentData struct{}

type SendMessageData struct {
	Text      string    `json:"text"`
	ParseMode string    `json:"parse_mode,omitempty"` // HTML | Markdown | ""
	Keyboard  *Keyboard `json:"keyboard,omitempty"`
}

// DynamicKeyboardData sends a message whose inline keyboard is built at runtime
// from a list variable (a list_op collection): one button per element, laid out
// Columns per row. ButtonText/ButtonCallback are templated with the current
// element exposed as {{var.item}} and its position as {{var.index}}.
type DynamicKeyboardData struct {
	Text           string `json:"text"`
	ParseMode      string `json:"parse_mode,omitempty"`
	List           string `json:"list"`                      // collection variable to iterate
	ButtonText     string `json:"button_text"`               // template, uses {{var.item}}/{{var.index}}
	ButtonCallback string `json:"button_callback,omitempty"` // template
	Columns        int    `json:"columns,omitempty"`         // buttons per row (default 1)
}

// SendToChatData sends a composed message to an arbitrary chat (an admin group,
// a channel) rather than the current chat — the "notify admin" / lead-alert
// pattern. ToChat is a chat_id or @username and is templated.
type SendToChatData struct {
	ToChat    string    `json:"to_chat"`
	Text      string    `json:"text"`
	ParseMode string    `json:"parse_mode,omitempty"`
	Keyboard  *Keyboard `json:"keyboard,omitempty"`
}

type SendMediaData struct {
	Kind    string `json:"kind"` // photo|video|animation|document|audio|voice
	FileRef string `json:"file_ref"`
	Caption string `json:"caption,omitempty"`
}

type EditMessageData struct {
	Text     string    `json:"text"`
	Keyboard *Keyboard `json:"keyboard,omitempty"`
}

type DeleteMessageData struct{}

// AnswerCallbackData answers a callback query: a transient toast (Alert=false)
// or a modal alert (Alert=true). Empty Text just dismisses the loading spinner.
type AnswerCallbackData struct {
	Text  string `json:"text,omitempty"`
	Alert bool   `json:"alert,omitempty"`
}

type SendLocationData struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type SendContactData struct {
	Phone     string `json:"phone"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
}

type SendPollData struct {
	Question        string   `json:"question"`
	Options         []string `json:"options"`
	Anonymous       bool     `json:"anonymous,omitempty"`
	MultipleAnswers bool     `json:"multiple_answers,omitempty"`
}

// SendDiceData sends an animated die. Emoji selects the kind (🎲 🎯 🏀 ⚽ 🎳 🎰);
// empty defaults to 🎲.
type SendDiceData struct {
	Emoji string `json:"emoji,omitempty"`
}

// ChatActionData shows a status like "typing" or "upload_photo".
type ChatActionData struct {
	Action string `json:"action"`
}

// PinMessageData pins the message this update refers to. DisableNotification
// pins silently.
type PinMessageData struct {
	DisableNotification bool `json:"disable_notification,omitempty"`
}

type UnpinMessageData struct{}

// SendAlbumData sends 2-10 media items as a single album (sendMediaGroup). Each
// item reuses the media shape (kind/file_ref/caption); captions are templated.
type SendAlbumData struct {
	Items []SendMediaData `json:"items"`
}

// ForwardMessageData forwards the message this update refers to into another
// chat (keeps the "forwarded from" header). ToChat is a chat_id or @username and
// supports templating (e.g. an admin id stored in a variable).
type ForwardMessageData struct {
	ToChat string `json:"to_chat"`
}

// CopyMessageData copies the update's message into another chat without the
// "forwarded from" header. ToChat behaves like ForwardMessageData.ToChat.
type CopyMessageData struct {
	ToChat string `json:"to_chat"`
}

// SetReactionData sets an emoji reaction on the update's message. Empty Emoji
// removes the bot's reaction. Big plays the large animation.
type SetReactionData struct {
	Emoji string `json:"emoji,omitempty"`
	Big   bool   `json:"big,omitempty"`
}

type CollectInputData struct {
	Prompt     string `json:"prompt"`
	VarName    string `json:"var_name"`
	InputType  string `json:"input_type"` // text|number|email|phone|photo|geo
	Validation string `json:"validation,omitempty"`
}

type ConditionData struct {
	Left  string `json:"left"` // e.g. "{{var.age}}"
	Op    string `json:"op"`   // == != > >= < <= contains
	Right string `json:"right"`
}

// SetVariableData assigns or updates a user variable. Op selects the operation:
// "" / "set" assigns Value (templated text); "add"/"sub"/"mul"/"div" treat both
// the current value and Value as numbers (non-numeric/unset reads as 0). This
// powers counters, scores, carts and limits.
type SetVariableData struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Op    string `json:"op,omitempty"` // "" | set | add | sub | mul | div
}

// ListOpData manipulates an ordered per-user collection stored as a JSON array
// of strings under the List variable. Mutations (append/prepend/remove/clear)
// rewrite the list; queries (length/get/join/contains) write their result into
// SaveTo. The list is just another variable, so it persists with user state and
// templates as raw JSON — use "join" into a SaveTo var to display it.
type ListOpData struct {
	List      string `json:"list"`                // variable holding the list
	Op        string `json:"op"`                  // append|prepend|remove|clear|length|get|join|contains
	Value     string `json:"value,omitempty"`     // item to add/remove/find, or index for "get" (templated)
	SaveTo    string `json:"save_to,omitempty"`   // result var for length/get/join/contains
	Separator string `json:"separator,omitempty"` // "join" separator (default ", ")
}

// RandomBranchData maps an outcome key to its relative weight.
type RandomBranchData struct {
	Weights map[string]int `json:"weights"`
}

type DelayData struct {
	Seconds int `json:"seconds"`
}

type ForcedSubscriptionData struct {
	// Channels: @username or numeric -100... id. Bot MUST be admin of each.
	Channels      []string `json:"channels"`
	Message       string   `json:"message"`
	RecheckButton string   `json:"recheck_button"`
}

type HTTPRequestData struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
	// SaveTo maps a JSON path in the response to a variable name.
	SaveTo map[string]string `json:"save_to,omitempty"`
}

type CodeData struct {
	Lang   string `json:"lang"`
	Source string `json:"source"`
}

type StarsInvoiceData struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	AmountXTR   int    `json:"amount_xtr"`
	// Payload identifies the product on the invoice and is echoed back by
	// Telegram on checkout; pre_checkout validation matches it against the
	// graph. Empty means "use the node id".
	Payload string `json:"payload"`
}

// RefundPaymentData refunds a Stars payment. ChargeID is templatable; empty
// means "the user's last successful payment" ({{var._payment_charge_id}}).
type RefundPaymentData struct {
	ChargeID string `json:"charge_id"`
}

type GotoData struct {
	Target string `json:"target"`
}

// DecodeData unmarshals the node's raw Data into the struct for its Type.
func (n Node) DecodeData() (any, error) {
	var dst any
	switch n.Type {
	case NodeTriggerCommand:
		dst = &TriggerCommandData{}
	case NodeTriggerText:
		dst = &TriggerTextData{}
	case NodeTriggerCallback:
		dst = &TriggerCallbackData{}
	case NodeTriggerMedia:
		dst = &TriggerMediaData{}
	case NodeTriggerMyChatMember:
		dst = &TriggerMyChatMemberData{}
	case NodeTriggerWebAppData:
		dst = &TriggerWebAppDataData{}
	case NodeTriggerWebhook:
		dst = &TriggerWebhookData{}
	case NodeTriggerGroupEvent:
		dst = &TriggerGroupEventData{}
	case NodeTriggerPayment:
		dst = &TriggerPaymentData{}
	case NodeSendMessage:
		dst = &SendMessageData{}
	case NodeSendMedia:
		dst = &SendMediaData{}
	case NodeEditMessage:
		dst = &EditMessageData{}
	case NodeDeleteMessage:
		dst = &DeleteMessageData{}
	case NodeAnswerCallback:
		dst = &AnswerCallbackData{}
	case NodeSendLocation:
		dst = &SendLocationData{}
	case NodeSendContact:
		dst = &SendContactData{}
	case NodeSendPoll:
		dst = &SendPollData{}
	case NodeSendDice:
		dst = &SendDiceData{}
	case NodeChatAction:
		dst = &ChatActionData{}
	case NodePinMessage:
		dst = &PinMessageData{}
	case NodeUnpinMessage:
		dst = &UnpinMessageData{}
	case NodeSendAlbum:
		dst = &SendAlbumData{}
	case NodeForwardMessage:
		dst = &ForwardMessageData{}
	case NodeCopyMessage:
		dst = &CopyMessageData{}
	case NodeSetReaction:
		dst = &SetReactionData{}
	case NodeDynamicKeyboard:
		dst = &DynamicKeyboardData{}
	case NodeSendToChat:
		dst = &SendToChatData{}
	case NodeCollectInput:
		dst = &CollectInputData{}
	case NodeCondition:
		dst = &ConditionData{}
	case NodeSetVariable:
		dst = &SetVariableData{}
	case NodeListOp:
		dst = &ListOpData{}
	case NodeRandomBranch:
		dst = &RandomBranchData{}
	case NodeDelay:
		dst = &DelayData{}
	case NodeForcedSubscription:
		dst = &ForcedSubscriptionData{}
	case NodeHTTPRequest:
		dst = &HTTPRequestData{}
	case NodeCode:
		dst = &CodeData{}
	case NodeStarsInvoice:
		dst = &StarsInvoiceData{}
	case NodeRefundPayment:
		dst = &RefundPaymentData{}
	case NodeGoto:
		dst = &GotoData{}
	default:
		return nil, fmt.Errorf("unknown node type %q", n.Type)
	}
	if len(n.Data) > 0 {
		if err := json.Unmarshal(n.Data, dst); err != nil {
			return nil, fmt.Errorf("decode %s data: %w", n.Type, err)
		}
	}
	return dst, nil
}

// Load parses a config blob into Config (no semantic validation yet).
func Load(data []byte) (*Config, error) {
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	return &c, nil
}
