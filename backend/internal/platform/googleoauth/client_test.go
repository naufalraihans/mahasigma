package googleoauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

const rfc7636Verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
const rfc7636Challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"

func TestPKCEHelpers(t *testing.T) {
	if got := CodeChallengeS256(rfc7636Verifier); got != rfc7636Challenge {
		t.Fatalf("CodeChallengeS256(RFC 7636 vector) = %q, want %q", got, rfc7636Challenge)
	}
	allowed := regexp.MustCompile(`^[A-Za-z0-9\-._~]{43,128}$`)
	first, err := NewCodeVerifier()
	if err != nil {
		t.Fatalf("NewCodeVerifier() error = %v", err)
	}
	second, err := NewCodeVerifier()
	if err != nil {
		t.Fatalf("NewCodeVerifier() error = %v", err)
	}
	for _, verifier := range []string{first, second} {
		if len(verifier) != 43 || !allowed.MatchString(verifier) {
			t.Fatalf("NewCodeVerifier() = %q (len=%d), want 43 base64url chars", verifier, len(verifier))
		}
	}
	if first == second {
		t.Fatal("NewCodeVerifier() returned duplicate verifier values")
	}
	challenge := CodeChallengeS256(first)
	if len(challenge) != 43 || !allowed.MatchString(challenge) || challenge == first {
		t.Fatalf("CodeChallengeS256() = %q, want 43-char base64url digest", challenge)
	}
}

func TestClientNotConfigured(t *testing.T) {
	cases := []*Client{
		NewClient("", "secret", "http://localhost:8080/v1/auth/google/callback", Endpoints{}, nil),
		NewClient("id", " ", "http://localhost:8080/v1/auth/google/callback", Endpoints{}, nil),
		NewClient("id", "secret", "", Endpoints{}, nil),
		nil,
	}
	for index, client := range cases {
		if client.Configured() {
			t.Fatalf("case %d: Configured() = true, want false", index)
		}
		if _, err := client.AuthCodeURL("state", rfc7636Challenge); err == nil {
			t.Fatalf("case %d: AuthCodeURL() error = nil, want not configured", index)
		}
		if _, err := client.Exchange(context.Background(), "code", rfc7636Verifier); err == nil {
			t.Fatalf("case %d: Exchange() error = nil, want not configured", index)
		}
		if _, err := client.UserInfo(context.Background(), "token"); err == nil {
			t.Fatalf("case %d: UserInfo() error = nil, want not configured", index)
		}
	}
}

func TestAuthCodeURL(t *testing.T) {
	client := NewClient(
		"  fake-client-id  ",
		"  fake-client-secret  ",
		"  http://localhost:8080/v1/auth/google/callback  ",
		Endpoints{},
		nil,
	)
	if !client.Configured() {
		t.Fatal("Configured() = false, want true")
	}
	raw, err := client.AuthCodeURL("state-token-123", rfc7636Challenge)
	if err != nil {
		t.Fatalf("AuthCodeURL() error = %v", err)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse AuthCodeURL: %v", err)
	}
	if parsed.Scheme != "https" || parsed.Host != "accounts.google.com" || parsed.Path != "/o/oauth2/v2/auth" {
		t.Fatalf("authorization endpoint = %s://%s%s, want Google production auth endpoint", parsed.Scheme, parsed.Host, parsed.Path)
	}
	query := parsed.Query()
	want := map[string]string{
		"client_id":             "fake-client-id",
		"redirect_uri":          "http://localhost:8080/v1/auth/google/callback",
		"response_type":         "code",
		"scope":                 "openid email profile",
		"state":                 "state-token-123",
		"prompt":                "select_account",
		"access_type":           "online",
		"code_challenge":        rfc7636Challenge,
		"code_challenge_method": "S256",
	}
	for key, value := range want {
		if got := query.Get(key); got != value {
			t.Errorf("query %s = %q, want %q", key, got, value)
		}
	}
	if len(query) != len(want) {
		t.Errorf("query keys = %v, want exactly %d keys", query, len(want))
	}
	if strings.Contains(raw, "fake-client-secret") {
		t.Fatal("authorization URL exposed client secret")
	}

	if _, err := client.AuthCodeURL("state-token-123", "  "); err == nil {
		t.Fatal("AuthCodeURL() accepted empty PKCE challenge")
	}
}

