package social

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// TokenCipher encrypts and decrypts OAuth tokens at rest using AES-256-GCM.
type TokenCipher struct {
	key []byte
}

// NewTokenCipher derives a 32-byte key from SOCIAL_TOKEN_SECRET env var,
// or persists/loads a random 32-byte key file at keyFilePath (0600 permissions).
func NewTokenCipher(envSecret, keyFilePath string) (*TokenCipher, error) {
	if s := strings.TrimSpace(envSecret); s != "" {
		sum := sha256.Sum256([]byte(s))
		return &TokenCipher{key: sum[:]}, nil
	}

	if keyFilePath == "" {
		return nil, errors.New("social token key path is required when SOCIAL_TOKEN_SECRET is unset")
	}

	if raw, err := os.ReadFile(keyFilePath); err == nil {
		decoded, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if decErr == nil && len(decoded) == 32 {
			return &TokenCipher{key: decoded}, nil
		}
	}

	if err := os.MkdirAll(filepath.Dir(keyFilePath), 0o755); err != nil {
		return nil, fmt.Errorf("create key dir: %w", err)
	}
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("generate social key: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(key) + "\n"
	if err := os.WriteFile(keyFilePath, []byte(encoded), 0o600); err != nil {
		return nil, fmt.Errorf("persist social key: %w", err)
	}
	return &TokenCipher{key: key}, nil
}

// Encrypt encodes plaintext into base64(nonce || ciphertext).
func (c *TokenCipher) Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decodes base64(nonce || ciphertext) back to plaintext.
func (c *TokenCipher) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("ciphertext too short")
	}
	nonce, ct := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
