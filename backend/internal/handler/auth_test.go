package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/middleware"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/usecase"

	"github.com/alexedwards/scs/v2"
)

func TestUnverifiedLoginGetsLimitedSessionUntilVerification(t *testing.T) {
	service := &authHandlerService{user: testHandlerUser()}
	sessions := scs.New()
	sessions.Cookie.Name = "mahasigma_session"
	authHandler := handler.NewAuthHandler(service, sessions, ratelimit.New())
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)
	mux.Handle("GET /v1/user/profile", sessions.LoadAndSave(middleware.RequireAuth(sessions, service, middleware.RequireVerified(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))))

	login := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":"person@example.com","password":"password-123"}`))
	loginRecorder := httptest.NewRecorder()
	mux.ServeHTTP(loginRecorder, login)
	if loginRecorder.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200: %s", loginRecorder.Code, loginRecorder.Body.String())
	}
	cookie := loginRecorder.Result().Cookies()[0]
	if cookie.Name != "mahasigma_session" || !cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteLaxMode || cookie.Secure {
		t.Fatal("unexpected development session cookie attributes")
	}
	var response map[string]any
	if err := json.Unmarshal(loginRecorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("login response is not JSON: %v", err)
	}
	if !strings.HasSuffix(response["created_at"].(string), "+07:00") || !strings.HasSuffix(response["updated_at"].(string), "+07:00") {
		t.Fatal("auth response timestamps did not use the GMT+7 offset")
	}
	if _, containsPassword := response["password_hash"]; containsPassword {
		t.Fatal("login response exposed password hash")
	}

	protected := httptest.NewRequest(http.MethodGet, "/v1/user/profile", nil)
	protected.AddCookie(cookie)
	protectedRecorder := httptest.NewRecorder()
	mux.ServeHTTP(protectedRecorder, protected)
	if protectedRecorder.Code != http.StatusForbidden {
		t.Fatalf("unverified protected-route status = %d, want 403", protectedRecorder.Code)
	}

	verify := httptest.NewRequest(http.MethodPost, "/v1/auth/verify-email", strings.NewReader(`{"token":"one-time-token"}`))
	verify.AddCookie(cookie)
	verifyRecorder := httptest.NewRecorder()
	mux.ServeHTTP(verifyRecorder, verify)
	if verifyRecorder.Code != http.StatusOK {
		t.Fatalf("verify status = %d, want 200: %s", verifyRecorder.Code, verifyRecorder.Body.String())
	}
	me := httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil)
	me.AddCookie(cookie)
	meRecorder := httptest.NewRecorder()
	mux.ServeHTTP(meRecorder, me)
	if meRecorder.Code != http.StatusOK {
		t.Fatalf("me after verification status = %d, want 200", meRecorder.Code)
	}
	var verifiedResponse map[string]any
	if err := json.Unmarshal(meRecorder.Body.Bytes(), &verifiedResponse); err != nil {
		t.Fatalf("verified me response is not JSON: %v", err)
	}
	if !strings.HasSuffix(verifiedResponse["email_verified_at"].(string), "+07:00") {
		t.Fatal("email_verified_at did not use the GMT+7 offset")
	}

	protected = httptest.NewRequest(http.MethodGet, "/v1/user/profile", nil)
	protected.AddCookie(cookie)
	protectedRecorder = httptest.NewRecorder()
	mux.ServeHTTP(protectedRecorder, protected)
	if protectedRecorder.Code != http.StatusOK {
		t.Fatalf("verified protected-route status = %d, want 200", protectedRecorder.Code)
	}
}

