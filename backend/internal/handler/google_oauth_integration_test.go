package handler_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/middleware"
	"mahasigma/backend/internal/platform/googleoauth"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/session"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

type fakeGoogleProvider struct {
	server       *httptest.Server
	clientID     string
	clientSecret string
	redirectURL  string

	mu            sync.Mutex
	profiles      map[string]googleoauth.UserInfo
	challenges    map[string]string
	tokens        map[string]googleoauth.UserInfo
	lastTokenForm url.Values
	tokenCalls    int
	userInfoCalls int
}

func newFakeGoogleProvider(clientID, clientSecret, redirectURL string) *fakeGoogleProvider {
	provider := &fakeGoogleProvider{
		clientID:     clientID,
		clientSecret: clientSecret,
		redirectURL:  redirectURL,
		profiles:     make(map[string]googleoauth.UserInfo),
		challenges:   make(map[string]string),
		tokens:       make(map[string]googleoauth.UserInfo),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/auth", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			http.Error(w, "bad token request", http.StatusBadRequest)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		form := r.PostForm
		provider.mu.Lock()
		defer provider.mu.Unlock()
		provider.tokenCalls++
		provider.lastTokenForm = cloneValues(form)
		if form.Get("client_id") != provider.clientID ||
			form.Get("client_secret") != provider.clientSecret ||
			form.Get("redirect_uri") != provider.redirectURL ||
			form.Get("grant_type") != "authorization_code" {
			http.Error(w, "invalid client or grant", http.StatusBadRequest)
			return
		}
		code := form.Get("code")
		verifier := form.Get("code_verifier")
		expectedChallenge := provider.challenges[code]
		if verifier == "" || expectedChallenge == "" || googleoauth.CodeChallengeS256(verifier) != expectedChallenge {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"PKCE verification failed"}`))
			return
		}
		profile, ok := provider.profiles[code]
		if !ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"fake provider rejected code"}`))
			return
		}
		accessToken := "fake-access-token-" + code
		provider.tokens[accessToken] = profile
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": accessToken,
			"token_type":   "Bearer",
			"expires_in":   3600,
		})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		authz := r.Header.Get("Authorization")
		if r.Method != http.MethodGet || !strings.HasPrefix(authz, "Bearer ") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		provider.mu.Lock()
		provider.userInfoCalls++
		profile, ok := provider.tokens[strings.TrimPrefix(authz, "Bearer ")]
		provider.mu.Unlock()
		if !ok {
			http.Error(w, "unknown token", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sub":            profile.Sub,
			"email":          profile.Email,
			"email_verified": profile.EmailVerified,
			"name":           profile.Name,
			"hd":             profile.HD,
		})
	})
	provider.server = httptest.NewServer(mux)
	return provider
}

func (p *fakeGoogleProvider) Close() { p.server.Close() }

func (p *fakeGoogleProvider) SetProfile(code string, profile googleoauth.UserInfo) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.profiles[code] = profile
}

func (p *fakeGoogleProvider) SetChallenge(code, challenge string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.challenges[code] = challenge
}

func (p *fakeGoogleProvider) TokenForm() url.Values {
	p.mu.Lock()
	defer p.mu.Unlock()
	return cloneValues(p.lastTokenForm)
}

func (p *fakeGoogleProvider) Calls() (int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tokenCalls, p.userInfoCalls
}

func cloneValues(values url.Values) url.Values {
	cloned := make(url.Values, len(values))
	for key, entries := range values {
		cloned[key] = append([]string(nil), entries...)
	}
	return cloned
}

