package usecase

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/platform/googleoauth"
	"mahasigma/backend/internal/repository"
)

var (
	ErrGoogleNotConfigured     = errors.New("google oauth is not configured")
	ErrGoogleOAuthFailed       = errors.New("google oauth failed")
	ErrGoogleEmailUnverified   = errors.New("google email is not verified")
	ErrGoogleEmailNotSupported = errors.New("google email is not supported for auto-link")
	ErrGoogleUserInactive      = errors.New("google user is inactive")
)

// GoogleOAuthClient is the subset of Google OAuth behavior the auth usecase needs.
type GoogleOAuthClient interface {
	Configured() bool
	AuthCodeURL(state, codeChallenge string) (string, error)
	Exchange(ctx context.Context, code, codeVerifier string) (googleoauth.Token, error)
	UserInfo(ctx context.Context, accessToken string) (googleoauth.UserInfo, error)
}

// AuthOption configures optional Auth integrations.
type AuthOption func(*Auth)

// WithGoogleOAuth enables Google OAuth login/register on the Auth usecase.
func WithGoogleOAuth(client GoogleOAuthClient) AuthOption {
	return func(service *Auth) {
		service.google = client
	}
}

// GoogleOAuthConfigured reports whether Google OAuth credentials are complete.
func (s *Auth) GoogleOAuthConfigured() bool {
	return s.google != nil && s.google.Configured()
}

// GoogleAuthURL returns the Google authorization URL for an opaque state value
// and PKCE S256 code challenge.
func (s *Auth) GoogleAuthURL(state, codeChallenge string) (string, error) {
	if !s.GoogleOAuthConfigured() {
		return "", ErrGoogleNotConfigured
	}
	authorizationURL, err := s.google.AuthCodeURL(state, codeChallenge)
	if err != nil {
		return "", fmt.Errorf("%w: build authorization url", ErrGoogleOAuthFailed)
	}
	return authorizationURL, nil
}

// LoginWithGoogle exchanges the authorization code and PKCE verifier, requires a
// verified Google email, and resolves the local user (linked google_sub login,
// safe existing-account auto-link, or a new verified active role=user account).
func (s *Auth) LoginWithGoogle(ctx context.Context, code, codeVerifier string) (entity.User, error) {
	if !s.GoogleOAuthConfigured() {
		return entity.User{}, ErrGoogleNotConfigured
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return entity.User{}, fmt.Errorf("%w: missing code", ErrGoogleOAuthFailed)
	}
	codeVerifier = strings.TrimSpace(codeVerifier)
	if codeVerifier == "" {
		return entity.User{}, fmt.Errorf("%w: missing code verifier", ErrGoogleOAuthFailed)
	}

	token, err := s.google.Exchange(ctx, code, codeVerifier)
	if err != nil {
		return entity.User{}, fmt.Errorf("%w: %v", ErrGoogleOAuthFailed, err)
	}
	info, err := s.google.UserInfo(ctx, token.AccessToken)
	if err != nil {
		return entity.User{}, fmt.Errorf("%w: %v", ErrGoogleOAuthFailed, err)
	}

	googleSub := strings.TrimSpace(info.Sub)
	if googleSub == "" {
		return entity.User{}, fmt.Errorf("%w: missing google subject", ErrGoogleOAuthFailed)
	}
	email := normalizeEmail(info.Email)
	if !info.EmailVerified || !validGoogleEmail(email) {
		return entity.User{}, ErrGoogleEmailUnverified
	}
	name := strings.TrimSpace(info.Name)
	if name == "" {
		name = localPart(email)
	}
	allowEmailAutoLink := googleAutoLinkAllowed(email, info.HD)
	passwordHash, err := googlePlaceholderPasswordHash()
	if err != nil {
		return entity.User{}, fmt.Errorf("%w: generate placeholder credential", ErrGoogleOAuthFailed)
	}
	user, err := s.repository.ResolveGoogleUser(ctx, googleSub, email, name, passwordHash, allowEmailAutoLink)
	if errors.Is(err, repository.ErrGoogleAutoLinkNotAllowed) {
		return entity.User{}, ErrGoogleEmailNotSupported
	}
	if errors.Is(err, repository.ErrAuthConflict) {
		return entity.User{}, fmt.Errorf("%w: account conflict", ErrGoogleOAuthFailed)
	}
	if err != nil {
		return entity.User{}, fmt.Errorf("%w: resolve user", ErrGoogleOAuthFailed)
	}
	if !user.IsActive {
		return entity.User{}, ErrGoogleUserInactive
	}
	return user, nil
}

// googleAutoLinkAllowed restricts email-based auto-linking to Gmail/Googlemail
// consumer accounts or Google Workspace accounts (non-empty "hd" claim).
func googleAutoLinkAllowed(email, hostedDomain string) bool {
	if strings.TrimSpace(hostedDomain) != "" {
		return true
	}
	at := strings.LastIndexByte(email, '@')
	if at < 0 || at == len(email)-1 {
		return false
	}
	domain := strings.ToLower(email[at+1:])
	return domain == "gmail.com" || domain == "googlemail.com"
}

func validGoogleEmail(email string) bool {
	if email == "" {
		return false
	}
	address, err := mail.ParseAddress(email)
	return err == nil && address.Address == email
}

func localPart(email string) string {
	if at := strings.IndexByte(email, '@'); at > 0 {
		return email[:at]
	}
	return email
}

// googlePlaceholderPasswordHash creates a bcrypt hash of 32 random bytes that
// is stored for Google-created accounts. The raw value is discarded, so
// email/password login can never match it while preserving NOT NULL semantics.
func googlePlaceholderPasswordHash() (string, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	return auth.HashPassword(base64.RawURLEncoding.EncodeToString(secret[:]))
}
