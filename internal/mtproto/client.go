package mtproto

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/uploader"
	"github.com/gotd/td/tg"

	"devnulll/internal/botfather"
)

// replyTimeout bounds how long we wait for a single BotFather reply.
const replyTimeout = 30 * time.Second

// CodePrompt is called to obtain the login code Telegram sends to the user.
// channel reports how Telegram says it delivered the code (app | sms | call |
// ...), so the UI can tell the user where to look instead of guessing.
type CodePrompt func(ctx context.Context, channel string) (string, error)

// Authenticator carries the credentials for the MTProto login flow. Password is
// empty for accounts without 2FA. The session is persisted (encrypted) so the
// flow only runs on first login.
type Authenticator struct {
	Phone    string
	Password string
	Code     CodePrompt
}

// Client drives one-click bot creation over MTProto: it logs the user in (once),
// then talks to @BotFather on their behalf. AppID/AppHash come from the user's
// my.telegram.org credentials.
type Client struct {
	AppID   int
	AppHash string
	Storage *EncryptedStorage
	Auth    Authenticator
}

// CreateBot logs in if necessary and runs the /newbot dialogue with BotFather,
// returning the freshly issued Bot API token.
func (c *Client) CreateBot(ctx context.Context, name, username string) (token string, err error) {
	client := telegram.NewClient(c.AppID, c.AppHash, telegram.Options{
		SessionStorage: c.Storage,
	})
	runErr := client.Run(ctx, func(ctx context.Context) error {
		flow := auth.NewFlow(userAuth{c.Auth}, auth.SendCodeOptions{})
		if err := client.Auth().IfNecessary(ctx, flow); err != nil {
			return fmt.Errorf("login: %w", err)
		}
		bf, err := resolveBotFather(ctx, client.API())
		if err != nil {
			return err
		}
		token, err = runConversation(ctx, client.API(), bf, name, username)
		return err
	})
	if runErr != nil {
		return "", runErr
	}
	return token, nil
}

// SetBotAvatar logs in (must already have a session — the Code prompt errors) and
// drives the @BotFather /setuserpic dialogue to set the avatar of @username from
// the given image bytes. Telegram has no Bot API method for a bot's own avatar, so
// this MTProto/BotFather path is the only way.
func (c *Client) SetBotAvatar(ctx context.Context, username string, photo []byte) error {
	client := telegram.NewClient(c.AppID, c.AppHash, telegram.Options{
		SessionStorage: c.Storage,
	})
	return client.Run(ctx, func(ctx context.Context) error {
		flow := auth.NewFlow(userAuth{c.Auth}, auth.SendCodeOptions{})
		if err := client.Auth().IfNecessary(ctx, flow); err != nil {
			return fmt.Errorf("login: %w", err)
		}
		bf, err := resolveBotFather(ctx, client.API())
		if err != nil {
			return err
		}
		return runSetUserpic(ctx, client.API(), bf, username, photo)
	})
}

// runSetUserpic drives BotFather's /setuserpic flow: command → pick the bot by
// @username → send the photo → confirm. The replies aren't a fixed parser, so we
// follow the fixed step order and bail on any error-looking reply.
func runSetUserpic(ctx context.Context, api *tg.Client, peer *tg.InputPeerUser, username string, photo []byte) error {
	uname := username
	if !strings.HasPrefix(uname, "@") {
		uname = "@" + uname
	}

	lastID, err := latestIncomingID(ctx, api, peer)
	if err != nil {
		return err
	}
	if err := send(ctx, api, peer, "/setuserpic"); err != nil {
		return err
	}
	r1, id1, err := waitReply(ctx, api, peer, lastID)
	if err != nil {
		return err
	}
	if botfather.IsError(r1) {
		return fmt.Errorf("botfather: %s", botfather.Truncate(r1, 120))
	}
	if err := send(ctx, api, peer, uname); err != nil {
		return err
	}
	r2, id2, err := waitReply(ctx, api, peer, id1)
	if err != nil {
		return err
	}
	if botfather.IsError(r2) {
		return fmt.Errorf("botfather: %s", botfather.Truncate(r2, 120))
	}
	if err := sendPhoto(ctx, api, peer, photo); err != nil {
		return err
	}
	r3, _, err := waitReply(ctx, api, peer, id2)
	if err != nil {
		return err
	}
	if !botfather.IsSuccess(r3) {
		return fmt.Errorf("botfather: %s", botfather.Truncate(r3, 120))
	}
	return nil
}

