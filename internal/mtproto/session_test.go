package mtproto

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/gotd/td/session"
)

func TestEncryptedStorageRoundTrip(t *testing.T) {
	var key [32]byte
	copy(key[:], "0123456789abcdef0123456789abcdef")
	path := filepath.Join(t.TempDir(), "sess.bin")
	st := NewEncryptedStorage(path, key)
	ctx := context.Background()

	if _, err := st.LoadSession(ctx); err != session.ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	data := []byte("secret-mtproto-session-bytes")
	if err := st.StoreSession(ctx, data); err != nil {
		t.Fatal(err)
	}
	got, err := st.LoadSession(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("roundtrip mismatch: %q", got)
	}

	// on-disk bytes must be encrypted, not plaintext
	raw, _ := os.ReadFile(path)
	if bytes.Contains(raw, data) {
		t.Fatal("session stored in plaintext")
	}

	// wrong key must fail to decrypt
	var bad [32]byte
	if _, err := NewEncryptedStorage(path, bad).LoadSession(ctx); err == nil {
		t.Fatal("expected decrypt failure with wrong key")
	}
}
