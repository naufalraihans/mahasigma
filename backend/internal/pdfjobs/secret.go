package pdfjobs

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

var (
	// ErrSecretUnavailable means SESSION_SECRET-derived key material is missing.
	ErrSecretUnavailable = errors.New("session secret is unavailable for provider key encryption")
	// ErrSecretDecrypt means stored ciphertext cannot be decrypted with the
	// current session secret (for example SESSION_SECRET changed) or is corrupt.
	// Errors wrapping it never include ciphertext or key material.
	ErrSecretDecrypt = errors.New("provider api key cannot be decrypted with the current session secret")
)

// deriveProviderKey derives the AES-256 key from the server session secret.
func deriveProviderKey(sessionSecret []byte) ([32]byte, error) {
	if len(sessionSecret) == 0 {
		return [32]byte{}, ErrSecretUnavailable
	}
	return sha256.Sum256(sessionSecret), nil
}

// EncryptProviderKey encrypts a non-empty provider API key with AES-GCM using a
// SHA-256 key derived from sessionSecret and a fresh random nonce. The returned
// string is base64(nonce || ciphertext || tag).
func EncryptProviderKey(sessionSecret []byte, plaintext string) (string, error) {
	if plaintext == "" {
		return "", errors.New("provider api key is empty")
	}
	key, err := deriveProviderKey(sessionSecret)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", fmt.Errorf("initialize provider key cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("initialize provider key gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate provider key nonce: %w", err)
	}
	sealed := gcm.Seal(nil, nonce, []byte(plaintext), nil)
	payload := make([]byte, 0, len(nonce)+len(sealed))
	payload = append(payload, nonce...)
	payload = append(payload, sealed...)
	return base64.StdEncoding.EncodeToString(payload), nil
}

// DecryptProviderKey reverses EncryptProviderKey. Failures wrap ErrSecretDecrypt
// with a short reason that never contains ciphertext or key material.
func DecryptProviderKey(sessionSecret []byte, encoded string) (string, error) {
	key, err := deriveProviderKey(sessionSecret)
	if err != nil {
		return "", err
	}
	payload, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("%w: invalid encoding", ErrSecretDecrypt)
	}
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", fmt.Errorf("%w: cipher initialization failed", ErrSecretDecrypt)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("%w: cipher initialization failed", ErrSecretDecrypt)
	}
	if len(payload) < gcm.NonceSize()+gcm.Overhead() {
		return "", fmt.Errorf("%w: payload too short", ErrSecretDecrypt)
	}
	nonce := payload[:gcm.NonceSize()]
	ciphertext := payload[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil || len(plain) == 0 {
		return "", fmt.Errorf("%w: authentication failed", ErrSecretDecrypt)
	}
	return string(plain), nil
}
