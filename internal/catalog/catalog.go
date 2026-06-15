// Package catalog is the machine-readable description of every constructor
// block: its category, human label, editable fields and outgoing edges. It is
// the contract the UI builds on — the node palette, the property editor and
// edge validation all read from here, so the frontend never hard-codes block
// knowledge. The catalog is the single source of truth paired with the engine
// schema (a test enforces every engine.NodeType is described here).
//
// Labels/descriptions/help are in English (the product's canonical language).
// The dev-only Russian overlay lives on the frontend (lib/catalogLabels.ts),
// keyed by block type / field name / option value.
package catalog

import "devnulll/internal/engine"

// FieldType tells the UI which input control to render for a field.
type FieldType string

const (
	FieldString     FieldType = "string"      // single-line text
	FieldText       FieldType = "text"        // multi-line text
	FieldNumber     FieldType = "number"      //
	FieldBool       FieldType = "bool"        //
	FieldSelect     FieldType = "select"      // one of Options
	FieldStringList FieldType = "string_list" // list of strings (e.g. poll options)
	FieldKeyValue   FieldType = "keyvalue"    // string→string map (headers, save_to, weights)
	FieldKeyboard   FieldType = "keyboard"    // dedicated keyboard editor
	FieldCode       FieldType = "code"        // code editor
	FieldMediaList  FieldType = "media_list"  // list of media items (album editor)
)

// Tier marks a block's availability. This open build ships Free blocks only;
// TierPaid exists so the catalog format stays compatible with the hosted edition,
// which also offers server-backed blocks.
type Tier string

const (
	TierFree Tier = "free"
	TierPaid Tier = "paid"
)

// Category groups blocks in the palette.
type Category string

const (
	CatTrigger     Category = "trigger"
	CatSend        Category = "send"
	CatLogic       Category = "logic"
	CatInput       Category = "input"
	CatUsers       Category = "users"
	CatIntegration Category = "integration"
	CatPayment     Category = "payment"
)

// Option is a choice for a FieldSelect.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Field describes one editable property of a block, with enough metadata for
// the UI to render and validate an input control.
type Field struct {
	Name        string    `json:"name"` // JSON key inside the node's Data
	Label       string    `json:"label"`
	Type        FieldType `json:"type"`
	Required    bool      `json:"required,omitempty"`
	Templatable bool      `json:"templatable,omitempty"` // supports {{user.*}} / {{var.*}}
	Options     []Option  `json:"options,omitempty"`
	Help        string    `json:"help,omitempty"`
}

// Block is the full UI description of one node type.
type Block struct {
	Type        engine.NodeType `json:"type"`
	Category    Category        `json:"category"`
	Label       string          `json:"label"`
	Description string          `json:"description"`
	IsTrigger   bool            `json:"is_trigger"` // triggers are graph entry points (no inbound edge)
	Tier        Tier            `json:"tier"`
	Fields      []Field         `json:"fields"`
	// Outcomes are the edge keys for Node.Next. Empty with DynamicOutcomes set
	// means the edges are derived from the block's data (e.g. random branches).
	Outcomes        []string `json:"outcomes"`
	DynamicOutcomes bool     `json:"dynamic_outcomes,omitempty"`
}

var matchModeOptions = []Option{
	{Value: "exact", Label: "Exact match"},
	{Value: "contains", Label: "Contains"},
	{Value: "regex", Label: "Regular expression"},
	{Value: "any", Label: "Any text"},
}

