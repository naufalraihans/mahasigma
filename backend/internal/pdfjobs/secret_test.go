package pdfjobs

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestEncryptDecryptProviderKeyRoundTrip(t *testing.T) {
	secret := []byte("session-secret-material-for-tests-32bytes")
	const plaintext = "sk-test-provider-key-1234567890"

	first, err := EncryptProviderKey(secret, plaintext)
	if err != nil {
		t.Fatalf("EncryptProviderKey() error = %v", err)
	}
	second, err := EncryptProviderKey(secret, plaintext)
	if err != nil {
		t.Fatalf("EncryptProviderKey() second error = %v", err)
	}
	if first == second {
		t.Fatal("two encryptions of the same plaintext reused nonce/ciphertext")
	}
	if strings.Contains(first, plaintext) {
		t.Fatal("ciphertext contains plaintext")
	}
	if _, err := base64.StdEncoding.DecodeString(first); err != nil {
		t.Fatalf("ciphertext is not valid base64: %v", err)
	}
	for _, encoded := range []string{first, second} {
		decrypted, err := DecryptProviderKey(secret, encoded)
		if err != nil {
			t.Fatalf("DecryptProviderKey() error = %v", err)
		}
		if decrypted != plaintext {
			t.Fatalf("DecryptProviderKey() = %q, want %q", decrypted, plaintext)
		}
	}
}

func TestDecryptProviderKeyWrongSecretAndTampering(t *testing.T) {
	secret := []byte("session-secret-material-for-tests-32bytes")
	encoded, err := EncryptProviderKey(secret, "sk-secret-value")
	if err != nil {
		t.Fatal(err)
	}

	wrongSecret := []byte("a-completely-different-session-secret")
	got, err := DecryptProviderKey(wrongSecret, encoded)
	if !errors.Is(err, ErrSecretDecrypt) {
		t.Fatalf("wrong secret error = %v, want ErrSecretDecrypt", err)
	}
	if got != "" {
		t.Fatalf("wrong secret returned plaintext %q", got)
	}
	if strings.Contains(err.Error(), "sk-secret-value") || strings.Contains(err.Error(), encoded) {
		t.Fatalf("decrypt error leaked key material: %v", err)
	}

	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	// Flip one bit in the ciphertext/tag region: authentication must fail.
	raw[len(raw)-1] ^= 0x01
	tampered := base64.StdEncoding.EncodeToString(raw)
	if _, err := DecryptProviderKey(secret, tampered); !errors.Is(err, ErrSecretDecrypt) {
		t.Fatalf("tampered ciphertext error = %v, want ErrSecretDecrypt", err)
	}

	for name, bad := range map[string]string{
		"not base64": "!!!not-base64!!!",
		"too short":  base64.StdEncoding.EncodeToString([]byte("short")),
		"empty":      "",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := DecryptProviderKey(secret, bad); !errors.Is(err, ErrSecretDecrypt) {
				t.Fatalf("DecryptProviderKey(%q) error = %v, want ErrSecretDecrypt", bad, err)
			}
		})
	}
}

func TestEncryptProviderKeyRejectsEmptyInputs(t *testing.T) {
	if _, err := EncryptProviderKey(nil, "key"); !errors.Is(err, ErrSecretUnavailable) {
		t.Fatalf("empty session secret error = %v, want ErrSecretUnavailable", err)
	}
	if _, err := EncryptProviderKey([]byte("secret"), ""); err == nil {
		t.Fatal("EncryptProviderKey() accepted empty plaintext")
	}
	if _, err := DecryptProviderKey(nil, "anything"); !errors.Is(err, ErrSecretUnavailable) {
		t.Fatalf("empty session secret decrypt error = %v, want ErrSecretUnavailable", err)
	}
}

func TestProviderConfigComplete(t *testing.T) {
	if !(ProviderConfig{BaseURL: "https://x.test/v1", ModelName: "m", APIKey: "k"}).Complete() {
		t.Fatal("complete config reported incomplete")
	}
	for _, incomplete := range []ProviderConfig{
		{},
		{BaseURL: "https://x.test/v1", ModelName: "m"},
		{BaseURL: "https://x.test/v1", APIKey: "k"},
		{ModelName: "m", APIKey: "k"},
		{BaseURL: "https://x.test/v1", ModelName: "m", APIKey: "   "},
	} {
		if incomplete.Complete() {
			t.Errorf("incomplete config %+v reported complete", incomplete)
		}
	}
}