func TestExchangeAndUserInfoAgainstFakeGoogleServer(t *testing.T) {
	var tokenMethod, tokenContentType string
	var tokenForm url.Values
	var userInfoAuthz, userInfoMethod string
	expectedChallenge := CodeChallengeS256(rfc7636Verifier)

	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		tokenMethod = r.Method
		tokenContentType = r.Header.Get("Content-Type")
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		tokenForm = r.PostForm
		verifier := tokenForm.Get("code_verifier")
		if verifier == "" || CodeChallengeS256(verifier) != expectedChallenge {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"PKCE verification failed"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "fake-access-token",
			"token_type":   "Bearer",
			"expires_in":   3600,
			"scope":        "openid email profile",
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		userInfoMethod = r.Method
		userInfoAuthz = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sub":            "google-sub-1",
			"email":          "User@Example.com",
			"email_verified": true,
			"name":           "Google User",
			"hd":             "sekolah.example",
		})
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := NewClient(
		"fake-client-id",
		"fake-client-secret",
		"http://localhost:8080/v1/auth/google/callback",
		Endpoints{AuthURL: server.URL + "/auth", TokenURL: server.URL + "/token", UserInfoURL: server.URL + "/userinfo"},
		server.Client(),
	)

	token, err := client.Exchange(context.Background(), "auth-code-1", rfc7636Verifier)
	if err != nil {
		t.Fatalf("Exchange() error = %v", err)
	}
	if token.AccessToken != "fake-access-token" || token.TokenType != "Bearer" || token.ExpiresIn != 3600 {
		t.Fatalf("Exchange() token = %+v, want fake access token", token)
	}
	if tokenMethod != http.MethodPost {
		t.Errorf("token method = %s, want POST", tokenMethod)
	}
	if tokenContentType != "application/x-www-form-urlencoded" {
		t.Errorf("token Content-Type = %q, want application/x-www-form-urlencoded", tokenContentType)
	}
	wantForm := map[string]string{
		"client_id":     "fake-client-id",
		"client_secret": "fake-client-secret",
		"code":          "auth-code-1",
		"code_verifier": rfc7636Verifier,
		"redirect_uri":  "http://localhost:8080/v1/auth/google/callback",
		"grant_type":    "authorization_code",
	}
	for key, value := range wantForm {
		if got := tokenForm.Get(key); got != value {
			t.Errorf("token form %s = %q, want %q", key, got, value)
		}
	}
	if len(tokenForm) != len(wantForm) {
		t.Errorf("token form keys = %v, want exactly %d keys", tokenForm, len(wantForm))
	}

	info, err := client.UserInfo(context.Background(), token.AccessToken)
	if err != nil {
		t.Fatalf("UserInfo() error = %v", err)
	}
	if info.Sub != "google-sub-1" || info.Email != "User@Example.com" || !info.EmailVerified || info.Name != "Google User" || info.HD != "sekolah.example" {
		t.Fatalf("UserInfo() = %+v, want fake Google profile including hd", info)
	}
	if userInfoMethod != http.MethodGet {
		t.Errorf("userinfo method = %s, want GET", userInfoMethod)
	}
	if userInfoAuthz != "Bearer fake-access-token" {
		t.Errorf("userinfo Authorization = %q, want Bearer access token", userInfoAuthz)
	}
}