// blocks is the ordered catalog. Order is the palette order.
var blocks = []Block{
	// --- Triggers ---
	{
		Type: engine.NodeTriggerCommand, Category: CatTrigger, Tier: TierFree, IsTrigger: true,
		Label: "Command", Description: "Triggers on a command, e.g. /start (with deep-link payload).",
		Fields: []Field{
			{Name: "command", Label: "Command", Type: FieldString, Required: true, Help: "e.g. /start"},
			{Name: "payload_var", Label: "Save payload to variable", Type: FieldString},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeTriggerText, Category: CatTrigger, Tier: TierFree, IsTrigger: true,
		Label: "Text", Description: "Triggers on a text message by a match rule.",
		Fields: []Field{
			{Name: "mode", Label: "Mode", Type: FieldSelect, Required: true, Options: matchModeOptions},
			{Name: "match", Label: "Pattern", Type: FieldString, Help: "Ignored in «Any text» mode"},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeTriggerCallback, Category: CatTrigger, Tier: TierFree, IsTrigger: true,
		Label: "Button pressed", Description: "Triggers when an inline button is pressed. «Prefix» mode — for dynamic buttons (item:42).",
		Fields: []Field{
			{Name: "mode", Label: "Mode", Type: FieldSelect, Required: true, Options: []Option{
				{Value: "exact", Label: "Exact match"}, {Value: "prefix", Label: "By prefix"}, {Value: "any", Label: "Any button"},
			}},
			{Name: "data", Label: "callback data", Type: FieldString},
			{Name: "save_var", Label: "Save payload to variable", Type: FieldString},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeTriggerMedia, Category: CatTrigger, Tier: TierFree, IsTrigger: true,
		Label: "Media received", Description: "Triggers when the user sends media.",
		Fields: []Field{
			{Name: "media_type", Label: "Media type", Type: FieldSelect, Options: []Option{
				{Value: "", Label: "Any"}, {Value: "photo", Label: "Photo"}, {Value: "video", Label: "Video"},
				{Value: "document", Label: "Document"}, {Value: "audio", Label: "Audio"}, {Value: "voice", Label: "Voice"},
				{Value: "animation", Label: "GIF"}, {Value: "sticker", Label: "Sticker"},
			}},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeTriggerMyChatMember, Category: CatTrigger, Tier: TierFree, IsTrigger: true,
		Label: "Bot blocked/unblocked", Description: "Triggers when the user blocked or unblocked the bot.",
		Fields: []Field{
			{Name: "event", Label: "Event", Type: FieldSelect, Options: []Option{
				{Value: "", Label: "Any"}, {Value: "blocked", Label: "Blocked"}, {Value: "unblocked", Label: "Unblocked"},
			}},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeTriggerWebAppData, Category: CatTrigger, Tier: TierFree, IsTrigger: true,
		Label: "Mini App data", Description: "Triggers when a Mini App sends data to the bot (Telegram.WebApp.sendData).",
		Fields: []Field{
			{Name: "save_var", Label: "Save data to variable", Type: FieldString},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeTriggerGroupEvent, Category: CatTrigger, Tier: TierFree, IsTrigger: true,
		Label: "Group event", Description: "Triggers on a member join/leave or a new channel post (the bot must be in the group/channel).",
		Fields: []Field{
			{Name: "event", Label: "Event", Type: FieldSelect, Options: []Option{
				{Value: "", Label: "Any"}, {Value: "member_joined", Label: "Member joined"},
				{Value: "member_left", Label: "Member left"}, {Value: "post", Label: "New post"},
			}},
		},
		Outcomes: []string{engine.OutDefault},
	},

	// --- Send ---
	{
		Type: engine.NodeSendMessage, Category: CatSend, Tier: TierFree,
		Label: "Message", Description: "Send text with an optional keyboard.",
		Fields: []Field{
			{Name: "text", Label: "Text", Type: FieldText, Required: true, Templatable: true},
			{Name: "parse_mode", Label: "Formatting", Type: FieldSelect, Options: []Option{{Value: "", Label: "None"}, {Value: "HTML", Label: "HTML"}, {Value: "Markdown", Label: "Markdown"}}},
			{Name: "keyboard", Label: "Keyboard", Type: FieldKeyboard},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeSendMedia, Category: CatSend, Tier: TierFree,
		Label: "Media", Description: "Send a photo/video/document, etc.",
		Fields: []Field{
			{Name: "kind", Label: "Type", Type: FieldSelect, Required: true, Options: []Option{
				{Value: "photo", Label: "Photo"}, {Value: "video", Label: "Video"}, {Value: "animation", Label: "GIF"},
				{Value: "document", Label: "Document"}, {Value: "audio", Label: "Audio"}, {Value: "voice", Label: "Voice"},
			}},
			{Name: "file_ref", Label: "File (file_id or URL)", Type: FieldString, Required: true},
			{Name: "caption", Label: "Caption", Type: FieldText, Templatable: true},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeEditMessage, Category: CatSend, Tier: TierFree,
		Label: "Edit message", Description: "Edit the text/keyboard of the message the update refers to.",
		Fields: []Field{
			{Name: "text", Label: "New text", Type: FieldText, Required: true, Templatable: true},
			{Name: "keyboard", Label: "Keyboard", Type: FieldKeyboard},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeDeleteMessage, Category: CatSend, Tier: TierFree,
		Label: "Delete message", Description: "Delete the message the update refers to.",
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeAnswerCallback, Category: CatSend, Tier: TierFree,
		Label: "Toast / alert", Description: "Response to a button press: a popup tooltip or a modal dialog.",
		Fields: []Field{
			{Name: "text", Label: "Text", Type: FieldString, Templatable: true},
			{Name: "alert", Label: "Modal dialog (alert)", Type: FieldBool},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeSendLocation, Category: CatSend, Tier: TierFree,
		Label: "Location", Description: "Send a point on the map.",
		Fields: []Field{
			{Name: "lat", Label: "Latitude", Type: FieldNumber, Required: true},
			{Name: "lon", Label: "Longitude", Type: FieldNumber, Required: true},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeSendContact, Category: CatSend, Tier: TierFree,
		Label: "Contact", Description: "Send a contact (phone + name).",
		Fields: []Field{
			{Name: "phone", Label: "Phone", Type: FieldString, Required: true, Templatable: true},
			{Name: "first_name", Label: "First name", Type: FieldString, Required: true, Templatable: true},
			{Name: "last_name", Label: "Last name", Type: FieldString, Templatable: true},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeSendPoll, Category: CatSend, Tier: TierFree,
		Label: "Poll", Description: "Send a poll with answer options.",
		Fields: []Field{
			{Name: "question", Label: "Question", Type: FieldString, Required: true, Templatable: true},
			{Name: "options", Label: "Options", Type: FieldStringList, Required: true, Templatable: true},
			{Name: "anonymous", Label: "Anonymous", Type: FieldBool},
			{Name: "multiple_answers", Label: "Multiple answers", Type: FieldBool},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeSendDice, Category: CatSend, Tier: TierFree,
		Label: "Dice", Description: "Send an animated dice/darts/slot.",
		Fields: []Field{
			{Name: "emoji", Label: "Emoji", Type: FieldSelect, Options: []Option{
				{Value: "🎲", Label: "🎲 Dice"}, {Value: "🎯", Label: "🎯 Darts"}, {Value: "🏀", Label: "🏀 Basketball"},
				{Value: "⚽", Label: "⚽ Football"}, {Value: "🎳", Label: "🎳 Bowling"}, {Value: "🎰", Label: "🎰 Slot"},
			}},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeChatAction, Category: CatSend, Tier: TierFree,
		Label: "«typing…» status", Description: "Show an action: typing, sending a photo, etc.",
		Fields: []Field{
			{Name: "action", Label: "Action", Type: FieldSelect, Required: true, Options: []Option{
				{Value: "typing", Label: "typing"}, {Value: "upload_photo", Label: "sending a photo"},
				{Value: "upload_document", Label: "sending a file"}, {Value: "record_voice", Label: "recording a voice message"},
			}},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodePinMessage, Category: CatSend, Tier: TierFree,
		Label: "Pin", Description: "Pin the message the update refers to.",
		Fields: []Field{
			{Name: "disable_notification", Label: "No notification", Type: FieldBool},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeUnpinMessage, Category: CatSend, Tier: TierFree,
		Label: "Unpin", Description: "Unpin the message the update refers to.",
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeSendAlbum, Category: CatSend, Tier: TierFree,
		Label: "Album", Description: "Send 2–10 media as one group (album).",
		Fields: []Field{
			{Name: "items", Label: "Media", Type: FieldMediaList, Required: true, Templatable: true, Help: "From 2 to 10 photos/videos/documents/audio"},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeForwardMessage, Category: CatSend, Tier: TierFree,
		Label: "Forward", Description: "Forward the current message to another chat (with a «forwarded» label).",
		Fields: []Field{
			{Name: "to_chat", Label: "To (chat_id or @username)", Type: FieldString, Required: true, Templatable: true},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeCopyMessage, Category: CatSend, Tier: TierFree,
		Label: "Copy", Description: "Copy the current message to another chat (without a «forwarded» label).",
		Fields: []Field{
			{Name: "to_chat", Label: "To (chat_id or @username)", Type: FieldString, Required: true, Templatable: true},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeSetReaction, Category: CatSend, Tier: TierFree,
		Label: "Reaction", Description: "Set an emoji reaction on a message (empty — remove the reaction).",
		Fields: []Field{
			{Name: "emoji", Label: "Emoji", Type: FieldSelect, Options: []Option{
				{Value: "", Label: "Remove reaction"}, {Value: "👍", Label: "👍"}, {Value: "👎", Label: "👎"},
				{Value: "❤", Label: "❤"}, {Value: "🔥", Label: "🔥"}, {Value: "🎉", Label: "🎉"},
				{Value: "😁", Label: "😁"}, {Value: "🤔", Label: "🤔"}, {Value: "🙏", Label: "🙏"},
			}},
			{Name: "big", Label: "Big animation", Type: FieldBool},
		},
		Outcomes: []string{engine.OutDefault},
	},

	{
		Type: engine.NodeDynamicKeyboard, Category: CatSend, Tier: TierFree,
		Label: "Dynamic keyboard", Description: "A message with inline buttons built from a list: one button per item. In button templates {{var._item}} and {{var._index}} are available.",
		Fields: []Field{
			{Name: "text", Label: "Text", Type: FieldText, Required: true, Templatable: true},
			{Name: "parse_mode", Label: "Formatting", Type: FieldSelect, Options: []Option{{Value: "", Label: "None"}, {Value: "HTML", Label: "HTML"}, {Value: "Markdown", Label: "Markdown"}}},
			{Name: "list", Label: "List variable", Type: FieldString, Required: true},
			{Name: "button_text", Label: "Button text", Type: FieldString, Required: true, Templatable: true, Help: "e.g. {{var._item}}"},
			{Name: "button_callback", Label: "Button callback", Type: FieldString, Templatable: true, Help: "64-byte limit — for long values use {{var._index}}, e.g. pick:{{var._index}}"},
			{Name: "columns", Label: "Buttons per row", Type: FieldNumber, Help: "Default 1"},
		},
		Outcomes: []string{engine.OutDefault},
	},

	{
		Type: engine.NodeSendToChat, Category: CatSend, Tier: TierFree,
		Label: "Message to chat", Description: "Send composed text to an arbitrary chat (admin group, channel) — a notification/lead alert.",
		Fields: []Field{
			{Name: "to_chat", Label: "Chat (chat_id or @username)", Type: FieldString, Required: true, Templatable: true},
			{Name: "text", Label: "Text", Type: FieldText, Required: true, Templatable: true},
			{Name: "parse_mode", Label: "Formatting", Type: FieldSelect, Options: []Option{{Value: "", Label: "None"}, {Value: "HTML", Label: "HTML"}, {Value: "Markdown", Label: "Markdown"}}},
			{Name: "keyboard", Label: "Keyboard", Type: FieldKeyboard},
		},
		Outcomes: []string{engine.OutDefault},
	},

	// --- Input ---
	{
		Type: engine.NodeCollectInput, Category: CatInput, Tier: TierFree,
		Label: "Ask and save", Description: "Ask a question, validate the answer and save it to a variable.",
		Fields: []Field{
			{Name: "prompt", Label: "Question", Type: FieldText, Required: true, Templatable: true},
			{Name: "var_name", Label: "Variable", Type: FieldString, Required: true},
			{Name: "input_type", Label: "Input type", Type: FieldSelect, Required: true, Options: []Option{
				{Value: "text", Label: "Text"}, {Value: "number", Label: "Number"}, {Value: "email", Label: "Email"},
				{Value: "phone", Label: "Phone"}, {Value: "photo", Label: "Photo"}, {Value: "geo", Label: "Location"},
			}},
		},
		Outcomes: []string{engine.OutOK, engine.OutInvalid},
	},

	// --- Logic ---
	{
		Type: engine.NodeCondition, Category: CatLogic, Tier: TierFree,
		Label: "Condition", Description: "Branch by comparing two values.",
		Fields: []Field{
			{Name: "left", Label: "Value", Type: FieldString, Templatable: true},
			{Name: "op", Label: "Operator", Type: FieldSelect, Required: true, Options: []Option{
				{Value: "==", Label: "equals"}, {Value: "!=", Label: "not equals"}, {Value: "contains", Label: "contains"},
				{Value: ">", Label: ">"}, {Value: ">=", Label: "≥"}, {Value: "<", Label: "<"}, {Value: "<=", Label: "≤"},
			}},
			{Name: "right", Label: "Compare with", Type: FieldString, Templatable: true},
		},
		Outcomes: []string{engine.OutTrue, engine.OutFalse},
	},
	{
		Type: engine.NodeSetVariable, Category: CatLogic, Tier: TierFree,
		Label: "Variable", Description: "Assign or change a variable (counters, points, cart).",
		Fields: []Field{
			{Name: "name", Label: "Name", Type: FieldString, Required: true},
			{Name: "op", Label: "Operation", Type: FieldSelect, Options: []Option{
				{Value: "set", Label: "assign"}, {Value: "add", Label: "+ add"}, {Value: "sub", Label: "− subtract"},
				{Value: "mul", Label: "× multiply"}, {Value: "div", Label: "÷ divide"},
			}},
			{Name: "value", Label: "Value", Type: FieldString, Templatable: true},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeListOp, Category: CatLogic, Tier: TierFree,
		Label: "List / collection", Description: "Operations on a list (cart, tags, wishlist): add, remove, length, contains, join.",
		Fields: []Field{
			{Name: "list", Label: "List variable", Type: FieldString, Required: true},
			{Name: "op", Label: "Operation", Type: FieldSelect, Required: true, Options: []Option{
				{Value: "append", Label: "Append to end"}, {Value: "prepend", Label: "Prepend to start"},
				{Value: "remove", Label: "Remove value"}, {Value: "clear", Label: "Clear"},
				{Value: "length", Label: "Length → variable"}, {Value: "get", Label: "Item by index → variable"},
				{Value: "join", Label: "Join into string → variable"}, {Value: "contains", Label: "Contains? (true/false) → variable"},
			}},
			{Name: "value", Label: "Value / index", Type: FieldString, Templatable: true, Help: "Item for add/remove/contains or index for get"},
			{Name: "save_to", Label: "Save result to", Type: FieldString, Help: "For length/get/join/contains"},
			{Name: "separator", Label: "Separator (join)", Type: FieldString, Help: "Default «, »"},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeRandomBranch, Category: CatLogic, Tier: TierFree,
		Label: "Random branch / A-B", Description: "Random branch selection by weights (A/B test).",
		Fields: []Field{
			{Name: "weights", Label: "Branches and weights", Type: FieldKeyValue},
		},
		DynamicOutcomes: true,
	},
	{
		Type: engine.NodeDelay, Category: CatLogic, Tier: TierFree,
		Label: "Delay", Description: "Pause before the next step.",
		Fields: []Field{
			{Name: "seconds", Label: "Seconds", Type: FieldNumber, Required: true},
		},
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeGoto, Category: CatLogic, Tier: TierFree,
		Label: "Go to", Description: "Unconditional jump to another node.",
		Fields: []Field{
			{Name: "target", Label: "Target node", Type: FieldString, Required: true},
		},
		Outcomes: []string{},
	},

	// --- Users ---
	{
		Type: engine.NodeForcedSubscription, Category: CatUsers, Tier: TierFree,
		Label: "Forced subscription", Description: "Check subscription to channels (the bot must be an admin). A gate with a recheck button.",
		Fields: []Field{
			{Name: "channels", Label: "Channels", Type: FieldStringList, Required: true, Help: "@username or -100… id"},
			{Name: "message", Label: "Gate text", Type: FieldText, Templatable: true},
			{Name: "recheck_button", Label: "Button text", Type: FieldString},
		},
		Outcomes: []string{engine.OutSubscribed},
	},

	// --- Integration ---
	{
		Type: engine.NodeHTTPRequest, Category: CatIntegration, Tier: TierFree,
		Label: "HTTP request", Description: "Request to an external API, response → variables by JSON paths.",
		Fields: []Field{
			{Name: "method", Label: "Method", Type: FieldSelect, Required: true, Options: []Option{{Value: "GET", Label: "GET"}, {Value: "POST", Label: "POST"}, {Value: "PUT", Label: "PUT"}, {Value: "DELETE", Label: "DELETE"}}},
			{Name: "url", Label: "URL", Type: FieldString, Required: true, Templatable: true},
			{Name: "headers", Label: "Headers", Type: FieldKeyValue},
			{Name: "body", Label: "Body", Type: FieldText, Templatable: true},
			{Name: "save_to", Label: "JSON path → variable", Type: FieldKeyValue},
		},
		Outcomes: []string{engine.OutOK, engine.OutError},
	},
	{
		Type: engine.NodeCode, Category: CatIntegration, Tier: TierFree,
		Label: "Code (JS)", Description: "Arbitrary JavaScript logic in a sandbox: vars (r/w), user (r/o), return true/false.",
		Fields: []Field{
			{Name: "lang", Label: "Language", Type: FieldSelect, Options: []Option{{Value: "js", Label: "JavaScript"}}},
			{Name: "source", Label: "Code", Type: FieldCode, Required: true},
		},
		Outcomes: []string{engine.OutOK, engine.OutError},
	},

	// --- Payment (Telegram Stars, in-bot via Bot API — no server needed) ---
	{
		Type: engine.NodeTriggerPayment, Category: CatPayment, Tier: TierFree, IsTrigger: true,
		Label: "Payment received", Description: "Triggers on a successful payment outside invoice waiting. Details — in variables _payment_payload / _payment_amount / _payment_charge_id.",
		Outcomes: []string{engine.OutDefault},
	},
	{
		Type: engine.NodeStarsInvoice, Category: CatPayment, Tier: TierFree,
		Label: "Stars payment", Description: "Stars payment invoice (XTR).",
		Fields: []Field{
			{Name: "title", Label: "Title", Type: FieldString, Required: true},
			{Name: "description", Label: "Description", Type: FieldText},
			{Name: "amount_xtr", Label: "Amount (XTR)", Type: FieldNumber, Required: true},
			{Name: "payload", Label: "Product id", Type: FieldString, Help: "Stable id of what is being sold; checkouts are validated against it. Empty = this block's id."},
		},
		Outcomes: []string{engine.OutPaid},
	},
	{
		Type: engine.NodeRefundPayment, Category: CatPayment, Tier: TierFree,
		Label: "Refund payment", Description: "Refund a Stars payment back to the user.",
		Fields: []Field{
			{Name: "charge_id", Label: "Charge id", Type: FieldString, Templatable: true, Help: "Empty = the user's last payment ({{var._payment_charge_id}})."},
		},
		Outcomes: []string{engine.OutOK, engine.OutError},
	},
}

// All returns the full block catalog in palette order.
func All() []Block { return blocks }

// ByType returns the catalog entry for a node type.
func ByType(t engine.NodeType) (Block, bool) {
	for _, b := range blocks {
		if b.Type == t {
			return b, true
		}
	}
	return Block{}, false
}
