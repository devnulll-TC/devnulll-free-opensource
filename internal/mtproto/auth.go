package mtproto

import (
	"context"
	"fmt"
	"strings"

	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
)

// userAuth wraps our Authenticator to satisfy gotd's auth.UserAuthenticator.
// It wraps (rather than aliases) Authenticator because the interface methods
// share names with that struct's fields.
type userAuth struct{ a Authenticator }

var _ auth.UserAuthenticator = userAuth{}

func (u userAuth) Phone(context.Context) (string, error) { return normalizePhone(u.a.Phone), nil }

// normalizePhone strips spaces/parens/dashes (a UI placeholder mask can lead the
// user to type them) so Telegram gets a clean number, keeping a leading '+'.
func normalizePhone(s string) string {
	s = strings.TrimSpace(s)
	plus := strings.HasPrefix(s, "+")
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	if plus {
		return "+" + b.String()
	}
	return b.String()
}

// sentCodeChannel maps Telegram's delivery type to a short label for the UI.
func sentCodeChannel(sc *tg.AuthSentCode) string {
	if sc == nil {
		return "unknown"
	}
	switch sc.Type.(type) {
	case *tg.AuthSentCodeTypeApp:
		return "app"
	case *tg.AuthSentCodeTypeSMS, *tg.AuthSentCodeTypeSMSWord, *tg.AuthSentCodeTypeSMSPhrase, *tg.AuthSentCodeTypeFragmentSMS, *tg.AuthSentCodeTypeFirebaseSMS:
		return "sms"
	case *tg.AuthSentCodeTypeCall, *tg.AuthSentCodeTypeFlashCall, *tg.AuthSentCodeTypeMissedCall:
		return "call"
	case *tg.AuthSentCodeTypeEmailCode, *tg.AuthSentCodeTypeSetUpEmailRequired:
		return "email"
	default:
		return "unknown"
	}
}

func (u userAuth) Password(context.Context) (string, error) {
	if u.a.Password == "" {
		return "", auth.ErrPasswordNotProvided
	}
	return u.a.Password, nil
}

func (u userAuth) Code(ctx context.Context, sentCode *tg.AuthSentCode) (string, error) {
	return u.a.Code(ctx, sentCodeChannel(sentCode))
}

// AcceptTermsOfService accepts Telegram's ToS during sign-up; we only ever log
// into existing accounts, so accepting is a no-op safeguard.
func (u userAuth) AcceptTermsOfService(context.Context, tg.HelpTermsOfService) error { return nil }

// SignUp is unreachable for existing accounts; we never register new users.
func (u userAuth) SignUp(context.Context) (auth.UserInfo, error) {
	return auth.UserInfo{}, fmt.Errorf("mtproto: account does not exist; sign-up is not supported")
}