func TestAuthErrorAndEnumerationResponses(t *testing.T) {
	service := &authHandlerService{user: testHandlerUser(), registerErr: errors.New("secret mail provider failure"), emailRequestErr: usecase.ErrEmailDelivery, verifyErr: usecase.ErrInvalidToken}
	sessions := scs.New()
	authHandler := handler.NewAuthHandler(service, sessions, ratelimit.New())
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)

	register := httptest.NewRequest(http.MethodPost, "/v1/auth/register", strings.NewReader(`{"email":"person@example.com","password":"password-123","name":"Person"}`))
	registerRecorder := httptest.NewRecorder()
	mux.ServeHTTP(registerRecorder, register)
	if registerRecorder.Code != http.StatusInternalServerError || strings.Contains(registerRecorder.Body.String(), "secret mail provider failure") {
		t.Fatalf("register mail error response = %d %s, want generic 500", registerRecorder.Code, registerRecorder.Body.String())
	}

	for _, path := range []string{"/v1/auth/resend-verification", "/v1/auth/forgot-password"} {
		body := `{"email":"missing@example.com"}`
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusAccepted || !strings.Contains(recorder.Body.String(), `"sent":true`) {
			t.Errorf("%s response = %d %s, want 202 sent=true", path, recorder.Code, recorder.Body.String())
		}
	}

	verify := httptest.NewRequest(http.MethodPost, "/v1/auth/verify-email", strings.NewReader(`{"token":"bad-token"}`))
	verifyRecorder := httptest.NewRecorder()
	mux.ServeHTTP(verifyRecorder, verify)
	if verifyRecorder.Code != http.StatusBadRequest || !strings.Contains(verifyRecorder.Body.String(), `"code":"BAD_REQUEST"`) {
		t.Fatalf("invalid token response = %d %s, want 400 BAD_REQUEST", verifyRecorder.Code, verifyRecorder.Body.String())
	}
}

func TestRegisterInvalidEmailIsNotReportedAsMalformedJSON(t *testing.T) {
	service := &authHandlerService{user: testHandlerUser()}
	sessions := scs.New()
	authHandler := handler.NewAuthHandler(service, sessions, ratelimit.New())
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)

	request := httptest.NewRequest(http.MethodPost, "/v1/auth/register", strings.NewReader(`{"email":"person@example.com,","password":"synthetic-test-value","name":"Person"}`))
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid register email status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"field":"email"`) || !strings.Contains(recorder.Body.String(), `"message":"Format email tidak valid"`) {
		t.Fatalf("invalid register email response = %s, want email field validation", recorder.Body.String())
	}
	if service.registerCalls != 0 {
		t.Fatalf("register service calls = %d, want 0 for invalid email", service.registerCalls)
	}
}

func TestLogoutClearsCookieAndMeRequiresSession(t *testing.T) {
	sessions := scs.New()
	sessions.Cookie.Name = "mahasigma_session"
	authHandler := handler.NewAuthHandler(&authHandlerService{user: testHandlerUser()}, sessions, ratelimit.New())
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)

	me := httptest.NewRecorder()
	mux.ServeHTTP(me, httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil))
	if me.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous me status = %d, want 401", me.Code)
	}

	login := httptest.NewRecorder()
	mux.ServeHTTP(login, httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"email":"person@example.com","password":"password-123"}`)))
	cookie := login.Result().Cookies()[0]
	logout := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
	logout.AddCookie(cookie)
	logoutRecorder := httptest.NewRecorder()
	mux.ServeHTTP(logoutRecorder, logout)
	if logoutRecorder.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204", logoutRecorder.Code)
	}
	cleared := logoutRecorder.Result().Cookies()[0]
	if cleared.Name != "mahasigma_session" || cleared.MaxAge >= 0 {
		t.Fatalf("logout cookie was not cleared: %+v", cleared)
	}
	me = httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil)
	request.AddCookie(cookie)
	mux.ServeHTTP(me, request)
	if me.Code != http.StatusUnauthorized {
		t.Fatalf("me after logout status = %d, want 401", me.Code)
	}
}

