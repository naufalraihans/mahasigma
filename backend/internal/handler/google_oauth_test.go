package handler_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/middleware"
	"mahasigma/backend/internal/platform/googleoauth"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/usecase"

	"github.com/alexedwards/scs/v2"
)

const fakeGoogleAuthURL = "https://accounts.google.com/o/oauth2/v2/auth?client_id=fake-client&response_type=code"

func newGoogleOAuthMux(service *authHandlerService, configureSessions func(*scs.SessionManager)) (*http.ServeMux, *scs.SessionManager) {
	sessions := scs.New()
	sessions.Cookie.Name = "mahasigma_session"
	if configureSessions != nil {
		configureSessions(sessions)
	}
	authHandler := handler.NewAuthHandler(service, sessions, ratelimit.New())
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)
	mux.Handle("GET /v1/user/google-test", sessions.LoadAndSave(middleware.RequireAuth(sessions, service, middleware.RequireVerified(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))))
	return mux, sessions
}

func googleStart(t *testing.T, mux http.Handler, next string) *httptest.ResponseRecorder {
	t.Helper()
	target := "/v1/auth/google/start"
	if next != "" {
		target += "?next=" + url.QueryEscape(next)
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
	return recorder
}

func cookieByName(cookies []*http.Cookie, name string) *http.Cookie {
	for _, cookie := range cookies {
		if cookie.Name == name {
			return cookie
		}
	}
	return nil
}

func googleCallback(t *testing.T, mux http.Handler, query url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	target := "/v1/auth/google/callback"
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	request := httptest.NewRequest(http.MethodGet, target, nil)
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

func startCookiesForCallback(t *testing.T, mux http.Handler) (string, []*http.Cookie) {
	t.Helper()
	start := googleStart(t, mux, "")
	if start.Code != http.StatusFound {
		t.Fatalf("start status = %d, want 302", start.Code)
	}
	state := cookieByName(start.Result().Cookies(), "mahasigma_oauth_state")
	if state == nil || state.Value == "" {
		t.Fatal("start response did not set oauth state cookie")
	}
	return state.Value, start.Result().Cookies()
}

func TestGoogleStartNotConfiguredRedirectsToLoginError(t *testing.T) {
	service := &authHandlerService{user: testHandlerUser(), googleConfigured: false}
	mux, _ := newGoogleOAuthMux(service, nil)

	recorder := googleStart(t, mux, "/tryout")
	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", recorder.Code)
	}
	if got := recorder.Header().Get("Location"); got != "http://localhost:5173/login?google_error=not_configured" {
		t.Fatalf("Location = %q, want not_configured login redirect", got)
	}
	if got := recorder.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	cookies := recorder.Result().Cookies()
	for _, name := range []string{"mahasigma_oauth_state", "mahasigma_oauth_verifier", "mahasigma_oauth_next"} {
		cookie := cookieByName(cookies, name)
		if cookie == nil || cookie.MaxAge >= 0 || cookie.Value != "" {
			t.Errorf("%s cookie was not cleared: %+v", name, cookie)
		}
	}
	if cookieByName(cookies, "mahasigma_session") != nil {
		t.Error("not_configured start response set a session cookie")
	}
	if service.googleAuthState != "" || service.googleAuthChallenge != "" || service.googleLoginCalls != 0 {
		t.Fatal("unconfigured start called Google OAuth service")
	}
}

func TestGoogleStartRedirectsWithStateAndSanitizedNext(t *testing.T) {
	service := &authHandlerService{user: testHandlerUser(), googleConfigured: true, googleAuthURL: fakeGoogleAuthURL}
	mux, _ := newGoogleOAuthMux(service, nil)

	recorder := googleStart(t, mux, "/tryout?filter=1")
	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", recorder.Code)
	}
	cookies := recorder.Result().Cookies()
	state := cookieByName(cookies, "mahasigma_oauth_state")
	if state == nil || state.Value == "" || len(state.Value) < 32 {
		t.Fatalf("state cookie = %+v, want long random state", state)
	}
	verifierCookie := cookieByName(cookies, "mahasigma_oauth_verifier")
	if verifierCookie == nil || len(verifierCookie.Value) != 43 {
		t.Fatalf("verifier cookie = %+v, want 43-char PKCE verifier", verifierCookie)
	}
	challenge := googleoauth.CodeChallengeS256(verifierCookie.Value)
	if service.googleAuthChallenge != challenge {
		t.Fatal("GoogleAuthURL did not receive the S256 challenge for the verifier cookie")
	}
	wantLocation := fakeGoogleAuthURL + "&code_challenge=" + challenge + "&code_challenge_method=S256"
	if got := recorder.Header().Get("Location"); got != wantLocation {
		t.Fatalf("Location = %q, want %q", got, wantLocation)
	}
	if service.googleAuthState != state.Value {
		t.Fatal("GoogleAuthURL did not receive the state stored in the cookie")
	}
	for _, cookie := range []*http.Cookie{state, verifierCookie, cookieByName(cookies, "mahasigma_oauth_next")} {
		if cookie == nil {
			t.Fatal("missing OAuth cookie")
		}
		switch cookie.Name {
		case "mahasigma_oauth_state", "mahasigma_oauth_verifier", "mahasigma_oauth_next":
		default:
			t.Fatalf("unexpected cookie name %q", cookie.Name)
		}
		if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/v1/auth/google" || cookie.MaxAge != 600 || cookie.Secure {
			t.Errorf("cookie %s attributes = %+v, want HttpOnly SameSite=Lax Path=/v1/auth/google Max-Age=600 Secure=false", cookie.Name, cookie)
		}
	}
	nextCookie := cookieByName(cookies, "mahasigma_oauth_next")
	decodedNext, err := base64.RawURLEncoding.DecodeString(nextCookie.Value)
	if err != nil || string(decodedNext) != "/tryout?filter=1" {
		t.Fatalf("next cookie = %q (%v), want encoded /tryout?filter=1", nextCookie.Value, err)
	}

	// Two starts must produce different unguessable state and verifier values.
	second := googleStart(t, mux, "/tryout?filter=1")
	secondCookies := second.Result().Cookies()
	secondState := cookieByName(secondCookies, "mahasigma_oauth_state")
	secondVerifier := cookieByName(secondCookies, "mahasigma_oauth_verifier")
	if secondState == nil || secondState.Value == state.Value {
		t.Fatal("consecutive Google starts reused the same state")
	}
	if secondVerifier == nil || secondVerifier.Value == verifierCookie.Value {
		t.Fatal("consecutive Google starts reused the same PKCE verifier")
	}

	sanitization := []struct {
		raw  string
		want string
	}{
		{raw: "/dashboard", want: "/dashboard"},
		{raw: "/tryout?filter=1&page=2", want: "/tryout?filter=1&page=2"},
		{raw: "//evil.example/path", want: "/dashboard"},
		{raw: "https://evil.example/login", want: "/dashboard"},
		{raw: `/\evil.example`, want: "/dashboard"},
		{raw: `/%5Cevil.example`, want: "/dashboard"},
		{raw: `/%2F%2Fevil.example`, want: "/dashboard"},
		{raw: "/ok\r\nLocation: https://evil.example", want: "/dashboard"},
		{raw: "/ok with space", want: "/dashboard"},
		{raw: "/" + strings.Repeat("a", 1025), want: "/dashboard"},
	}
	for _, tc := range sanitization {
		rec := googleStart(t, mux, tc.raw)
		cookie := cookieByName(rec.Result().Cookies(), "mahasigma_oauth_next")
		if cookie == nil {
			t.Fatalf("next=%q: missing next cookie", tc.raw)
		}
		decoded, err := base64.RawURLEncoding.DecodeString(cookie.Value)
		if err != nil || string(decoded) != tc.want {
			t.Errorf("next=%q decoded next = %q (%v), want %q", tc.raw, string(decoded), err, tc.want)
		}
	}
}

