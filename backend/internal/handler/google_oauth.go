package handler

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/platform/googleoauth"
	"mahasigma/backend/internal/usecase"
)

const (
	googleOAuthStateCookie    = "mahasigma_oauth_state"
	googleOAuthVerifierCookie = "mahasigma_oauth_verifier"
	googleOAuthNextCookie     = "mahasigma_oauth_next"
	googleOAuthCookiePath     = "/v1/auth/google"
	googleOAuthStateTTL       = 600
	defaultPostLoginNext      = "/dashboard"
	maxNextPathLength         = 1024
)

type oauthRequestContextKey struct{}

// withOAuthRequest exposes the raw *http.Request to the Google OAuth strict
// handlers, which need to read the short-lived state/next cookies.
func (h *AuthHandler) withOAuthRequest(next api.StrictHandlerFunc, operationID string) api.StrictHandlerFunc {
	if operationID != "StartGoogleOAuth" && operationID != "GoogleOAuthCallback" {
		return next
	}
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, request any) (any, error) {
		return next(context.WithValue(ctx, oauthRequestContextKey{}, r), w, r, request)
	}
}

// googleRedirectResponse implements both generated OAuth response interfaces so
// one 302 response can set Location plus multiple Set-Cookie headers.
type googleRedirectResponse struct {
	location string
	cookies  []*http.Cookie
}

func (r googleRedirectResponse) write(w http.ResponseWriter) error {
	for _, cookie := range r.cookies {
		http.SetCookie(w, cookie)
	}
	w.Header().Set("Location", r.location)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusFound)
	return nil
}

func (r googleRedirectResponse) VisitStartGoogleOAuthResponse(w http.ResponseWriter) error {
	return r.write(w)
}

func (r googleRedirectResponse) VisitGoogleOAuthCallbackResponse(w http.ResponseWriter) error {
	return r.write(w)
}

// StartGoogleOAuth handles GET /v1/auth/google/start.
func (h *AuthHandler) StartGoogleOAuth(_ context.Context, request api.StartGoogleOAuthRequestObject) (api.StartGoogleOAuthResponseObject, error) {
	baseURL := h.service.PublicBaseURL()
	secure := h.secureCookies()
	if !h.service.GoogleOAuthConfigured() {
		return googleRedirectResponse{
			location: loginErrorRedirect(baseURL, "not_configured"),
			cookies:  clearGoogleOAuthCookies(secure),
		}, nil
	}

	next := canonicalNextPath(request.Params.Next)
	state, err := newOAuthState()
	if err != nil {
		slog.Error("generate google oauth state failed")
		return googleRedirectResponse{
			location: loginErrorRedirect(baseURL, "oauth_failed"),
			cookies:  clearGoogleOAuthCookies(secure),
		}, nil
	}
	codeVerifier, err := googleoauth.NewCodeVerifier()
	if err != nil {
		slog.Error("generate google oauth pkce verifier failed")
		return googleRedirectResponse{
			location: loginErrorRedirect(baseURL, "oauth_failed"),
			cookies:  clearGoogleOAuthCookies(secure),
		}, nil
	}
	authorizationURL, err := h.service.GoogleAuthURL(state, googleoauth.CodeChallengeS256(codeVerifier))
	if err != nil {
		if errors.Is(err, usecase.ErrGoogleNotConfigured) {
			return googleRedirectResponse{
				location: loginErrorRedirect(baseURL, "not_configured"),
				cookies:  clearGoogleOAuthCookies(secure),
			}, nil
		}
		slog.Warn("build google authorization url failed", "reason", "oauth_failed")
		return googleRedirectResponse{
			location: loginErrorRedirect(baseURL, "oauth_failed"),
			cookies:  clearGoogleOAuthCookies(secure),
		}, nil
	}

	cookies := []*http.Cookie{
		{
			Name:     googleOAuthStateCookie,
			Value:    state,
			Path:     googleOAuthCookiePath,
			MaxAge:   googleOAuthStateTTL,
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		},
		{
			Name:     googleOAuthVerifierCookie,
			Value:    codeVerifier,
			Path:     googleOAuthCookiePath,
			MaxAge:   googleOAuthStateTTL,
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		},
		{
			Name:     googleOAuthNextCookie,
			Value:    encodeNextCookie(next),
			Path:     googleOAuthCookiePath,
			MaxAge:   googleOAuthStateTTL,
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		},
	}
	return googleRedirectResponse{location: authorizationURL, cookies: cookies}, nil
}