func TestPasswordValidationBcryptLimitAndRequiredLoginPassword(t *testing.T) {
	service := &authHandlerService{user: testHandlerUser(), verifyErr: usecase.ErrInvalidToken}
	sessions := scs.New()
	authHandler := handler.NewAuthHandler(service, sessions, ratelimit.New())
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)

	registerWithLimit := map[string]any{"email": "person@example.com", "password": strings.Repeat("a", 72), "name": "Person"}
	registerBody, _ := json.Marshal(registerWithLimit)
	register := httptest.NewRequest(http.MethodPost, "/v1/auth/register", strings.NewReader(string(registerBody)))
	registerRecorder := httptest.NewRecorder()
	mux.ServeHTTP(registerRecorder, register)
	if registerRecorder.Code != http.StatusCreated {
		t.Fatalf("72-byte password register status = %d, want 201", registerRecorder.Code)
	}

	overlong := map[string]any{"email": "person2@example.com", "password": strings.Repeat("é", 37), "name": "Person"}
	overlongBody, _ := json.Marshal(overlong)
	register = httptest.NewRequest(http.MethodPost, "/v1/auth/register", strings.NewReader(string(overlongBody)))
	registerRecorder = httptest.NewRecorder()
	mux.ServeHTTP(registerRecorder, register)
	if registerRecorder.Code != http.StatusUnprocessableEntity || service.registerCalls != 1 {
		t.Fatalf("overlong Unicode register status=%d service calls=%d; want 422 without hashing", registerRecorder.Code, service.registerCalls)
	}

	resetWithLimit := map[string]any{"token": "reset-token", "password": strings.Repeat("a", 72)}
	resetBody, _ := json.Marshal(resetWithLimit)
	reset := httptest.NewRequest(http.MethodPost, "/v1/auth/reset-password", strings.NewReader(string(resetBody)))
	resetRecorder := httptest.NewRecorder()
	mux.ServeHTTP(resetRecorder, reset)
	if resetRecorder.Code != http.StatusBadRequest || service.resetCalls != 1 {
		t.Fatalf("72-byte password reset status=%d service calls=%d; want token check after validation", resetRecorder.Code, service.resetCalls)
	}

	overlong["token"] = "reset-token-2"
	overlongBody, _ = json.Marshal(overlong)
	reset = httptest.NewRequest(http.MethodPost, "/v1/auth/reset-password", strings.NewReader(string(overlongBody)))
	resetRecorder = httptest.NewRecorder()
	mux.ServeHTTP(resetRecorder, reset)
	if resetRecorder.Code != http.StatusUnprocessableEntity || service.resetCalls != 1 {
		t.Fatalf("overlong Unicode reset status=%d service calls=%d; want 422 without hashing", resetRecorder.Code, service.resetCalls)
	}

	for _, body := range []string{`{"email":"person@example.com"}`, `{"email":"person@example.com","password":""}`} {
		login := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(body))
		loginRecorder := httptest.NewRecorder()
		mux.ServeHTTP(loginRecorder, login)
		if loginRecorder.Code != http.StatusUnprocessableEntity {
			t.Errorf("missing/empty login password status = %d, want 422", loginRecorder.Code)
		}
	}
	if service.loginCalls != 0 {
		t.Fatalf("login service calls = %d, want 0 for missing/empty password", service.loginCalls)
	}
	malformed := httptest.NewRequest(http.MethodPost, "/v1/auth/register", strings.NewReader("{"))
	malformedRecorder := httptest.NewRecorder()
	mux.ServeHTTP(malformedRecorder, malformed)
	if malformedRecorder.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(malformedRecorder.Body.String(), `"code":"VALIDATION_ERROR"`) ||
		!strings.Contains(malformedRecorder.Body.String(), `"field":"body"`) ||
		!strings.Contains(malformedRecorder.Body.String(), `"message":"Request JSON tidak valid"`) {
		t.Fatalf("malformed JSON response status = %d, want 422 VALIDATION_ERROR", malformedRecorder.Code)
	}
}