func TestGoogleStartSecureCookiesInProduction(t *testing.T) {
	service := &authHandlerService{user: testHandlerUser(), googleConfigured: true, googleAuthURL: fakeGoogleAuthURL}
	mux, _ := newGoogleOAuthMux(service, func(sessions *scs.SessionManager) {
		sessions.Cookie.Secure = true
	})
	recorder := googleStart(t, mux, "/dashboard")
	for _, name := range []string{"mahasigma_oauth_state", "mahasigma_oauth_verifier", "mahasigma_oauth_next"} {
		cookie := cookieByName(recorder.Result().Cookies(), name)
		if cookie == nil || !cookie.Secure {
			t.Errorf("%s cookie Secure = false, want true in production", name)
		}
	}
}

func TestGoogleCallbackRejectsStateErrorsAndMissingCode(t *testing.T) {
	service := &authHandlerService{user: testHandlerUser(), googleConfigured: true, googleAuthURL: fakeGoogleAuthURL}
	mux, _ := newGoogleOAuthMux(service, nil)

	// No state cookie/query at all.
	recorder := googleCallback(t, mux, nil)
	assertGoogleErrorRedirect(t, recorder, "state")
	if service.googleLoginCalls != 0 {
		t.Fatal("callback without state called LoginWithGoogle")
	}

	stateValue, cookies := startCookiesForCallback(t, mux)
	wrongState := googleCallback(t, mux, url.Values{"code": {"auth-code"}, "state": {"wrong-state"}}, cookies...)
	assertGoogleErrorRedirect(t, wrongState, "state")

	noState := googleCallback(t, mux, url.Values{"code": {"auth-code"}}, cookies...)
	assertGoogleErrorRedirect(t, noState, "state")

	missingCode := googleCallback(t, mux, url.Values{"state": {stateValue}}, cookies...)
	assertGoogleErrorRedirect(t, missingCode, "oauth_failed")

	withoutVerifier := []*http.Cookie{cookieByName(cookies, "mahasigma_oauth_state"), cookieByName(cookies, "mahasigma_oauth_next")}
	missingVerifier := googleCallback(t, mux, url.Values{"code": {"auth-code"}, "state": {stateValue}}, withoutVerifier...)
	assertGoogleErrorRedirect(t, missingVerifier, "oauth_failed")
	if service.googleLoginCalls != 0 {
		t.Fatal("callback with invalid state/code/missing verifier called LoginWithGoogle")
	}

	denied := googleCallback(t, mux, url.Values{"error": {"access_denied"}, "state": {stateValue}}, cookies...)
	assertGoogleErrorRedirect(t, denied, "denied")

	otherError := googleCallback(t, mux, url.Values{"error": {"server_error"}, "state": {stateValue}}, cookies...)
	assertGoogleErrorRedirect(t, otherError, "oauth_failed")
}

