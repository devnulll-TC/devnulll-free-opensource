package mtproto

import (
	"context"
	"errors"
	"testing"

	"github.com/gotd/td/telegram/auth"
)

func TestUserAuthCredentials(t *testing.T) {
	called := false
	u := userAuth{Authenticator{
		Phone:    "+15551234567",
		Password: "hunter2",
		Code:     func(context.Context, string) (string, error) { called = true; return "12345", nil },
	}}
	ctx := context.Background()

	if got, _ := u.Phone(ctx); got != "+15551234567" {
		t.Fatalf("phone: %q", got)
	}
	if got, _ := u.Password(ctx); got != "hunter2" {
		t.Fatalf("password: %q", got)
	}
	if got, err := u.Code(ctx, nil); err != nil || got != "12345" || !called {
		t.Fatalf("code: %q err=%v called=%v", got, err, called)
	}
}

func TestUserAuthNoPassword(t *testing.T) {
	u := userAuth{Authenticator{Phone: "+1"}}
	if _, err := u.Password(context.Background()); !errors.Is(err, auth.ErrPasswordNotProvided) {
		t.Fatalf("expected ErrPasswordNotProvided, got %v", err)
	}
}

func TestUserAuthRejectsSignUp(t *testing.T) {
	u := userAuth{Authenticator{Phone: "+1"}}
	if _, err := u.SignUp(context.Background()); err == nil {
		t.Fatal("sign-up must be rejected")
	}
}

func TestRandInt64Varies(t *testing.T) {
	seen := make(map[int64]bool)
	for i := 0; i < 1000; i++ {
		v := randInt64()
		if seen[v] {
			t.Fatal("randInt64 produced a collision in 1000 draws")
		}
		seen[v] = true
	}
}
