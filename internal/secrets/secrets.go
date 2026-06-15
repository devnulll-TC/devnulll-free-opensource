// Package secrets stores bot tokens encrypted at rest. The master key lives in
// a local 0600 keyfile (desktop, local-only); tokens are sealed with AES-256-GCM
// — the same scheme as the MTProto session in internal/mtproto. An OS keyring
// can replace LoadOrCreateKey later without touching callers.
package secrets

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io"
	"os"
)

// Box seals/opens bytes with AES-256-GCM under a 32-byte key.
type Box struct {
	key [32]byte
}

func NewBox(key [32]byte) *Box { return &Box{key: key} }

func (b *Box) Seal(plain []byte) ([]byte, error) {
	gcm, err := b.gcm()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

func (b *Box) Open(enc []byte) ([]byte, error) {
	gcm, err := b.gcm()
	if err != nil {
		return nil, err
	}
	if len(enc) < gcm.NonceSize() {
		return nil, fmt.Errorf("secrets: ciphertext too short")
	}
	nonce, ct := enc[:gcm.NonceSize()], enc[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ct, nil)
}

func (b *Box) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(b.key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// LoadOrCreateKey reads a 32-byte master key from path, generating and writing
// one (0600) on first run.
func LoadOrCreateKey(path string) ([32]byte, error) {
	var key [32]byte
	data, err := os.ReadFile(path)
	if err == nil {
		if len(data) != len(key) {
			return key, fmt.Errorf("secrets: key file %q has %d bytes, want %d", path, len(data), len(key))
		}
		copy(key[:], data)
		return key, nil
	}
	if !os.IsNotExist(err) {
		return key, err
	}
	if _, err := io.ReadFull(rand.Reader, key[:]); err != nil {
		return key, err
	}
	if err := os.WriteFile(path, key[:], 0o600); err != nil {
		return key, err
	}
	return key, nil
}

// SecretStore is the raw byte persistence the token store needs (database.Store).
type SecretStore interface {
	PutSecret(ctx context.Context, ref string, data []byte) error
	GetSecret(ctx context.Context, ref string) ([]byte, error)
	DeleteSecret(ctx context.Context, ref string) error
}

// Store is the encrypted token store: it seals tokens before persisting them.
type Store struct {
	box *Box
	db  SecretStore
}

func NewStore(db SecretStore, key [32]byte) *Store {
	return &Store{box: NewBox(key), db: db}
}

func (s *Store) Put(ctx context.Context, ref, token string) error {
	enc, err := s.box.Seal([]byte(token))
	if err != nil {
		return err
	}
	return s.db.PutSecret(ctx, ref, enc)
}

func (s *Store) Get(ctx context.Context, ref string) (string, error) {
	enc, err := s.db.GetSecret(ctx, ref)
	if err != nil {
		return "", err
	}
	plain, err := s.box.Open(enc)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Store) Delete(ctx context.Context, ref string) error {
	return s.db.DeleteSecret(ctx, ref)
}