func TestGoogleCallbackMapsUsecaseErrorsToRedirectCodes(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode string
	}{
		{name: "email unverified", err: usecase.ErrGoogleEmailUnverified, wantCode: "email_unverified"},
		{name: "email not supported", err: usecase.ErrGoogleEmailNotSupported, wantCode: "email_not_supported"},
		{name: "inactive", err: usecase.ErrGoogleUserInactive, wantCode: "inactive"},
		{name: "not configured", err: usecase.ErrGoogleNotConfigured, wantCode: "not_configured"},
		{name: "oauth failed", err: fmt.Errorf("%w: token endpoint returned HTTP 500", usecase.ErrGoogleOAuthFailed), wantCode: "oauth_failed"},
		{name: "unexpected", err: fmt.Errorf("database credentials leaked?"), wantCode: "oauth_failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := &authHandlerService{
				user:             testHandlerUser(),
				googleConfigured: true,
				googleAuthURL:    fakeGoogleAuthURL,
				googleLoginErr:   tc.err,
			}
			mux, _ := newGoogleOAuthMux(service, nil)
			stateValue, cookies := startCookiesForCallback(t, mux)
			verifierCookie := cookieByName(cookies, "mahasigma_oauth_verifier")
			recorder := googleCallback(t, mux, url.Values{"code": {"auth-code"}, "state": {stateValue}}, cookies...)
			assertGoogleErrorRedirect(t, recorder, tc.wantCode)
			if service.googleLoginCalls != 1 {
				t.Fatalf("LoginWithGoogle calls = %d, want 1", service.googleLoginCalls)
			}
			if verifierCookie == nil || service.googleLoginVerifier != verifierCookie.Value || service.googleLoginCode != "auth-code" {
				t.Fatalf("LoginWithGoogle received (code=%q, verifier matches cookie=%v), want callback code and verifier cookie", service.googleLoginCode, verifierCookie != nil && service.googleLoginVerifier == verifierCookie.Value)
			}
			if cookieByName(recorder.Result().Cookies(), "mahasigma_session") != nil {
				t.Fatal("failed callback created a session cookie")
			}
		})
	}
}

