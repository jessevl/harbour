// @file secrets.go
// @description Seal and Open: AES-256-GCM for provider tokens, mail passwords and the outbox, with a key kept in the data directory.
// Used by: internal/mail, internal/connectors; anything that stores a secret in a row or a file.
//
// The key is 32 random bytes in <data dir>/secret.key (mode 0600), created on first start. A backup must include it:
// without it sealed values cannot be opened, and the app asks to reconnect. A sealed value is
// version(1) | nonce(12) | ciphertext+tag. The optional context (a row id and field name, say) is authenticated but not
// stored, so a sealed value copied into another row fails to open.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// KeyFile is the name of the key inside the data directory.
const KeyFile = "secret.key"

const (
	keySize = 32
	version = 1
)

// ErrInvalid is returned by Open for a value that is malformed, was sealed under another key or another context.
var ErrInvalid = errors.New("secrets: cannot open sealed value")

// Box seals and opens values under one key.
type Box struct {
	aead cipher.AEAD
	key  []byte
}

// New makes a Box from a 32-byte key.
func New(key []byte) (*Box, error) {
	if len(key) != keySize {
		return nil, fmt.Errorf("secrets: key must be %d bytes, got %d", keySize, len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secrets: cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secrets: gcm: %w", err)
	}
	return &Box{aead: aead, key: append([]byte(nil), key...)}, nil
}

// Load opens the key in dir, creating it (random, mode 0600) when there is none yet.
func Load(dir string) (*Box, error) {
	path := filepath.Join(dir, KeyFile)
	key, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		key, err = create(path)
	}
	if err != nil {
		return nil, fmt.Errorf("load secret key %s: %w", path, err)
	}
	return New(key)
}

// create writes a new key; if another process won the race, its key is read instead.
func create(path string) ([]byte, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	key := make([]byte, keySize)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(key); err != nil {
		f.Close()
		return nil, err
	}
	return key, f.Close()
}

// Seal encrypts plain. context is authenticated and must be given again to Open.
func (b *Box) Seal(plain []byte, context string) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize(), 1+b.aead.NonceSize()+len(plain)+b.aead.Overhead())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("secrets: nonce: %w", err)
	}
	out := append([]byte{version}, nonce...)
	return b.aead.Seal(out, nonce, plain, []byte(context)), nil
}

// Open decrypts a value made by Seal with the same key and context.
func (b *Box) Open(sealed []byte, context string) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < 1+n+b.aead.Overhead() || sealed[0] != version {
		return nil, ErrInvalid
	}
	plain, err := b.aead.Open(nil, sealed[1:1+n], sealed[1+n:], []byte(context))
	if err != nil {
		return nil, ErrInvalid
	}
	return plain, nil
}

const storeKey = "harbour.secrets"

var loadMu sync.Mutex

// ForApp returns the Box of the app's data directory, loading (or creating) the key on first use.
func ForApp(app core.App) (*Box, error) {
	loadMu.Lock()
	defer loadMu.Unlock()
	if b, ok := app.Store().Get(storeKey).(*Box); ok {
		return b, nil
	}
	b, err := Load(app.DataDir())
	if err != nil {
		return nil, err
	}
	app.Store().Set(storeKey, b)
	return b, nil
}

// Derive returns a 32-byte subkey for a purpose ("mail-body-terms", "mail-img"): HMAC-SHA256 of the purpose under the
// box's key. Features that need a keyed hash or a signature use it so that the key itself is never handed out and two
// purposes never share a key.
func (b *Box) Derive(purpose string) []byte {
	m := hmac.New(sha256.New, b.key)
	m.Write([]byte("harbour-derive:" + purpose))
	return m.Sum(nil)
}
