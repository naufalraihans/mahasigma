package googleoauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const (
	// CodeVerifierBytes yields a 43-character base64url verifier (RFC 7636 allows 43-128).
	CodeVerifierBytes       = 32
	CodeChallengeMethodS256 = "S256"
)

// NewCodeVerifier creates a cryptographically random PKCE code_verifier.
func NewCodeVerifier() (string, error) {
	var value [CodeVerifierBytes]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value[:]), nil
}

// CodeChallengeS256 derives the S256 code_challenge for a code_verifier.
func CodeChallengeS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