func TestGoogleCallbackNotConfigured(t *testing.T) {
	service := &authHandlerService{user: testHandlerUser(), googleConfigured: false}
	mux, _ := newGoogleOAuthMux(service, nil)
	recorder := googleCallback(t, mux, url.Values{"code": {"auth-code"}, "state": {"state"}})
	assertGoogleErrorRedirect(t, recorder, "not_configured")
	if service.googleLoginCalls != 0 {
		t.Fatal("unconfigured callback called LoginWithGoogle")
	}
}

func TestGoogleCallbackSuccessCreatesSessionAndRedirects(t *testing.T) {
	verifiedAt := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	verifiedUser := testHandlerUser()
	verifiedUser.Role = "admin"
	verifiedUser.EmailVerifiedAt = &verifiedAt

	service := &authHandlerService{
		user:             verifiedUser,
		googleConfigured: true,
		googleAuthURL:    fakeGoogleAuthURL,
		googleLoginUser:  verifiedUser,
	}
	mux, _ := newGoogleOAuthMux(service, nil)

	start := googleStart(t, mux, "/tryout?filter=1")
	startCookies := start.Result().Cookies()
	stateCookie := cookieByName(startCookies, "mahasigma_oauth_state")
	verifierCookie := cookieByName(startCookies, "mahasigma_oauth_verifier")
	if stateCookie == nil || verifierCookie == nil {
		t.Fatal("start did not set state and verifier cookies")
	}
	callback := googleCallback(t, mux, url.Values{"code": {"auth-code"}, "state": {stateCookie.Value}}, startCookies...)
	if callback.Code != http.StatusFound {
		t.Fatalf("callback status = %d, want 302", callback.Code)
	}
	if service.googleLoginCode != "auth-code" || service.googleLoginVerifier != verifierCookie.Value {
		t.Fatalf("LoginWithGoogle got (code=%q, verifier=%q), want code and verifier cookie", service.googleLoginCode, service.googleLoginVerifier)
	}
	wantLocation := "http://localhost:5173/login?google=1&next=%2Ftryout%3Ffilter%3D1"
	if got := callback.Header().Get("Location"); got != wantLocation {
		t.Fatalf("callback Location = %q, want %q", got, wantLocation)
	}
	if got := callback.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	cookies := callback.Result().Cookies()
	sessionCookie := cookieByName(cookies, "mahasigma_session")
	if sessionCookie == nil || sessionCookie.Value == "" || !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteLaxMode || sessionCookie.Path != "/" {
		t.Fatalf("session cookie = %+v, want HttpOnly SameSite=Lax Path=/ session", sessionCookie)
	}
	for _, name := range []string{"mahasigma_oauth_state", "mahasigma_oauth_verifier", "mahasigma_oauth_next"} {
		cookie := cookieByName(cookies, name)
		if cookie == nil || cookie.MaxAge >= 0 || cookie.Value != "" {
			t.Errorf("%s cookie was not cleared on success: %+v", name, cookie)
		}
	}
	if strings.Contains(callback.Header().Get("Location"), "person@example.com") {
		t.Fatal("callback redirect exposed user data")
	}

	me := httptest.NewRecorder()
	meRequest := httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil)
	meRequest.AddCookie(sessionCookie)
	mux.ServeHTTP(me, meRequest)
	if me.Code != http.StatusOK {
		t.Fatalf("GET /v1/auth/me after Google callback status = %d, want 200", me.Code)
	}
	var response map[string]any
	if err := json.Unmarshal(me.Body.Bytes(), &response); err != nil {
		t.Fatalf("me response is not JSON: %v", err)
	}
	if response["role"] != "admin" || response["email"] != "person@example.com" || response["email_verified_at"] == nil {
		t.Fatalf("me after Google callback = %v, want verified admin user", response)
	}

	protected := httptest.NewRecorder()
	protectedRequest := httptest.NewRequest(http.MethodGet, "/v1/user/google-test", nil)
	protectedRequest.AddCookie(sessionCookie)
	mux.ServeHTTP(protected, protectedRequest)
	if protected.Code != http.StatusNoContent {
		t.Fatalf("verified protected route after Google callback status = %d, want 204", protected.Code)
	}
}