func TestAuthRateLimitGroupsAndBoundaries(t *testing.T) {
	now := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.FixedZone("GMT+7", 7*60*60))
	service := &authHandlerService{user: testHandlerUser(), emailRequestErr: usecase.ErrEmailDelivery, verifyErr: usecase.ErrInvalidToken}
	sessions := scs.New()
	limiter := ratelimit.NewWithClock(func() time.Time { return now })
	authHandler := handler.NewAuthHandler(service, sessions, limiter)
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)

	loginBody := `{"email":"person@example.com","password":"valid-password"}`
	for attempt := 0; attempt < 5; attempt++ {
		email := `"person@example.com"`
		if attempt%2 == 1 {
			email = `" PERSON@EXAMPLE.COM "`
		}
		body := `{"email":` + email + `,"password":"valid-password"}`
		recorder := serveRateRequest(mux, http.MethodPost, "/v1/auth/login", body, "192.0.2.40:"+strconv.Itoa(1000+attempt), "198.51.100."+strconv.Itoa(attempt+1))
		if recorder.Code != http.StatusOK {
			t.Fatalf("login attempt %d status = %d, want 200", attempt+1, recorder.Code)
		}
	}
	blockedLogin := serveRateRequest(mux, http.MethodPost, "/v1/auth/login", loginBody, "192.0.2.40:2000", "203.0.113.80")
	assertTooManyRequests(t, blockedLogin)
	otherIPLogin := serveRateRequest(mux, http.MethodPost, "/v1/auth/login", loginBody, "192.0.2.41:2000", "203.0.113.80")
	if otherIPLogin.Code != http.StatusOK {
		t.Fatalf("login from another RemoteAddr status = %d, want 200", otherIPLogin.Code)
	}

	emailActions := []struct {
		path string
		body string
	}{
		{"/v1/auth/register", `{"email":"person@example.com","password":"valid-password","name":"Person"}`},
		{"/v1/auth/resend-verification", `{"email":"person@example.com"}`},
		{"/v1/auth/forgot-password", `{"email":"missing@example.com"}`},
	}
	for index, action := range emailActions {
		recorder := serveRateRequest(mux, http.MethodPost, action.path, action.body, "192.0.2.50:"+strconv.Itoa(1000+index), "203.0.113."+strconv.Itoa(index+1))
		wantStatus := http.StatusAccepted
		if index == 0 {
			wantStatus = http.StatusCreated
		}
		if recorder.Code != wantStatus {
			t.Fatalf("email action %d status = %d, want %d", index+1, recorder.Code, wantStatus)
		}
	}
	blockedEmailAction := serveRateRequest(mux, http.MethodPost, "/v1/auth/forgot-password", `{"email":"person@example.com"}`, "192.0.2.50:9000", "198.51.100.1")
	assertTooManyRequests(t, blockedEmailAction)
	blockedUnknownEmail := serveRateRequest(mux, http.MethodPost, "/v1/auth/resend-verification", `{"email":"unknown@example.com"}`, "192.0.2.50:9002", "198.51.100.2")
	assertTooManyRequests(t, blockedUnknownEmail)
	if blockedEmailAction.Body.String() != blockedUnknownEmail.Body.String() {
		t.Fatal("rate limit response differs for known and unknown email")
	}
	now = now.Add(ratelimit.Window)
	resetEmailWindow := serveRateRequest(mux, http.MethodPost, "/v1/auth/forgot-password", `{"email":"person@example.com"}`, "192.0.2.50:9001", "198.51.100.2")
	if resetEmailWindow.Code != http.StatusAccepted {
		t.Fatalf("email action at window expiry status = %d, want 202", resetEmailWindow.Code)
	}

	for attempt := 0; attempt < 10; attempt++ {
		recorder := serveRateRequest(mux, http.MethodPost, "/v1/auth/verify-email", `{"token":"bad"}`, "192.0.2.60:"+strconv.Itoa(1000+attempt), "198.51.100.8")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("token attempt %d status = %d, want 400", attempt+1, recorder.Code)
		}
	}
	blockedTokenAction := serveRateRequest(mux, http.MethodPost, "/v1/auth/reset-password", `{"token":"bad","password":"valid-password"}`, "192.0.2.60:9000", "203.0.113.10")
	assertTooManyRequests(t, blockedTokenAction)
	now = now.Add(ratelimit.Window)
	resetTokenWindow := serveRateRequest(mux, http.MethodPost, "/v1/auth/reset-password", `{"token":"bad","password":"valid-password"}`, "192.0.2.60:9001", "203.0.113.11")
	if resetTokenWindow.Code != http.StatusBadRequest {
		t.Fatalf("token attempt at window expiry status = %d, want 400", resetTokenWindow.Code)
	}
}

func TestMeAndLogoutAreNotRateLimited(t *testing.T) {
	service := &authHandlerService{user: testHandlerUser()}
	sessions := scs.New()
	limiter := ratelimit.New()
	authHandler := handler.NewAuthHandler(service, sessions, limiter)
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)
	for attempt := 0; attempt < 7; attempt++ {
		me := httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil)
		me.RemoteAddr = "192.0.2.70:1234"
		meRecorder := httptest.NewRecorder()
		mux.ServeHTTP(meRecorder, me)
		if meRecorder.Code != http.StatusUnauthorized {
			t.Fatalf("me attempt status = %d, want 401", meRecorder.Code)
		}
		logout := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
		logout.RemoteAddr = "192.0.2.70:1234"
		logoutRecorder := httptest.NewRecorder()
		mux.ServeHTTP(logoutRecorder, logout)
		if logoutRecorder.Code != http.StatusNoContent {
			t.Fatalf("logout attempt status = %d, want 204", logoutRecorder.Code)
		}
	}
}

