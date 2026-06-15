// Package botfather implements the BotFather conversation protocol used for
// one-click bot creation. This file is transport-agnostic and pure: it parses
// BotFather replies and drives the /newbot step machine. The MTProto connection
// that actually carries the messages lives in internal/mtproto.
package botfather

import (
	"fmt"
	"regexp"
	"strings"
)

// BotFatherUserID is the fixed Telegram user id of @BotFather.
const BotFatherUserID = 93372553

var tokenRe = regexp.MustCompile(`\d{6,12}:[A-Za-z0-9_-]{30,45}`)

// ParseToken extracts a Bot API token from a BotFather reply, if present.
func ParseToken(s string) (string, bool) {
	m := tokenRe.FindString(s)
	return m, m != ""
}

type replyKind int

const (
	replyUnknown replyKind = iota
	replyAskName
	replyAskUsername
	replyUsernameTaken
	replyUsernameInvalid
)

func classify(s string) replyKind {
	l := strings.ToLower(s)
	switch {
	case strings.Contains(l, "already taken"):
		return replyUsernameTaken
	case strings.Contains(l, "i don't like that username"), strings.Contains(l, "invalid username"):
		return replyUsernameInvalid
	case strings.Contains(l, "choose a username"), strings.Contains(l, "must end in"):
		return replyAskUsername
	case strings.Contains(l, "choose a name"), strings.Contains(l, "call it"):
		return replyAskName
	default:
		return replyUnknown
	}
}

// Conversation drives a single /newbot dialogue. It tracks which fields were
// already sent so a rejected name/username is reported as an error instead of
// being re-sent forever — BotFather's "username must end in 'bot'" rejection
// classifies the same as the first username prompt, and blindly re-sending the
// bad value spams BotFather (and gets the account limited).
type Conversation struct {
	Name     string // display name for the bot
	Username string // must end in "bot"

	nameSent     bool
	usernameSent bool
	steps        int
}

// Start returns the first message to send to BotFather.
func (c *Conversation) Start() string { return "/newbot" }

// maxSteps backstops any unexpected loop in the dialogue.
const maxSteps = 12

// OnReply consumes a BotFather reply and returns the next message to send.
// When the bot is created it returns the token with done == true.
func (c *Conversation) OnReply(reply string) (next, token string, done bool, err error) {
	c.steps++
	if c.steps > maxSteps {
		return "", "", false, fmt.Errorf("botfather: gave up after %d steps (last reply: %s)", maxSteps, truncate(reply, 120))
	}
	if tok, ok := ParseToken(reply); ok {
		return "", tok, true, nil
	}
	switch classify(reply) {
	case replyAskName:
		if c.nameSent {
			return "", "", false, fmt.Errorf("BotFather rejected the name %q: %s", c.Name, truncate(reply, 120))
		}
		c.nameSent = true
		return c.Name, "", false, nil
	case replyAskUsername:
		// A second username prompt after we already sent ours = rejection
		// (e.g. "must end in 'bot'"). Never re-send the same value.
		if c.usernameSent {
			return "", "", false, fmt.Errorf("username %q was rejected (it must be 5–32 chars and end in 'bot'): %s", c.Username, truncate(reply, 120))
		}
		c.usernameSent = true
		return c.Username, "", false, nil
	case replyUsernameTaken:
		return "", "", false, fmt.Errorf("username %q is already taken", c.Username)
	case replyUsernameInvalid:
		return "", "", false, fmt.Errorf("username %q was rejected by BotFather", c.Username)
	default:
		return "", "", false, fmt.Errorf("unexpected BotFather reply: %s", truncate(reply, 120))
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// Truncate is the exported helper for callers shaping BotFather replies into errors.
func Truncate(s string, n int) string { return truncate(s, n) }

// IsError reports whether a BotFather reply looks like a rejection/error (used by
// flows like /setuserpic where the dialogue isn't a fixed parser).
func IsError(reply string) bool {
	l := strings.ToLower(reply)
	for _, k := range []string{"invalid", "sorry", "too many", "unable", "wasn't able", "can't", "cannot", "error", "not found", "isn't a"} {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

// IsSuccess reports whether a BotFather reply confirms an action completed
// (e.g. "Success! Profile picture updated.").
func IsSuccess(reply string) bool {
	l := strings.ToLower(reply)
	return strings.Contains(l, "success") || strings.Contains(l, "updated") || strings.Contains(l, "done")
}