func TestGoogleCallbackDefaultsNextAndRejectsTamperedNextCookie(t *testing.T) {
	verifiedAt := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	verifiedUser := testHandlerUser()
	verifiedUser.EmailVerifiedAt = &verifiedAt
	service := &authHandlerService{
		user:             verifiedUser,
		googleConfigured: true,
		googleAuthURL:    fakeGoogleAuthURL,
		googleLoginUser:  verifiedUser,
	}
	mux, _ := newGoogleOAuthMux(service, nil)

	// No next param -> default /dashboard.
	start := googleStart(t, mux, "")
	stateCookie := cookieByName(start.Result().Cookies(), "mahasigma_oauth_state")
	callback := googleCallback(t, mux, url.Values{"code": {"auth-code"}, "state": {stateCookie.Value}}, start.Result().Cookies()...)
	if got := callback.Header().Get("Location"); got != "http://localhost:5173/login?google=1&next=%2Fdashboard" {
		t.Fatalf("default callback Location = %q, want default /dashboard", got)
	}

	// Tampered next cookie pointing to an external URL falls back to /dashboard.
	start = googleStart(t, mux, "/dashboard")
	startCookies := start.Result().Cookies()
	stateCookie = cookieByName(startCookies, "mahasigma_oauth_state")
	verifierCookie := cookieByName(startCookies, "mahasigma_oauth_verifier")
	if verifierCookie == nil {
		t.Fatal("start did not set verifier cookie")
	}
	tampered := &http.Cookie{Name: "mahasigma_oauth_next", Value: base64.RawURLEncoding.EncodeToString([]byte("//evil.example/steal"))}
	callback = googleCallback(t, mux, url.Values{"code": {"auth-code"}, "state": {stateCookie.Value}}, stateCookie, verifierCookie, tampered)
	if got := callback.Header().Get("Location"); got != "http://localhost:5173/login?google=1&next=%2Fdashboard" {
		t.Fatalf("tampered next callback Location = %q, want fallback /dashboard", got)
	}
}

func TestGoogleCallbackSuccessUsesSecureCookiesWhenConfigured(t *testing.T) {
	verifiedAt := time.Date(2026, time.December, 20, 10, 0, 0, 0, time.UTC)
	verifiedUser := testHandlerUser()
	verifiedUser.EmailVerifiedAt = &verifiedAt
	service := &authHandlerService{
		user:             verifiedUser,
		googleConfigured: true,
		googleAuthURL:    fakeGoogleAuthURL,
		googleLoginUser:  verifiedUser,
	}
	mux, _ := newGoogleOAuthMux(service, func(sessions *scs.SessionManager) {
		sessions.Cookie.Secure = true
	})
	start := googleStart(t, mux, "")
	stateCookie := cookieByName(start.Result().Cookies(), "mahasigma_oauth_state")
	callback := googleCallback(t, mux, url.Values{"code": {"auth-code"}, "state": {stateCookie.Value}}, start.Result().Cookies()...)
	cookies := callback.Result().Cookies()
	sessionCookie := cookieByName(cookies, "mahasigma_session")
	if sessionCookie == nil || !sessionCookie.Secure {
		t.Fatalf("production session cookie = %+v, want Secure", sessionCookie)
	}
	for _, name := range []string{"mahasigma_oauth_state", "mahasigma_oauth_verifier", "mahasigma_oauth_next"} {
		cookie := cookieByName(cookies, name)
		if cookie == nil || !cookie.Secure || cookie.MaxAge >= 0 {
			t.Errorf("production cleared cookie %s = %+v, want Secure and cleared", name, cookie)
		}
	}
}

func assertGoogleErrorRedirect(t *testing.T, recorder *httptest.ResponseRecorder, code string) {
	t.Helper()
	if recorder.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302 (body: %s)", recorder.Code, recorder.Body.String())
	}
	want := "http://localhost:5173/login?google_error=" + code
	if got := recorder.Header().Get("Location"); got != want {
		t.Fatalf("Location = %q, want %q", got, want)
	}
	cookies := recorder.Result().Cookies()
	for _, name := range []string{"mahasigma_oauth_state", "mahasigma_oauth_verifier", "mahasigma_oauth_next"} {
		cookie := cookieByName(cookies, name)
		if cookie == nil || cookie.MaxAge >= 0 || cookie.Value != "" {
			t.Errorf("%s cookie was not cleared on error redirect: %+v", name, cookie)
		}
	}
}
