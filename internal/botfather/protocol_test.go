package botfather

import "testing"

const (
	namePrompt     = "Alright, a new bot. How are we going to call it? Please choose a name for your bot."
	usernamePrompt = "Good. Now let's choose a username for your bot. It must end in `bot`. Like this, for example: TetrisBot or tetris_bot."
	successReply   = "Done! Congratulations on your new bot. You will find it at t.me/my_shop_bot.\n\nUse this token to access the HTTP API:\n7123456789:AAH2der-TYUIOplkjhgfdsaZXCVBNm12345\n\nKeep your token secure and store it safely."
	takenReply     = "Sorry, this username is already taken. Please try something different."
)

func TestParseToken(t *testing.T) {
	tok, ok := ParseToken(successReply)
	if !ok || tok != "7123456789:AAH2der-TYUIOplkjhgfdsaZXCVBNm12345" {
		t.Fatalf("got %q ok=%v", tok, ok)
	}
	if _, ok := ParseToken(namePrompt); ok {
		t.Fatal("name prompt must not contain a token")
	}
}

func TestClassify(t *testing.T) {
	cases := map[string]replyKind{
		namePrompt:                           replyAskName,
		usernamePrompt:                       replyAskUsername,
		takenReply:                           replyUsernameTaken,
		"Sorry, I don't like that username.": replyUsernameInvalid,
	}
	for text, want := range cases {
		if got := classify(text); got != want {
			t.Fatalf("classify(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestConversationFlow(t *testing.T) {
	c := &Conversation{Name: "My Shop", Username: "my_shop_bot"}
	if c.Start() != "/newbot" {
		t.Fatalf("start: %q", c.Start())
	}
	if next, _, done, err := c.OnReply(namePrompt); err != nil || done || next != "My Shop" {
		t.Fatalf("name step: next=%q done=%v err=%v", next, done, err)
	}
	if next, _, done, err := c.OnReply(usernamePrompt); err != nil || done || next != "my_shop_bot" {
		t.Fatalf("username step: next=%q done=%v err=%v", next, done, err)
	}
	_, token, done, err := c.OnReply(successReply)
	if err != nil || !done || token == "" {
		t.Fatalf("done step: token=%q done=%v err=%v", token, done, err)
	}
}

func TestConversationUsernameTaken(t *testing.T) {
	c := &Conversation{Name: "X", Username: "taken_bot"}
	if _, _, _, err := c.OnReply(takenReply); err == nil {
		t.Fatal("expected error on taken username")
	}
}

// TestConversationRejectedUsernameNoLoop guards the spam bug: a bad username
// (no "bot" suffix) makes BotFather re-ask, which classifies the same as the
// first username prompt. We must error out, NOT re-send the bad value forever.
func TestConversationRejectedUsernameNoLoop(t *testing.T) {
	c := &Conversation{Name: "My Shop", Username: "my_shop"} // missing _bot
	c.OnReply(namePrompt)
	if next, _, _, err := c.OnReply(usernamePrompt); err != nil || next != "my_shop" {
		t.Fatalf("first username ask: next=%q err=%v", next, err)
	}
	// BotFather rejects and re-asks (same classification as the first prompt).
	rejectReply := "Sorry, the username must end in 'bot'. E.g. 'Tetris_bot' or 'TetrisBot'."
	next, _, done, err := c.OnReply(rejectReply)
	if err == nil {
		t.Fatalf("expected error on rejected username, got next=%q done=%v", next, done)
	}
	if next != "" {
		t.Fatalf("must not re-send the bad username, got next=%q", next)
	}
}