func googleIntRequest(t *testing.T, mux http.Handler, method, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, nil)
	for _, cookie := range cookies {
		if cookie != nil {
			request.AddCookie(cookie)
		}
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

func googleIntCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func googleIntStart(t *testing.T, mux http.Handler, next string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/v1/auth/google/start"
	if next != "" {
		path += "?next=" + url.QueryEscape(next)
	}
	recorder := googleIntRequest(t, mux, http.MethodGet, path)
	if recorder.Code != http.StatusFound {
		t.Fatalf("start status = %d, want 302", recorder.Code)
	}
	return recorder
}

func assertGoogleIntError(t *testing.T, recorder *httptest.ResponseRecorder, frontendBase, code string) {
	t.Helper()
	if recorder.Code != http.StatusFound {
		t.Fatalf("callback status = %d, want 302 (body: %s)", recorder.Code, recorder.Body.String())
	}
	want := frontendBase + "/login?google_error=" + code
	if got := recorder.Header().Get("Location"); got != want {
		t.Fatalf("callback Location = %q, want %q", got, want)
	}
	cookies := recorder.Result().Cookies()
	for _, name := range []string{"mahasigma_oauth_state", "mahasigma_oauth_verifier", "mahasigma_oauth_next"} {
		cookie := googleIntCookie(cookies, name)
		if cookie == nil || cookie.MaxAge >= 0 || cookie.Value != "" {
			t.Errorf("%s cookie was not cleared on callback: %+v", name, cookie)
		}
	}
	if sessionCookie := googleIntCookie(cookies, "mahasigma_session"); sessionCookie != nil && sessionCookie.Value != "" {
		t.Fatal("failed callback issued a session cookie")
	}
}

func TestGoogleOAuthPostgresFlow(t *testing.T) {
	if os.Getenv("MAHASIGMA_GOOGLE_OAUTH_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_GOOGLE_OAUTH_INTEGRATION=1 to use the configured local PostgreSQL database")
	}
	timezone.UseGMT7()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal("load integration configuration")
	}
	pool, err := database.NewPool(context.Background(), cfg.PoolConfig)
	if err != nil {
		t.Fatal("connect to configured PostgreSQL database")
	}
	defer pool.Close()
	ctx := context.Background()

	var randomPart [12]byte
	if _, err := rand.Read(randomPart[:]); err != nil {
		t.Fatal("create unique integration suffix")
	}
	suffix := hex.EncodeToString(randomPart[:])

	const (
		frontendBase       = "http://localhost:5173"
		googleClientID     = "fake-google-client-id"
		googleClientSecret = "fake-google-client-secret"
		googleRedirectURL  = "http://localhost:8080/v1/auth/google/callback"
	)
	provider := newFakeGoogleProvider(googleClientID, googleClientSecret, googleRedirectURL)
	defer provider.Close()

	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, false)
	if err != nil {
		t.Fatal("configure PostgreSQL sessions")
	}
	defer stopSessions()

	repo := repository.NewAuth(pool)
	googleClient := googleoauth.NewClient(googleClientID, googleClientSecret, googleRedirectURL, googleoauth.Endpoints{
		AuthURL:     provider.server.URL + "/auth",
		TokenURL:    provider.server.URL + "/token",
		UserInfoURL: provider.server.URL + "/userinfo",
	}, provider.server.Client())
	service := usecase.NewAuth(repo, &integrationMailer{}, frontendBase, usecase.WithGoogleOAuth(googleClient))
	authHandler := handler.NewAuthHandler(service, sessions, ratelimit.New())
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)
	mux.Handle("GET /v1/user/google-integration", sessions.LoadAndSave(middleware.RequireAuth(sessions, service, middleware.RequireVerified(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))))

	var trackedEmails []string
	trackEmail := func(email string) string {
		trackedEmails = append(trackedEmails, email)
		return email
	}
	var sessionCookies []*http.Cookie
	defer func() {
		for _, cookie := range sessionCookies {
			if sessionCtx, loadErr := sessions.Load(context.Background(), cookie.Value); loadErr == nil {
				_ = sessions.Destroy(sessionCtx)
			}
		}
		for _, email := range trackedEmails {
			_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE email = $1", email)
		}
	}()

	startFlow := func(t *testing.T, next string) (*httptest.ResponseRecorder, string, []*http.Cookie, string) {
		t.Helper()
		startRecorder := googleIntStart(t, mux, next)
		location, err := url.Parse(startRecorder.Header().Get("Location"))
		if err != nil || !strings.HasPrefix(startRecorder.Header().Get("Location"), provider.server.URL+"/auth?") {
			t.Fatalf("start Location = %q, want fake Google auth endpoint", startRecorder.Header().Get("Location"))
		}
		query := location.Query()
		wantParams := map[string]string{
			"client_id":             googleClientID,
			"redirect_uri":          googleRedirectURL,
			"response_type":         "code",
			"scope":                 "openid email profile",
			"prompt":                "select_account",
			"access_type":           "online",
			"code_challenge_method": "S256",
		}
		for key, want := range wantParams {
			if got := query.Get(key); got != want {
				t.Errorf("auth URL %s = %q, want %q", key, got, want)
			}
		}
		state := query.Get("state")
		if state == "" {
			t.Fatal("auth URL state is empty")
		}
		cookies := startRecorder.Result().Cookies()
		stateCookie := googleIntCookie(cookies, "mahasigma_oauth_state")
		if stateCookie == nil || stateCookie.Value != state || !stateCookie.HttpOnly || stateCookie.SameSite != http.SameSiteLaxMode || stateCookie.Path != "/v1/auth/google" || stateCookie.MaxAge <= 0 || stateCookie.MaxAge > 600 {
			t.Fatalf("state cookie = %+v, want matching HttpOnly SameSite=Lax cookie with Max-Age <= 600", stateCookie)
		}
		verifierCookie := googleIntCookie(cookies, "mahasigma_oauth_verifier")
		if verifierCookie == nil || len(verifierCookie.Value) != 43 || !verifierCookie.HttpOnly || verifierCookie.SameSite != http.SameSiteLaxMode || verifierCookie.Path != "/v1/auth/google" || verifierCookie.MaxAge <= 0 || verifierCookie.MaxAge > 600 {
			t.Fatalf("verifier cookie = %+v, want 43-char HttpOnly SameSite=Lax PKCE verifier cookie", verifierCookie)
		}
		if got, want := query.Get("code_challenge"), googleoauth.CodeChallengeS256(verifierCookie.Value); got == "" || got != want {
			t.Fatalf("auth URL code_challenge = %q, want S256(verifier cookie) = %q", got, want)
		}
		if nextCookie := googleIntCookie(cookies, "mahasigma_oauth_next"); nextCookie == nil || !nextCookie.HttpOnly || nextCookie.SameSite != http.SameSiteLaxMode || nextCookie.Path != "/v1/auth/google" || nextCookie.MaxAge <= 0 || nextCookie.MaxAge > 600 {
			t.Fatalf("next cookie = %+v, want HttpOnly SameSite=Lax cookie", nextCookie)
		}
		return startRecorder, state, cookies, location.String()
	}

	callbackFlow := func(t *testing.T, next, code string) (*httptest.ResponseRecorder, *http.Cookie) {
		t.Helper()
		_, state, cookies, authURL := startFlow(t, next)
		parsedAuthURL, err := url.Parse(authURL)
		if err != nil {
			t.Fatalf("parse fake Google auth URL: %v", err)
		}
		provider.SetChallenge(code, parsedAuthURL.Query().Get("code_challenge"))
		callbackPath := "/v1/auth/google/callback?" + url.Values{"code": {code}, "state": {state}}.Encode()
		callbackRecorder := googleIntRequest(t, mux, http.MethodGet, callbackPath, cookies...)
		sessionCookie := googleIntCookie(callbackRecorder.Result().Cookies(), "mahasigma_session")
		if sessionCookie != nil && sessionCookie.Value != "" {
			sessionCookies = append(sessionCookies, sessionCookie)
		}
		return callbackRecorder, sessionCookie
	}

	meRequest := func(t *testing.T, cookie *http.Cookie) (int, map[string]any) {
		t.Helper()
		recorder := googleIntRequest(t, mux, http.MethodGet, "/v1/auth/me", cookie)
		var body map[string]any
		if recorder.Code == http.StatusOK {
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("me response is not JSON: %v", err)
			}
		}
		return recorder.Code, body
	}

	newGoogleUserCode := "code-new-" + suffix
	newGoogleUserSub := "google-sub-new-" + suffix
	newGoogleUserEmail := "google.new." + suffix + "@gmail.com"

	t.Run("start builds Google authorization redirect with state and next cookies", func(t *testing.T) {
		startRecorder, state, cookies, _ := startFlow(t, "/tryout?filter=1")
		if len(state) < 32 {
			t.Fatalf("state length = %d, want >= 32", len(state))
		}
		nextCookie := googleIntCookie(cookies, "mahasigma_oauth_next")
		decoded, err := base64.RawURLEncoding.DecodeString(nextCookie.Value)
		if err != nil || string(decoded) != "/tryout?filter=1" {
			t.Fatalf("next cookie = %q (%v), want /tryout?filter=1", nextCookie.Value, err)
		}
		if got := startRecorder.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", got)
		}
	})

	t.Run("new Google user is created verified active role user with usable session", func(t *testing.T) {
		trackEmail(newGoogleUserEmail)
		provider.SetProfile(newGoogleUserCode, googleoauth.UserInfo{
			Sub:           newGoogleUserSub,
			Email:         "  Google.New." + suffix + "@Gmail.com  ",
			EmailVerified: true,
			Name:          "  Google New User  ",
		})
		callbackRecorder, sessionCookie := callbackFlow(t, "/tryout?x=1", newGoogleUserCode)
		if callbackRecorder.Code != http.StatusFound {
			t.Fatalf("callback status = %d, want 302", callbackRecorder.Code)
		}
		wantLocation := frontendBase + "/login?google=1&next=%2Ftryout%3Fx%3D1"
		if got := callbackRecorder.Header().Get("Location"); got != wantLocation {
			t.Fatalf("callback Location = %q, want %q", got, wantLocation)
		}
		if sessionCookie == nil || sessionCookie.Value == "" {
			t.Fatal("callback did not set a session cookie")
		}
		if !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode || sessionCookie.Path != "/" {
			t.Fatalf("session cookie = %+v, want HttpOnly SameSite=Lax Path=/", sessionCookie)
		}
		for _, name := range []string{"mahasigma_oauth_state", "mahasigma_oauth_verifier", "mahasigma_oauth_next"} {
			cookie := googleIntCookie(callbackRecorder.Result().Cookies(), name)
			if cookie == nil || cookie.MaxAge >= 0 || cookie.Value != "" {
				t.Errorf("%s cookie was not cleared after success: %+v", name, cookie)
			}
		}

		form := provider.TokenForm()
		wantForm := map[string]string{
			"client_id":     googleClientID,
			"client_secret": googleClientSecret,
			"code":          newGoogleUserCode,
			"redirect_uri":  googleRedirectURL,
			"grant_type":    "authorization_code",
		}
		for key, want := range wantForm {
			if got := form.Get(key); got != want {
				t.Errorf("token form %s = %q, want %q", key, got, want)
			}
		}
		if verifier := form.Get("code_verifier"); len(verifier) != 43 {
			t.Errorf("token form code_verifier length = %d, want 43-char PKCE verifier", len(verifier))
		}
		if tokenCalls, userInfoCalls := provider.Calls(); tokenCalls == 0 || userInfoCalls == 0 {
			t.Fatalf("provider calls = (token=%d, userinfo=%d), want both > 0", tokenCalls, userInfoCalls)
		}

		status, me := meRequest(t, sessionCookie)
		if status != http.StatusOK {
			t.Fatalf("GET /v1/auth/me after callback status = %d, want 200", status)
		}
		if me["email"] != newGoogleUserEmail || me["name"] != "Google New User" || me["role"] != "user" || me["is_active"] != true {
			t.Fatalf("me = %v, want normalized verified active role=user", me)
		}
		verifiedAt, ok := me["email_verified_at"].(string)
		if !ok || !strings.HasSuffix(verifiedAt, "+07:00") {
			t.Fatalf("email_verified_at = %v, want GMT+7 timestamp", me["email_verified_at"])
		}
		if _, leaked := me["password_hash"]; leaked {
			t.Fatal("me response exposed password_hash")
		}

		protected := googleIntRequest(t, mux, http.MethodGet, "/v1/user/google-integration", sessionCookie)
		if protected.Code != http.StatusNoContent {
			t.Fatalf("verified protected route status = %d, want 204", protected.Code)
		}

		var googleSub, role, name, passwordHash string
		var isActive bool
		var dbVerifiedAt *time.Time
		if err := pool.QueryRow(ctx, "SELECT google_sub, role::text, is_active, email_verified_at, name, password_hash FROM users WHERE email = $1", newGoogleUserEmail).Scan(
			&googleSub, &role, &isActive, &dbVerifiedAt, &name, &passwordHash,
		); err != nil {
			t.Fatal("load new Google user row")
		}
		if googleSub != newGoogleUserSub || role != "user" || !isActive || dbVerifiedAt == nil || name != "Google New User" {
			t.Fatalf("new Google user row = (sub=%q, role=%q, active=%v, verified=%v, name=%q), want verified active role=user", googleSub, role, isActive, dbVerifiedAt, name)
		}
		if !strings.HasPrefix(passwordHash, "$2") || auth.CheckPassword("", passwordHash) || auth.CheckPassword("password-123", passwordHash) {
			t.Fatal("new Google user password_hash is not an unusable bcrypt placeholder")
		}

		// Existing email/password login endpoint must not accept the placeholder credential.
		loginBody, _ := json.Marshal(map[string]string{"email": newGoogleUserEmail, "password": "password-123"})
		login := authRequest(t, mux, http.MethodPost, "/v1/auth/login", string(loginBody), nil)
		if login.Code != http.StatusUnauthorized {
			t.Fatalf("password login for Google-only user status = %d, want 401", login.Code)
		}
	})

	t.Run("returning google_sub logs into the same account", func(t *testing.T) {
		changedEmail := trackEmail("changed." + suffix + "@example.test")
		provider.SetProfile("code-returning-"+suffix, googleoauth.UserInfo{
			Sub:           newGoogleUserSub,
			Email:         changedEmail,
			EmailVerified: true,
			Name:          "Changed Name",
		})
		callbackRecorder, sessionCookie := callbackFlow(t, "", "code-returning-"+suffix)
		if callbackRecorder.Code != http.StatusFound {
			t.Fatalf("callback status = %d, want 302", callbackRecorder.Code)
		}
		if got := callbackRecorder.Header().Get("Location"); got != frontendBase+"/login?google=1&next=%2Fdashboard" {
			t.Fatalf("callback Location = %q, want default /dashboard success redirect", got)
		}
		if sessionCookie == nil {
			t.Fatal("returning google_sub login did not create session")
		}
		status, me := meRequest(t, sessionCookie)
		if status != http.StatusOK || me["email"] != newGoogleUserEmail || me["name"] != "Google New User" || me["role"] != "user" {
			t.Fatalf("returning google_sub me = (%d, %v), want original email/name/role", status, me)
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE google_sub = $1", newGoogleUserSub).Scan(&count); err != nil || count != 1 {
			t.Fatalf("users with returning google_sub = %d (%v), want 1", count, err)
		}
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE email = $1", changedEmail).Scan(&count); err != nil || count != 0 {
			t.Fatalf("users with changed Google email = %d (%v), want 0", count, err)
		}
	})

	t.Run("existing Gmail admin email/password account auto-links and keeps password login", func(t *testing.T) {
		email := trackEmail("admin.link." + suffix + "@gmail.com")
		passwordHash, err := auth.HashPassword("admin-existing-pass-123")
		if err != nil {
			t.Fatal("hash admin fixture password")
		}
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, 'Existing Admin', 'admin', true, NULL)
			RETURNING id`, email, passwordHash).Scan(&existingID); err != nil {
			t.Fatal("insert existing admin fixture")
		}

		sub := "google-sub-admin-" + suffix
		provider.SetProfile("code-admin-"+suffix, googleoauth.UserInfo{
			Sub:           sub,
			Email:         strings.ToUpper(email),
			EmailVerified: true,
			Name:          "Google Admin Name",
		})
		callbackRecorder, sessionCookie := callbackFlow(t, "/dashboard", "code-admin-"+suffix)
		if callbackRecorder.Code != http.StatusFound {
			t.Fatalf("callback status = %d, want 302", callbackRecorder.Code)
		}
		if got := callbackRecorder.Header().Get("Location"); got != frontendBase+"/login?google=1&next=%2Fdashboard" {
			t.Fatalf("callback Location = %q, want success redirect", got)
		}
		if sessionCookie == nil {
			t.Fatal("admin auto-link did not create session")
		}
		status, me := meRequest(t, sessionCookie)
		if status != http.StatusOK || me["role"] != "admin" || me["name"] != "Existing Admin" || me["email"] != email {
			t.Fatalf("auto-linked admin me = (%d, %v), want preserved admin role/name", status, me)
		}
		if me["email_verified_at"] == nil {
			t.Fatal("auto-linked admin email was not verified")
		}

		var googleSub, role, name, storedHash string
		var isActive bool
		var dbVerifiedAt *time.Time
		if err := pool.QueryRow(ctx, "SELECT google_sub, role::text, is_active, email_verified_at, name, password_hash FROM users WHERE id = $1", existingID).Scan(
			&googleSub, &role, &isActive, &dbVerifiedAt, &name, &storedHash,
		); err != nil {
			t.Fatal("reload auto-linked admin")
		}
		if googleSub != sub || role != "admin" || !isActive || dbVerifiedAt == nil || name != "Existing Admin" || storedHash != passwordHash {
			t.Fatalf("auto-linked admin row = (sub=%q, role=%q, active=%v, verified=%v, name=%q, hashChanged=%v), want preserved admin credentials with google_sub and verification", googleSub, role, isActive, dbVerifiedAt, name, storedHash != passwordHash)
		}

		// Email/password login continues to work with the original password.
		loginBody, _ := json.Marshal(map[string]string{"email": email, "password": "admin-existing-pass-123"})
		login := authRequest(t, mux, http.MethodPost, "/v1/auth/login", string(loginBody), nil)
		if login.Code != http.StatusOK {
			t.Fatalf("password login after Google auto-link status = %d, want 200", login.Code)
		}
		loginCookie := googleIntCookie(login.Result().Cookies(), "mahasigma_session")
		if loginCookie == nil {
			t.Fatal("password login did not set session cookie")
		}
		sessionCookies = append(sessionCookies, loginCookie)
		status, me = meRequest(t, loginCookie)
		if status != http.StatusOK || me["role"] != "admin" {
			t.Fatalf("me after password login = (%d, %v), want admin", status, me)
		}
	})

	t.Run("existing verified role user with Workspace hosted domain auto-links preserving verification timestamp", func(t *testing.T) {
		email := trackEmail("user.link." + suffix + "@sekolah.example")
		passwordHash, err := auth.HashPassword("user-existing-pass-123")
		if err != nil {
			t.Fatal("hash user fixture password")
		}
		verifiedAt := time.Date(2025, time.January, 2, 3, 4, 5, 0, time.UTC)
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, 'Existing Verified User', 'user', true, $3)
			RETURNING id`, email, passwordHash, verifiedAt).Scan(&existingID); err != nil {
			t.Fatal("insert existing verified user fixture")
		}

		sub := "google-sub-user-" + suffix
		provider.SetProfile("code-user-"+suffix, googleoauth.UserInfo{
			Sub:           sub,
			Email:         email,
			EmailVerified: true,
			Name:          "Google User Name",
			HD:            "sekolah.example",
		})
		callbackRecorder, sessionCookie := callbackFlow(t, "", "code-user-"+suffix)
		if callbackRecorder.Code != http.StatusFound || sessionCookie == nil {
			t.Fatalf("callback status=%d session=%v, want success", callbackRecorder.Code, sessionCookie != nil)
		}
		status, me := meRequest(t, sessionCookie)
		if status != http.StatusOK || me["role"] != "user" || me["name"] != "Existing Verified User" {
			t.Fatalf("auto-linked user me = (%d, %v), want preserved role=user/name", status, me)
		}
		var googleSub, role, storedHash string
		var dbVerifiedAt time.Time
		if err := pool.QueryRow(ctx, "SELECT google_sub, role::text, email_verified_at, password_hash FROM users WHERE id = $1", existingID).Scan(&googleSub, &role, &dbVerifiedAt, &storedHash); err != nil {
			t.Fatal("reload auto-linked user")
		}
		if googleSub != sub || role != "user" || !dbVerifiedAt.Equal(verifiedAt) || storedHash != passwordHash {
			t.Fatalf("auto-linked user row = (sub=%q, role=%q, verified=%s, hashChanged=%v), want preserved user/hash/verification", googleSub, role, dbVerifiedAt, storedHash != passwordHash)
		}
	})

	t.Run("existing non-Gmail non-Workspace account is rejected without auto-link", func(t *testing.T) {
		email := trackEmail("corp.user." + suffix + "@example.test")
		passwordHash, err := auth.HashPassword("corp-pass-123")
		if err != nil {
			t.Fatal("hash corporate fixture password")
		}
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, 'Corporate Admin', 'admin', true, NULL)
			RETURNING id`, email, passwordHash).Scan(&existingID); err != nil {
			t.Fatal("insert corporate existing user fixture")
		}
		sub := "google-sub-corp-" + suffix
		provider.SetProfile("code-corp-"+suffix, googleoauth.UserInfo{
			Sub:           sub,
			Email:         strings.ToUpper(email),
			EmailVerified: true,
			Name:          "Google Corp",
			HD:            "",
		})
		callbackRecorder, sessionCookie := callbackFlow(t, "", "code-corp-"+suffix)
		assertGoogleIntError(t, callbackRecorder, frontendBase, "email_not_supported")
		if sessionCookie != nil {
			t.Fatal("non-Gmail/non-Workspace existing account received a session cookie")
		}

		var googleSub *string
		var verifiedAt *time.Time
		var role, name, storedHash string
		if err := pool.QueryRow(ctx, "SELECT google_sub, email_verified_at, role::text, name, password_hash FROM users WHERE id = $1", existingID).Scan(
			&googleSub, &verifiedAt, &role, &name, &storedHash,
		); err != nil {
			t.Fatal("reload corporate existing user")
		}
		if googleSub != nil || verifiedAt != nil || role != "admin" || name != "Corporate Admin" || storedHash != passwordHash {
			t.Fatalf("rejected auto-link mutated corporate user: sub=%v verified=%v role=%q name=%q hashChanged=%v", googleSub, verifiedAt, role, name, storedHash != passwordHash)
		}
		var linkedCount int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE google_sub = $1", sub).Scan(&linkedCount); err != nil || linkedCount != 0 {
			t.Fatalf("rejected auto-link persisted %d google_sub rows (%v), want 0", linkedCount, err)
		}

		// Untouched account can still log in with its original password.
		loginBody, _ := json.Marshal(map[string]string{"email": email, "password": "corp-pass-123"})
		login := authRequest(t, mux, http.MethodPost, "/v1/auth/login", string(loginBody), nil)
		if login.Code != http.StatusOK {
			t.Fatalf("password login for corporate user after rejected Google auto-link status = %d, want 200", login.Code)
		}
		if loginCookie := googleIntCookie(login.Result().Cookies(), "mahasigma_session"); loginCookie != nil {
			sessionCookies = append(sessionCookies, loginCookie)
		}
	})

	t.Run("pre-linked non-Gmail google_sub logs in normally", func(t *testing.T) {
		email := trackEmail("linked.custom." + suffix + "@example.test")
		passwordHash, err := auth.HashPassword("linked-pass-123")
		if err != nil {
			t.Fatal("hash linked fixture password")
		}
		sub := "google-sub-linked-" + suffix
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at, google_sub)
			VALUES ($1, $2, 'Linked Custom', 'admin', true, now(), $3)
			RETURNING id`, email, passwordHash, sub).Scan(&existingID); err != nil {
			t.Fatal("insert pre-linked non-Gmail user fixture")
		}
		provider.SetProfile("code-linked-"+suffix, googleoauth.UserInfo{
			Sub:           sub,
			Email:         email,
			EmailVerified: true,
			Name:          "Google Linked",
			HD:            "",
		})
		callbackRecorder, sessionCookie := callbackFlow(t, "", "code-linked-"+suffix)
		if callbackRecorder.Code != http.StatusFound || sessionCookie == nil {
			t.Fatalf("pre-linked non-Gmail login status=%d session=%v, want success", callbackRecorder.Code, sessionCookie != nil)
		}
		if got := callbackRecorder.Header().Get("Location"); got != frontendBase+"/login?google=1&next=%2Fdashboard" {
			t.Fatalf("pre-linked non-Gmail callback Location = %q, want success redirect", got)
		}
		status, me := meRequest(t, sessionCookie)
		if status != http.StatusOK || me["role"] != "admin" || me["name"] != "Linked Custom" || me["email"] != email {
			t.Fatalf("pre-linked non-Gmail me = (%d, %v), want existing admin account", status, me)
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE google_sub = $1", sub).Scan(&count); err != nil || count != 1 {
			t.Fatalf("users with pre-linked google_sub = %d (%v), want 1", count, err)
		}
	})

	t.Run("inactive user is denied without session or account mutation", func(t *testing.T) {
		email := trackEmail("inactive." + suffix + "@example.test")
		passwordHash, err := auth.HashPassword("inactive-pass-123")
		if err != nil {
			t.Fatal("hash inactive fixture password")
		}
		var existingID int64
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, 'Inactive User', 'user', false, NULL)
			RETURNING id`, email, passwordHash).Scan(&existingID); err != nil {
			t.Fatal("insert inactive user fixture")
		}
		sub := "google-sub-inactive-" + suffix
		provider.SetProfile("code-inactive-"+suffix, googleoauth.UserInfo{
			Sub:           sub,
			Email:         email,
			EmailVerified: true,
			Name:          "Google Inactive",
		})
		callbackRecorder, sessionCookie := callbackFlow(t, "", "code-inactive-"+suffix)
		assertGoogleIntError(t, callbackRecorder, frontendBase, "inactive")
		if sessionCookie != nil {
			t.Fatal("inactive Google user received a session cookie")
		}
		var googleSub *string
		var verifiedAt *time.Time
		if err := pool.QueryRow(ctx, "SELECT google_sub, email_verified_at FROM users WHERE id = $1", existingID).Scan(&googleSub, &verifiedAt); err != nil {
			t.Fatal("reload inactive user")
		}
		if googleSub != nil || verifiedAt != nil {
			t.Fatal("inactive user was linked or verified by denied Google login")
		}

		// Inactive user already linked by google_sub is also denied.
		linkedEmail := trackEmail("inactive.linked." + suffix + "@example.test")
		linkedSub := "google-sub-inactive-linked-" + suffix
		if _, err := pool.Exec(ctx, `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at, google_sub)
			VALUES ($1, $2, 'Inactive Linked', 'user', false, now(), $3)`, linkedEmail, passwordHash, linkedSub); err != nil {
			t.Fatal("insert linked inactive user fixture")
		}
		provider.SetProfile("code-inactive-linked-"+suffix, googleoauth.UserInfo{
			Sub:           linkedSub,
			Email:         linkedEmail,
			EmailVerified: true,
			Name:          "Google Inactive Linked",
		})
		callbackRecorder, sessionCookie = callbackFlow(t, "", "code-inactive-linked-"+suffix)
		assertGoogleIntError(t, callbackRecorder, frontendBase, "inactive")
		if sessionCookie != nil {
			t.Fatal("linked inactive Google user received a session cookie")
		}
	})

	t.Run("unverified or missing Google email and missing subject are rejected", func(t *testing.T) {
		unverifiedEmail := trackEmail("unverified." + suffix + "@example.test")
		provider.SetProfile("code-unverified-"+suffix, googleoauth.UserInfo{
			Sub:           "google-sub-unverified-" + suffix,
			Email:         unverifiedEmail,
			EmailVerified: false,
			Name:          "Unverified User",
		})
		recorder, sessionCookie := callbackFlow(t, "", "code-unverified-"+suffix)
		assertGoogleIntError(t, recorder, frontendBase, "email_unverified")
		if sessionCookie != nil {
			t.Fatal("unverified email received session")
		}

		provider.SetProfile("code-no-email-"+suffix, googleoauth.UserInfo{
			Sub:           "google-sub-no-email-" + suffix,
			Email:         " ",
			EmailVerified: true,
			Name:          "No Email",
		})
		recorder, sessionCookie = callbackFlow(t, "", "code-no-email-"+suffix)
		assertGoogleIntError(t, recorder, frontendBase, "email_unverified")
		if sessionCookie != nil {
			t.Fatal("missing email received session")
		}

		provider.SetProfile("code-no-sub-"+suffix, googleoauth.UserInfo{
			Sub:           " ",
			Email:         trackEmail("no-sub." + suffix + "@example.test"),
			EmailVerified: true,
			Name:          "No Subject",
		})
		recorder, sessionCookie = callbackFlow(t, "", "code-no-sub-"+suffix)
		assertGoogleIntError(t, recorder, frontendBase, "oauth_failed")
		if sessionCookie != nil {
			t.Fatal("missing Google subject received session")
		}

		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE email IN ($1, $2)", unverifiedEmail, "no-sub."+suffix+"@example.test").Scan(&count); err != nil || count != 0 {
			t.Fatalf("rejected profiles created %d users (%v), want 0", count, err)
		}
	})

	t.Run("provider failure gives oauth_failed without leaking tokens or secrets", func(t *testing.T) {
		badCode := "code-unknown-" + suffix
		recorder, sessionCookie := callbackFlow(t, "", badCode)
		assertGoogleIntError(t, recorder, frontendBase, "oauth_failed")
		if sessionCookie != nil {
			t.Fatal("provider failure received session")
		}
		location := recorder.Header().Get("Location")
		for _, secret := range []string{googleClientSecret, badCode, "fake-access-token", "invalid_grant"} {
			if strings.Contains(location, secret) || strings.Contains(recorder.Body.String(), secret) {
				t.Fatalf("callback failure response leaked %q", secret)
			}
		}
	})

	t.Run("PKCE verifier missing or mismatched fails", func(t *testing.T) {
		beforeTokenCalls, _ := provider.Calls()

		// Missing verifier cookie: rejected before calling Google's token endpoint.
		_, _, cookies, _ := startFlow(t, "")
		stateCookie := googleIntCookie(cookies, "mahasigma_oauth_state")
		if stateCookie == nil {
			t.Fatal("start did not set state cookie")
		}
		var withoutVerifier []*http.Cookie
		for _, cookie := range cookies {
			if cookie.Name != "mahasigma_oauth_verifier" {
				withoutVerifier = append(withoutVerifier, cookie)
			}
		}
		missingPath := "/v1/auth/google/callback?" + url.Values{"code": {"code-pkce-missing-" + suffix}, "state": {stateCookie.Value}}.Encode()
		missing := googleIntRequest(t, mux, http.MethodGet, missingPath, withoutVerifier...)
		assertGoogleIntError(t, missing, frontendBase, "oauth_failed")
		afterMissing, _ := provider.Calls()
		if afterMissing != beforeTokenCalls {
			t.Fatalf("missing PKCE verifier called token endpoint: %d -> %d calls", beforeTokenCalls, afterMissing)
		}

		// Mismatched verifier cookie: fake Google token endpoint verifies S256 and rejects.
		pkceEmail := trackEmail("pkce.mismatch." + suffix + "@gmail.com")
		pkceSub := "google-sub-pkce-" + suffix
		code := "code-pkce-mismatch-" + suffix
		provider.SetProfile(code, googleoauth.UserInfo{
			Sub:           pkceSub,
			Email:         pkceEmail,
			EmailVerified: true,
			Name:          "PKCE Mismatch",
		})
		_, state, startCookies, _ := startFlow(t, "")
		var mismatchedCookies []*http.Cookie
		for _, cookie := range startCookies {
			if cookie.Name == "mahasigma_oauth_verifier" {
				mismatchedCookies = append(mismatchedCookies, &http.Cookie{Name: cookie.Name, Value: "wrong-verifier-wrong-verifier-wrong-verifier", Path: cookie.Path})
				continue
			}
			mismatchedCookies = append(mismatchedCookies, cookie)
		}
		mismatchPath := "/v1/auth/google/callback?" + url.Values{"code": {code}, "state": {state}}.Encode()
		mismatch := googleIntRequest(t, mux, http.MethodGet, mismatchPath, mismatchedCookies...)
		assertGoogleIntError(t, mismatch, frontendBase, "oauth_failed")
		afterMismatch, _ := provider.Calls()
		if afterMismatch <= afterMissing {
			t.Fatalf("mismatched PKCE verifier did not reach token endpoint: %d -> %d calls", afterMissing, afterMismatch)
		}
		var count int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE email = $1 OR google_sub = $2", pkceEmail, pkceSub).Scan(&count); err != nil || count != 0 {
			t.Fatalf("mismatched PKCE verifier created %d users (%v), want 0", count, err)
		}
	})

	t.Run("state mismatch, denied consent, and tampered next are rejected safely", func(t *testing.T) {
		// No state cookie/query at all.
		noState := googleIntRequest(t, mux, http.MethodGet, "/v1/auth/google/callback")
		assertGoogleIntError(t, noState, frontendBase, "state")

		startRecorder := googleIntStart(t, mux, "//evil.example/steal")
		cookies := startRecorder.Result().Cookies()
		stateCookie := googleIntCookie(cookies, "mahasigma_oauth_state")
		verifierCookie := googleIntCookie(cookies, "mahasigma_oauth_verifier")
		nextCookie := googleIntCookie(cookies, "mahasigma_oauth_next")
		if stateCookie == nil || verifierCookie == nil || nextCookie == nil {
			t.Fatal("start did not set OAuth cookies")
		}
		safeAuthURL, err := url.Parse(startRecorder.Header().Get("Location"))
		if err != nil {
			t.Fatalf("parse fake Google auth URL: %v", err)
		}
		if safeAuthURL.Query().Get("code_challenge") == "" || safeAuthURL.Query().Get("code_challenge_method") != "S256" {
			t.Fatal("auth URL missing PKCE S256 code_challenge")
		}
		decodedNext, err := base64.RawURLEncoding.DecodeString(nextCookie.Value)
		if err != nil || string(decodedNext) != "/dashboard" {
			t.Fatalf("open-redirect next cookie decoded to %q (%v), want /dashboard", string(decodedNext), err)
		}
		if strings.Contains(startRecorder.Header().Get("Location"), "evil.example") {
			t.Fatal("start Location contained rejected next value")
		}

		wrongStatePath := "/v1/auth/google/callback?" + url.Values{"code": {"code-state-" + suffix}, "state": {"wrong-state"}}.Encode()
		wrongState := googleIntRequest(t, mux, http.MethodGet, wrongStatePath, cookies...)
		assertGoogleIntError(t, wrongState, frontendBase, "state")

		deniedPath := "/v1/auth/google/callback?" + url.Values{"error": {"access_denied"}, "state": {stateCookie.Value}}.Encode()
		denied := googleIntRequest(t, mux, http.MethodGet, deniedPath, cookies...)
		assertGoogleIntError(t, denied, frontendBase, "denied")

		// Valid state/code with rejected next falls back to /dashboard.
		safeEmail := trackEmail("safe.next." + suffix + "@example.test")
		provider.SetProfile("code-safe-"+suffix, googleoauth.UserInfo{
			Sub:           "google-sub-safe-" + suffix,
			Email:         safeEmail,
			EmailVerified: true,
			Name:          "Safe Next User",
		})
		provider.SetChallenge("code-safe-"+suffix, safeAuthURL.Query().Get("code_challenge"))
		callbackPath := "/v1/auth/google/callback?" + url.Values{"code": {"code-safe-" + suffix}, "state": {stateCookie.Value}}.Encode()
		success := googleIntRequest(t, mux, http.MethodGet, callbackPath, cookies...)
		if success.Code != http.StatusFound {
			t.Fatalf("success callback status = %d, want 302", success.Code)
		}
		if got := success.Header().Get("Location"); got != frontendBase+"/login?google=1&next=%2Fdashboard" {
			t.Fatalf("callback Location = %q, want safe default next redirect", got)
		}
		if safeSession := googleIntCookie(success.Result().Cookies(), "mahasigma_session"); safeSession != nil && safeSession.Value != "" {
			sessionCookies = append(sessionCookies, safeSession)
		}
	})

	t.Run("missing configuration redirects with not_configured", func(t *testing.T) {
		unconfiguredClient := googleoauth.NewClient("", "", "", googleoauth.DefaultEndpoints(), nil)
		unconfiguredService := usecase.NewAuth(repo, &integrationMailer{}, frontendBase, usecase.WithGoogleOAuth(unconfiguredClient))
		unconfiguredHandler := handler.NewAuthHandler(unconfiguredService, sessions, ratelimit.New())
		unconfiguredMux := http.NewServeMux()
		unconfiguredHandler.RegisterRoutes(unconfiguredMux)

		startRecorder := googleIntRequest(t, unconfiguredMux, http.MethodGet, "/v1/auth/google/start?next=%2Fdashboard")
		assertGoogleIntError(t, startRecorder, frontendBase, "not_configured")

		callbackRecorder := googleIntRequest(t, unconfiguredMux, http.MethodGet, "/v1/auth/google/callback?code=any&state=any")
		assertGoogleIntError(t, callbackRecorder, frontendBase, "not_configured")
	})
}
