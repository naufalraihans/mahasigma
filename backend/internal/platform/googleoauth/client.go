package googleoauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultAuthURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	DefaultTokenURL    = "https://oauth2.googleapis.com/token"
	DefaultUserInfoURL = "https://www.googleapis.com/oauth2/v3/userinfo"

	scope              = "openid email profile"
	maxResponseBody    = 1 << 20
	defaultHTTPTimeout = 10 * time.Second
)

// ErrNotConfigured is returned when any of client ID, client secret, or redirect URL is empty.
var ErrNotConfigured = errors.New("google oauth is not configured")

// Endpoints groups the Google OAuth HTTP endpoints. Tests inject fake httptest URLs here.
type Endpoints struct {
	AuthURL     string
	TokenURL    string
	UserInfoURL string
}

// DefaultEndpoints returns Google's production OAuth endpoints.
func DefaultEndpoints() Endpoints {
	return Endpoints{
		AuthURL:     DefaultAuthURL,
		TokenURL:    DefaultTokenURL,
		UserInfoURL: DefaultUserInfoURL,
	}
}

// Client implements the Google authorization-code flow using only the standard library.
type Client struct {
	clientID     string
	clientSecret string
	redirectURL  string
	endpoints    Endpoints
	httpClient   *http.Client
}

// NewClient constructs an OAuth client. Empty endpoint fields fall back to Google's
// defaults, and a nil httpClient uses a client with a short timeout.
func NewClient(clientID, clientSecret, redirectURL string, endpoints Endpoints, httpClient *http.Client) *Client {
	defaults := DefaultEndpoints()
	if strings.TrimSpace(endpoints.AuthURL) == "" {
		endpoints.AuthURL = defaults.AuthURL
	}
	if strings.TrimSpace(endpoints.TokenURL) == "" {
		endpoints.TokenURL = defaults.TokenURL
	}
	if strings.TrimSpace(endpoints.UserInfoURL) == "" {
		endpoints.UserInfoURL = defaults.UserInfoURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return &Client{
		clientID:     strings.TrimSpace(clientID),
		clientSecret: strings.TrimSpace(clientSecret),
		redirectURL:  strings.TrimSpace(redirectURL),
		endpoints:    endpoints,
		httpClient:   httpClient,
	}
}

// Configured reports whether all required OAuth settings are present.
func (c *Client) Configured() bool {
	return c != nil && c.clientID != "" && c.clientSecret != "" && c.redirectURL != ""
}

// AuthCodeURL builds the Google authorization URL for the given opaque state
// and PKCE S256 code challenge.
func (c *Client) AuthCodeURL(state, codeChallenge string) (string, error) {
	if !c.Configured() {
		return "", ErrNotConfigured
	}
	authorizationURL, err := url.Parse(c.endpoints.AuthURL)
	if err != nil || (authorizationURL.Scheme != "http" && authorizationURL.Scheme != "https") || authorizationURL.Host == "" {
		return "", errors.New("google auth endpoint is invalid")
	}
	if strings.TrimSpace(codeChallenge) == "" {
		return "", errors.New("code challenge is required")
	}
	query := url.Values{}
	query.Set("client_id", c.clientID)
	query.Set("redirect_uri", c.redirectURL)
	query.Set("response_type", "code")
	query.Set("scope", scope)
	query.Set("state", state)
	query.Set("prompt", "select_account")
	query.Set("access_type", "online")
	query.Set("code_challenge", codeChallenge)
	query.Set("code_challenge_method", CodeChallengeMethodS256)
	authorizationURL.RawQuery = query.Encode()
	return authorizationURL.String(), nil
}

// Token is the subset of Google's token response needed for the userinfo call.
type Token struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
	Scope       string `json:"scope"`
}

// Exchange trades an authorization code and its PKCE verifier for tokens using
// Google's form-encoded token endpoint.
func (c *Client) Exchange(ctx context.Context, code, codeVerifier string) (Token, error) {
	if !c.Configured() {
		return Token{}, ErrNotConfigured
	}
	if strings.TrimSpace(codeVerifier) == "" {
		return Token{}, errors.New("code verifier is required")
	}
	form := url.Values{}
	form.Set("client_id", c.clientID)
	form.Set("client_secret", c.clientSecret)
	form.Set("code", code)
	form.Set("code_verifier", codeVerifier)
	form.Set("redirect_uri", c.redirectURL)
	form.Set("grant_type", "authorization_code")

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoints.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return Token{}, errors.New("token request could not be created")
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")

	response, err := c.httpClient.Do(request)
	if err != nil {
		// Deliberately drop the transport error: callers only get a sanitized stage error.
		return Token{}, errors.New("token request failed")
	}
	defer drainAndClose(response.Body)

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return Token{}, fmt.Errorf("token endpoint returned HTTP %d", response.StatusCode)
	}
	var token Token
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResponseBody)).Decode(&token); err != nil {
		return Token{}, errors.New("token endpoint returned an invalid response")
	}
	if strings.TrimSpace(token.AccessToken) == "" {
		return Token{}, errors.New("token endpoint returned no access token")
	}
	return token, nil
}

// UserInfo holds the verified identity fields returned by Google's userinfo endpoint.
type UserInfo struct {
	Sub           string
	Email         string
	EmailVerified bool
	Name          string
	// HD is the Google Workspace hosted domain ("hd") when present.
	HD string
}

// UnmarshalJSON accepts email_verified as either a JSON boolean or a "true"/"false" string.
func (u *UserInfo) UnmarshalJSON(data []byte) error {
	var raw struct {
		Sub           string          `json:"sub"`
		Email         string          `json:"email"`
		EmailVerified json.RawMessage `json:"email_verified"`
		Name          string          `json:"name"`
		HD            string          `json:"hd"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	verified, err := parseEmailVerified(raw.EmailVerified)
	if err != nil {
		return err
	}
	u.Sub = raw.Sub
	u.Email = raw.Email
	u.EmailVerified = verified
	u.Name = raw.Name
	u.HD = raw.HD
	return nil
}

// UserInfo fetches the Google profile for an access token.
func (c *Client) UserInfo(ctx context.Context, accessToken string) (UserInfo, error) {
	if !c.Configured() {
		return UserInfo{}, ErrNotConfigured
	}
	if strings.TrimSpace(accessToken) == "" {
		return UserInfo{}, errors.New("access token is empty")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoints.UserInfoURL, nil)
	if err != nil {
		return UserInfo{}, errors.New("userinfo request could not be created")
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	request.Header.Set("Accept", "application/json")

	response, err := c.httpClient.Do(request)
	if err != nil {
		// Deliberately drop the transport error so tokens or request details never leak.
		return UserInfo{}, errors.New("userinfo request failed")
	}
	defer drainAndClose(response.Body)

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return UserInfo{}, fmt.Errorf("userinfo endpoint returned HTTP %d", response.StatusCode)
	}
	var info UserInfo
	if err := json.NewDecoder(io.LimitReader(response.Body, maxResponseBody)).Decode(&info); err != nil {
		return UserInfo{}, errors.New("userinfo endpoint returned an invalid response")
	}
	return info, nil
}

func parseEmailVerified(raw json.RawMessage) (bool, error) {
	trimmed := strings.TrimSpace(string(raw))
	switch trimmed {
	case "", "null", "false":
		return false, nil
	case "true":
		return true, nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		switch strings.ToLower(strings.TrimSpace(text)) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
	}
	return false, errors.New("invalid email_verified value")
}

func drainAndClose(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, maxResponseBody))
	_ = body.Close()
}