// GoogleOAuthCallback handles GET /v1/auth/google/callback.
func (h *AuthHandler) GoogleOAuthCallback(ctx context.Context, request api.GoogleOAuthCallbackRequestObject) (api.GoogleOAuthCallbackResponseObject, error) {
	baseURL := h.service.PublicBaseURL()
	secure := h.secureCookies()
	fail := func(code string) (api.GoogleOAuthCallbackResponseObject, error) {
		return googleRedirectResponse{
			location: loginErrorRedirect(baseURL, code),
			cookies:  clearGoogleOAuthCookies(secure),
		}, nil
	}

	if !h.service.GoogleOAuthConfigured() {
		return fail("not_configured")
	}
	if providerError := paramValue(request.Params.Error); providerError != "" {
		if providerError == "access_denied" {
			return fail("denied")
		}
		return fail("oauth_failed")
	}

	httpRequest := oauthRequestFromContext(ctx)
	stateCookie := cookieValue(httpRequest, googleOAuthStateCookie)
	state := paramValue(request.Params.State)
	if stateCookie == "" || state == "" || subtle.ConstantTimeCompare([]byte(stateCookie), []byte(state)) != 1 {
		return fail("state")
	}
	codeVerifier := cookieValue(httpRequest, googleOAuthVerifierCookie)
	if codeVerifier == "" {
		return fail("oauth_failed")
	}
	code := paramValue(request.Params.Code)
	if code == "" {
		return fail("oauth_failed")
	}

	user, err := h.service.LoginWithGoogle(ctx, code, codeVerifier)
	if err != nil {
		switch {
		case errors.Is(err, usecase.ErrGoogleNotConfigured):
			return fail("not_configured")
		case errors.Is(err, usecase.ErrGoogleEmailUnverified):
			return fail("email_unverified")
		case errors.Is(err, usecase.ErrGoogleEmailNotSupported):
			return fail("email_not_supported")
		case errors.Is(err, usecase.ErrGoogleUserInactive):
			return fail("inactive")
		default:
			slog.Warn("google oauth callback failed", "error", oauthFailureLogValue(err))
			return fail("oauth_failed")
		}
	}
	if !user.IsActive {
		return fail("inactive")
	}

	if err := h.sessions.RenewToken(ctx); err != nil {
		slog.Error("renew auth session failed")
		return fail("oauth_failed")
	}
	h.sessions.Put(ctx, "userID", user.ID)
	h.sessions.Put(ctx, "emailVerified", user.EmailVerifiedAt != nil)

	next := sanitizeInternalPath(nextFromCookie(cookieValue(httpRequest, googleOAuthNextCookie)))
	return googleRedirectResponse{
		location: loginSuccessRedirect(baseURL, next),
		cookies:  clearGoogleOAuthCookies(secure),
	}, nil
}

func (h *AuthHandler) secureCookies() bool {
	return h.sessions != nil && h.sessions.Cookie.Secure
}

func oauthRequestFromContext(ctx context.Context) *http.Request {
	request, _ := ctx.Value(oauthRequestContextKey{}).(*http.Request)
	return request
}

func cookieValue(request *http.Request, name string) string {
	if request == nil {
		return ""
	}
	cookie, err := request.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func paramValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func newOAuthState() (string, error) {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value[:]), nil
}

func encodeNextCookie(next string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(next))
}

func nextFromCookie(value string) string {
	if value == "" {
		return ""
	}
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return ""
	}
	return string(decoded)
}

// canonicalNextPath sanitizes the optional `next` query parameter.
func canonicalNextPath(raw *string) string {
	if raw == nil {
		return defaultPostLoginNext
	}
	return sanitizeInternalPath(*raw)
}

// sanitizeInternalPath only allows internal absolute paths. Anything that
// could become an open redirect (scheme, host, protocol-relative URL,
// backslash, control/whitespace characters, overlong value) falls back to
// /dashboard.
func sanitizeInternalPath(value string) string {
	if value == "" || len(value) > maxNextPathLength {
		return defaultPostLoginNext
	}
	if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") {
		return defaultPostLoginNext
	}
	if strings.Contains(value, "\\") || strings.Contains(strings.ToLower(value), "%5c") {
		return defaultPostLoginNext
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f || unicode.IsControl(r) || unicode.IsSpace(r) {
			return defaultPostLoginNext
		}
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.User != nil || parsed.Opaque != "" {
		return defaultPostLoginNext
	}
	if !strings.HasPrefix(parsed.Path, "/") || strings.HasPrefix(parsed.Path, "//") || strings.Contains(parsed.Path, "\\") {
		return defaultPostLoginNext
	}
	return value
}

func loginSuccessRedirect(baseURL, next string) string {
	query := url.Values{}
	query.Set("google", "1")
	query.Set("next", next)
	return strings.TrimRight(baseURL, "/") + "/login?" + query.Encode()
}

func loginErrorRedirect(baseURL, code string) string {
	query := url.Values{}
	query.Set("google_error", code)
	return strings.TrimRight(baseURL, "/") + "/login?" + query.Encode()
}

func clearGoogleOAuthCookies(secure bool) []*http.Cookie {
	cleared := make([]*http.Cookie, 0, 3)
	for _, name := range []string{googleOAuthStateCookie, googleOAuthVerifierCookie, googleOAuthNextCookie} {
		cleared = append(cleared, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     googleOAuthCookiePath,
			MaxAge:   -1,
			Expires:  time.Unix(1, 0).UTC(),
			HttpOnly: true,
			Secure:   secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
	return cleared
}

// oauthFailureLogValue returns only sanitized error text for logs. The usecase
// wraps provider failures with fixed stage messages and never includes tokens,
// secrets, or raw provider bodies.
func oauthFailureLogValue(err error) string {
	if err == nil {
		return "unknown"
	}
	if errors.Is(err, usecase.ErrGoogleOAuthFailed) {
		return err.Error()
	}
	return "unexpected error"
}
