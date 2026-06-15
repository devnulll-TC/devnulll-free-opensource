// Package mtproto wraps the gotd MTProto client used for one-click bot creation
// via @BotFather. Because dev>nulll is a desktop app, the user's Telegram
// session lives only on their machine — and is stored encrypted.
package mtproto

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/gotd/td/session"
)

// EncryptedStorage is a gotd session.Storage that encrypts the MTProto session
// with AES-256-GCM before writing it to disk.
type EncryptedStorage struct {
	Path string
	key  [32]byte
}

var _ session.Storage = (*EncryptedStorage)(nil)

func NewEncryptedStorage(path string, key [32]byte) *EncryptedStorage {
	return &EncryptedStorage{Path: path, key: key}
}

func (s *EncryptedStorage) LoadSession(ctx context.Context) ([]byte, error) {
	enc, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, session.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.decrypt(enc)
}

func (s *EncryptedStorage) StoreSession(ctx context.Context, data []byte) error {
	enc, err := s.encrypt(data)
	if err != nil {
		return err
	}
	return os.WriteFile(s.Path, enc, 0o600)
}

func (s *EncryptedStorage) encrypt(plain []byte) ([]byte, error) {
	gcm, err := s.gcm()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plain, nil), nil
}

func (s *EncryptedStorage) decrypt(enc []byte) ([]byte, error) {
	gcm, err := s.gcm()
	if err != nil {
		return nil, err
	}
	if len(enc) < gcm.NonceSize() {
		return nil, fmt.Errorf("session: ciphertext too short")
	}
	nonce, ct := enc[:gcm.NonceSize()], enc[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ct, nil)
}

func (s *EncryptedStorage) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(s.key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