func TestGeneratedAuthRoutesKeepUnimplementedPaths404(t *testing.T) {
	sessions := scs.New()
	authHandler := handler.NewAuthHandler(&authHandlerService{user: testHandlerUser()}, sessions, ratelimit.New())
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = handler.WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})

	for _, path := range []string{"/v1/auth/not-implemented", "/v1/user/profile", "/v1/admin/dashboard"} {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		if recorder.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", path, recorder.Code)
		}
	}
}

func serveRateRequest(mux http.Handler, method, path, body, remoteAddr, forwardedFor string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.RemoteAddr = remoteAddr
	request.Header.Set("X-Forwarded-For", forwardedFor)
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

func assertTooManyRequests(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limited response status = %d, want 429", recorder.Code)
	}
	var response handler.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal("429 response is not a JSON error envelope")
	}
	if response.Error.Code != "TOO_MANY_REQUESTS" {
		t.Fatalf("429 code = %q, want TOO_MANY_REQUESTS", response.Error.Code)
	}
}

type authHandlerService struct {
	user                entity.User
	registerErr         error
	emailRequestErr     error
	verifyErr           error
	registerCalls       int
	loginCalls          int
	resetCalls          int
	googleConfigured    bool
	googleAuthURL       string
	googleAuthErr       error
	googleAuthState     string
	googleAuthChallenge string
	googleLoginUser     entity.User
	googleLoginErr      error
	googleLoginCalls    int
	googleLoginCode     string
	googleLoginVerifier string
	publicBaseURL       string
}

func (s *authHandlerService) GoogleOAuthConfigured() bool {
	return s.googleConfigured
}

func (s *authHandlerService) GoogleAuthURL(state, codeChallenge string) (string, error) {
	s.googleAuthState = state
	s.googleAuthChallenge = codeChallenge
	if s.googleAuthErr != nil {
		return "", s.googleAuthErr
	}
	if s.googleAuthURL == "" {
		return "", nil
	}
	return s.googleAuthURL + "&code_challenge=" + codeChallenge + "&code_challenge_method=S256", nil
}

func (s *authHandlerService) LoginWithGoogle(_ context.Context, code, codeVerifier string) (entity.User, error) {
	s.googleLoginCalls++
	s.googleLoginCode = code
	s.googleLoginVerifier = codeVerifier
	if s.googleLoginErr != nil {
		return entity.User{}, s.googleLoginErr
	}
	if s.googleLoginUser.ID != 0 {
		return s.googleLoginUser, nil
	}
	return s.user, nil
}

func (s *authHandlerService) PublicBaseURL() string {
	if s.publicBaseURL == "" {
		return "http://localhost:5173"
	}
	return s.publicBaseURL
}

func (s *authHandlerService) Register(context.Context, string, string, string) (entity.User, error) {
	s.registerCalls++
	return s.user, s.registerErr
}

func (s *authHandlerService) Login(context.Context, string, string) (entity.User, error) {
	s.loginCalls++
	return s.user, nil
}

func (s *authHandlerService) UserByID(context.Context, int64) (entity.User, error) {
	return s.user, nil
}

func (s *authHandlerService) VerifyEmail(context.Context, string) (entity.User, error) {
	if s.verifyErr != nil {
		return entity.User{}, s.verifyErr
	}
	s.user.EmailVerifiedAt = timePointer(time.Now().UTC())
	return s.user, nil
}

func (s *authHandlerService) ResendVerification(context.Context, string) error {
	return s.emailRequestErr
}

func (s *authHandlerService) ForgotPassword(context.Context, string) error {
	return s.emailRequestErr
}

func (s *authHandlerService) ResetPassword(context.Context, string, string) error {
	s.resetCalls++
	return s.verifyErr
}

func testHandlerUser() entity.User {
	return entity.User{
		ID:        7,
		Email:     "person@example.com",
		Name:      "Person",
		Role:      "user",
		IsActive:  true,
		CreatedAt: time.Date(2026, time.December, 18, 0, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, time.December, 18, 0, 0, 0, 0, time.UTC),
	}
}

func timePointer(value time.Time) *time.Time { return &value }