// sendPhoto uploads image bytes and posts them as a photo message to peer.
func sendPhoto(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, data []byte) error {
	f, err := uploader.NewUploader(api).FromBytes(ctx, "avatar.jpg", data)
	if err != nil {
		return fmt.Errorf("upload photo: %w", err)
	}
	if _, err := api.MessagesSendMedia(ctx, &tg.MessagesSendMediaRequest{
		Peer:     peer,
		Media:    &tg.InputMediaUploadedPhoto{File: f},
		RandomID: randInt64(),
	}); err != nil {
		return fmt.Errorf("send photo: %w", err)
	}
	return nil
}

// resolveBotFather resolves @BotFather to an input peer, verifying it is the
// official account (id 93372553) to avoid talking to an impersonator.
func resolveBotFather(ctx context.Context, api *tg.Client) (*tg.InputPeerUser, error) {
	res, err := api.ContactsResolveUsername(ctx, &tg.ContactsResolveUsernameRequest{Username: "BotFather"})
	if err != nil {
		return nil, fmt.Errorf("resolve BotFather: %w", err)
	}
	for _, u := range res.Users {
		user, ok := u.(*tg.User)
		if !ok || user.ID != botfather.BotFatherUserID {
			continue
		}
		return &tg.InputPeerUser{UserID: user.ID, AccessHash: user.AccessHash}, nil
	}
	return nil, fmt.Errorf("resolve BotFather: official @BotFather (id %d) not found", botfather.BotFatherUserID)
}

// runConversation drives botfather.Conversation: it sends /newbot and feeds each
// new incoming reply back into the parser until a token is produced.
func runConversation(ctx context.Context, api *tg.Client, peer *tg.InputPeerUser, name, username string) (string, error) {
	conv := &botfather.Conversation{Name: name, Username: username}

	// Baseline: ignore any pre-existing messages in the dialogue.
	lastID, err := latestIncomingID(ctx, api, peer)
	if err != nil {
		return "", err
	}
	if err := send(ctx, api, peer, conv.Start()); err != nil {
		return "", err
	}
	for {
		reply, id, err := waitReply(ctx, api, peer, lastID)
		if err != nil {
			return "", err
		}
		lastID = id
		next, token, done, err := conv.OnReply(reply)
		if err != nil {
			return "", err
		}
		if done {
			return token, nil
		}
		if err := send(ctx, api, peer, next); err != nil {
			return "", err
		}
	}
}

// send posts a plain text message to peer.
func send(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, text string) error {
	if _, err := api.MessagesSendMessage(ctx, &tg.MessagesSendMessageRequest{
		Peer:     peer,
		Message:  text,
		RandomID: randInt64(),
	}); err != nil {
		return fmt.Errorf("send %q: %w", text, err)
	}
	return nil
}

// waitReply polls history until an incoming message newer than after appears.
func waitReply(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, after int) (text string, id int, err error) {
	deadline := time.Now().Add(replyTimeout)
	for {
		msgs, err := incomingMessages(ctx, api, peer, 5)
		if err != nil {
			return "", 0, err
		}
		// History is newest-first; return the first message past the baseline.
		for _, m := range msgs {
			if m.ID > after {
				return m.Message, m.ID, nil
			}
		}
		if time.Now().After(deadline) {
			return "", 0, fmt.Errorf("botfather: timed out waiting for reply")
		}
		select {
		case <-ctx.Done():
			return "", 0, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// latestIncomingID returns the id of the most recent incoming message, or 0.
func latestIncomingID(ctx context.Context, api *tg.Client, peer tg.InputPeerClass) (int, error) {
	msgs, err := incomingMessages(ctx, api, peer, 1)
	if err != nil {
		return 0, err
	}
	if len(msgs) == 0 {
		return 0, nil
	}
	return msgs[0].ID, nil
}

// incomingMessages returns up to limit recent messages from BotFather (newest
// first), excluding our own outgoing messages.
func incomingMessages(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, limit int) ([]*tg.Message, error) {
	res, err := api.MessagesGetHistory(ctx, &tg.MessagesGetHistoryRequest{Peer: peer, Limit: limit})
	if err != nil {
		return nil, fmt.Errorf("get history: %w", err)
	}
	mod, ok := res.AsModified()
	if !ok {
		return nil, fmt.Errorf("get history: unexpected response type %T", res)
	}
	var out []*tg.Message
	for _, mc := range mod.GetMessages() {
		if m, ok := mc.(*tg.Message); ok && !m.Out {
			out = append(out, m)
		}
	}
	return out, nil
}

func randInt64() int64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return int64(binary.LittleEndian.Uint64(b[:]))
}