func TestExchangePKCEVerifierMissingOrMismatchFails(t *testing.T) {
	challenge := CodeChallengeS256(rfc7636Verifier)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = r.ParseForm()
		verifier := r.PostForm.Get("code_verifier")
		if verifier == "" || CodeChallengeS256(verifier) != challenge {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"unexpected"}`))
	}))
	defer server.Close()
	client := NewClient("fake-client-id", "fake-client-secret", "http://localhost:8080/v1/auth/google/callback", Endpoints{TokenURL: server.URL}, server.Client())

	if _, err := client.Exchange(context.Background(), "auth-code", "  "); err == nil {
		t.Fatal("Exchange() accepted empty code_verifier")
	}
	if calls != 0 {
		t.Fatalf("token endpoint calls = %d after empty verifier, want 0", calls)
	}

	mismatchVerifier := "wrong-verifier-wrong-verifier-wrong-verifier"
	if _, err := client.Exchange(context.Background(), "auth-code", mismatchVerifier); err == nil || !strings.Contains(err.Error(), "HTTP 400") {
		t.Fatalf("Exchange(mismatched verifier) error = %v, want HTTP 400", err)
	}
	if calls != 1 {
		t.Fatalf("token endpoint calls = %d, want 1", calls)
	}

	if _, err := client.Exchange(context.Background(), "auth-code", rfc7636Verifier); err != nil {
		t.Fatalf("Exchange(matching verifier) error = %v", err)
	}
}

func TestUserInfoAcceptsStringEmailVerified(t *testing.T) {
	cases := []struct {
		payload string
		want    bool
		wantErr bool
	}{
		{payload: `{"sub":"s","email":"e@example.test","email_verified":"true"}`, want: true},
		{payload: `{"sub":"s","email":"e@example.test","email_verified":"false"}`, want: false},
		{payload: `{"sub":"s","email":"e@example.test","email_verified":false}`, want: false},
		{payload: `{"sub":"s","email":"e@example.test"}`, want: false},
		{payload: `{"sub":"s","email":"e@example.test","email_verified":123}`, wantErr: true},
	}
	for _, tc := range cases {
		var info UserInfo
		err := json.Unmarshal([]byte(tc.payload), &info)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("Unmarshal(%s) error = nil, want error", tc.payload)
			}
			continue
		}
		if err != nil {
			t.Fatalf("Unmarshal(%s) error = %v", tc.payload, err)
		}
		if info.EmailVerified != tc.want {
			t.Errorf("Unmarshal(%s) EmailVerified = %v, want %v", tc.payload, info.EmailVerified, tc.want)
		}
	}
}

func TestExchangeErrorsAreSanitized(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{
			name: "http error status does not echo body",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"secret fake-client-secret auth-code-1 rfc-verifier"}`))
			},
			want: "HTTP 400",
		},
		{
			name: "server error status",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			},
			want: "HTTP 500",
		},
		{
			name: "invalid json",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("not json"))
			},
			want: "invalid response",
		},
		{
			name: "missing access token",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"token_type":"Bearer"}`))
			},
			want: "no access token",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(tc.handler)
			defer server.Close()
			client := NewClient("fake-client-id", "fake-client-secret", "http://localhost:8080/v1/auth/google/callback", Endpoints{TokenURL: server.URL}, server.Client())
			_, err := client.Exchange(context.Background(), "auth-code-1", rfc7636Verifier)
			if err == nil {
				t.Fatal("Exchange() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Exchange() error = %q, want substring %q", err.Error(), tc.want)
			}
			for _, secret := range []string{"fake-client-secret", "auth-code-1", "fake-access-token", rfc7636Verifier} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("Exchange() error leaked %q: %v", secret, err)
				}
			}
		})
	}
}

func TestExchangeNetworkErrorIsSanitized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	endpoint := server.URL
	server.Close()

	client := NewClient("fake-client-id", "fake-client-secret", "http://localhost:8080/v1/auth/google/callback", Endpoints{TokenURL: endpoint}, nil)
	_, err := client.Exchange(context.Background(), "auth-code-1", rfc7636Verifier)
	if err == nil {
		t.Fatal("Exchange() error = nil, want network error")
	}
	for _, secret := range []string{"fake-client-secret", "auth-code-1", rfc7636Verifier, endpoint} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("Exchange() error leaked %q: %v", secret, err)
		}
	}
}

func TestUserInfoErrorsAreSanitized(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
		want    string
	}{
		{
			name: "unauthorized",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid_token","token":"fake-access-token"}`))
			},
			want: "HTTP 401",
		},
		{
			name: "invalid json",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("{"))
			},
			want: "invalid response",
		},
		{
			name: "invalid email_verified",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"sub":"s","email":"e@example.test","email_verified":7}`))
			},
			want: "invalid response",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(tc.handler)
			defer server.Close()
			client := NewClient("fake-client-id", "fake-client-secret", "http://localhost:8080/v1/auth/google/callback", Endpoints{UserInfoURL: server.URL}, server.Client())
			_, err := client.UserInfo(context.Background(), "fake-access-token")
			if err == nil {
				t.Fatal("UserInfo() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("UserInfo() error = %q, want substring %q", err.Error(), tc.want)
			}
			for _, secret := range []string{"fake-access-token", "fake-client-secret"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("UserInfo() error leaked %q: %v", secret, err)
				}
			}
		})
	}

	client := NewClient("fake-client-id", "fake-client-secret", "http://localhost:8080/v1/auth/google/callback", Endpoints{UserInfoURL: "http://127.0.0.1:1/userinfo"}, nil)
	if _, err := client.UserInfo(context.Background(), "  "); err == nil {
		t.Fatal("UserInfo() accepted empty access token")
	}
}
