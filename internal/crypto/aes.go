package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

const gcmIVLength = 12

// Cipher provides AES-256-GCM encryption compatible with OOPS's legacy Java EncryptionUtils.
// Wire format: Base64(12-byte IV || ciphertext || 16-byte GCM tag), key = SHA-256(secretKey).
type Cipher struct {
	secretKey string
	aead      cipher.AEAD
}

// NewCipher builds a Cipher from the configured secret key. An empty secretKey acts as a pass-through.
func NewCipher(secretKey string) (*Cipher, error) {
	if strings.TrimSpace(secretKey) == "" {
		return &Cipher{}, nil
	}
	sum := sha256.Sum256([]byte(secretKey))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, fmt.Errorf("create aes cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm aead: %w", err)
	}
	return &Cipher{secretKey: secretKey, aead: aead}, nil
}

// Encrypt encrypts plaintext into Base64(iv + ciphertext + tag).
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	if c == nil || c.aead == nil {
		return plaintext, nil
	}
	iv := make([]byte, gcmIVLength)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return "", fmt.Errorf("generate gcm iv: %w", err)
	}
	sealed := c.aead.Seal(iv, iv, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt decrypts Base64(iv + ciphertext + tag) into plaintext.
func (c *Cipher) Decrypt(ciphertext string) (string, error) {
	if c == nil || c.aead == nil {
		return ciphertext, nil
	}
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", fmt.Errorf("decode base64 ciphertext: %w", err)
	}
	if len(raw) < gcmIVLength+c.aead.Overhead() {
		return "", errors.New("ciphertext too short")
	}
	iv := raw[:gcmIVLength]
	payload := raw[gcmIVLength:]
	plain, err := c.aead.Open(nil, iv, payload, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt gcm payload: %w", err)
	}
	return string(plain), nil
}
