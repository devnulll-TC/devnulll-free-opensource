package secrets

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
)

func TestBoxRoundTripAndKeyIsolation(t *testing.T) {
	var k1, k2 [32]byte
	k1[0], k2[0] = 1, 2
	b1, b2 := NewBox(k1), NewBox(k2)

	enc, err := b1.Seal([]byte("123456:secret-token"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(enc, []byte("secret-token")) {
		t.Fatal("ciphertext leaks plaintext")
	}
	out, err := b1.Open(enc)
	if err != nil || string(out) != "123456:secret-token" {
		t.Fatalf("round-trip: %q (%v)", out, err)
	}
	if _, err := b2.Open(enc); err == nil {
		t.Fatal("wrong key must fail to open")
	}
}

func TestLoadOrCreateKeyPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "master.key")
	k1, err := LoadOrCreateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	k2, err := LoadOrCreateKey(path) // second call reads the same key
	if err != nil {
		t.Fatal(err)
	}
	if k1 != k2 {
		t.Fatal("key not stable across reloads")
	}
	if k1 == ([32]byte{}) {
		t.Fatal("key is all-zero")
	}
}

// memStore is an in-memory SecretStore for token-store tests.
type memStore struct{ m map[string][]byte }

func newMem() *memStore { return &memStore{m: map[string][]byte{}} }
func (s *memStore) PutSecret(_ context.Context, ref string, data []byte) error {
	s.m[ref] = data
	return nil
}
func (s *memStore) GetSecret(_ context.Context, ref string) ([]byte, error) {
	v, ok := s.m[ref]
	if !ok {
		return nil, context.Canceled // any error
	}
	return v, nil
}
func (s *memStore) DeleteSecret(_ context.Context, ref string) error {
	delete(s.m, ref)
	return nil
}

func TestTokenStore(t *testing.T) {
	ctx := context.Background()
	var key [32]byte
	key[3] = 7
	mem := newMem()
	ts := NewStore(mem, key)

	if err := ts.Put(ctx, "bot1", "tok-abc"); err != nil {
		t.Fatal(err)
	}
	// stored bytes are encrypted, not the raw token
	if bytes.Contains(mem.m["bot1"], []byte("tok-abc")) {
		t.Fatal("token stored in plaintext")
	}
	got, err := ts.Get(ctx, "bot1")
	if err != nil || got != "tok-abc" {
		t.Fatalf("get: %q (%v)", got, err)
	}
	if err := ts.Delete(ctx, "bot1"); err != nil {
		t.Fatal(err)
	}
	if _, err := ts.Get(ctx, "bot1"); err == nil {
		t.Fatal("expected error after delete")
	}
}
