package handler_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/middleware"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/session"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

func TestAuthLifecyclePostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_AUTH_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_AUTH_INTEGRATION=1 to use the configured local PostgreSQL database")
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

	var databaseTimezone string
	if err := pool.QueryRow(context.Background(), "SELECT current_setting('TimeZone')").Scan(&databaseTimezone); err != nil {
		t.Fatal("read PostgreSQL connection timezone")
	}
	if databaseTimezone != "Etc/GMT-7" {
		t.Fatalf("PostgreSQL connection timezone = %q, want fixed GMT+7", databaseTimezone)
	}

	var randomPart [12]byte
	if _, err := rand.Read(randomPart[:]); err != nil {
		t.Fatal("create unique integration email")
	}
	email := "auth-integration-" + hex.EncodeToString(randomPart[:]) + "@example.test"
	_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE email = $1", email)
	defer func() { _, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE email = $1", email) }()

	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, false)
	if err != nil {
		t.Fatal("configure PostgreSQL sessions")
	}
	defer stopSessions()
	var sessionCookie *http.Cookie
	defer func() {
		if sessionCookie == nil {
			return
		}
		ctx, err := sessions.Load(context.Background(), sessionCookie.Value)
		if err == nil {
			_ = sessions.Destroy(ctx)
		}
	}()

	fakeMailer := &integrationMailer{}
	service := usecase.NewAuth(repository.NewAuth(pool), fakeMailer, "https://mahasigma.cloud")
	authHandler := handler.NewAuthHandler(service, sessions, ratelimit.New())
	mux := http.NewServeMux()
	authHandler.RegisterRoutes(mux)
	mux.Handle("GET /v1/user/integration", sessions.LoadAndSave(middleware.RequireAuth(sessions, service, middleware.RequireVerified(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})))))

	register := authRequest(t, mux, http.MethodPost, "/v1/auth/register", `{"email":"`+email+`","password":"integration-old-pass","name":"Integration User"}`, nil)
	if register.Code != http.StatusCreated {
		t.Fatalf("register response status = %d", register.Code)
	}
	var registered entity.User
	var registeredDTO map[string]any
	if err := json.Unmarshal(register.Body.Bytes(), &registeredDTO); err != nil {
		t.Fatal("decode registration response")
	}
	if _, hasSecret := registeredDTO["password_hash"]; hasSecret {
		t.Fatal("registration response exposed password hash")
	}
	if err := pool.QueryRow(context.Background(), "SELECT id, email, name, role::text, is_active, email_verified_at, created_at, updated_at FROM users WHERE email = $1", email).Scan(
		&registered.ID, &registered.Email, &registered.Name, &registered.Role, &registered.IsActive, &registered.EmailVerifiedAt, &registered.CreatedAt, &registered.UpdatedAt,
	); err != nil {
		t.Fatal("load registered user")
	}
	if registered.EmailVerifiedAt != nil || registered.Role != "user" {
		t.Fatal("registered user had unexpected verification or role state")
	}
	if _, offset := registered.CreatedAt.Zone(); offset != timezone.OffsetSeconds {
		t.Fatalf("PostgreSQL timestamp offset = %d, want GMT+7", offset)
	}
	var rawTokenHash string
	if err := pool.QueryRow(context.Background(), "SELECT token_hash FROM auth_tokens WHERE user_id = $1 AND type = 'email_verification' AND used_at IS NULL", registered.ID).Scan(&rawTokenHash); err != nil {
		t.Fatal("load stored verification token hash")
	}
	verificationToken := integrationToken(t, fakeMailer.messages[0])
	if rawTokenHash == verificationToken || len(rawTokenHash) != 64 {
		t.Fatal("verification token was not stored as a SHA-256 hash")
	}

	login := authRequest(t, mux, http.MethodPost, "/v1/auth/login", `{"email":"`+email+`","password":"integration-old-pass"}`, nil)
	if login.Code != http.StatusOK {
		t.Fatalf("unverified login status = %d", login.Code)
	}
	sessionCookie = login.Result().Cookies()[0]
	me := authRequest(t, mux, http.MethodGet, "/v1/auth/me", "", sessionCookie)
	if me.Code != http.StatusOK {
		t.Fatalf("unverified me status = %d", me.Code)
	}
	limited := authRequest(t, mux, http.MethodGet, "/v1/user/integration", "", sessionCookie)
	if limited.Code != http.StatusForbidden {
		t.Fatalf("unverified protected route status = %d, want 403", limited.Code)
	}

	verify := authRequest(t, mux, http.MethodPost, "/v1/auth/verify-email", `{"token":"`+verificationToken+`"}`, sessionCookie)
	if verify.Code != http.StatusOK {
		t.Fatalf("verify status = %d", verify.Code)
	}
	verifyAgain := authRequest(t, mux, http.MethodPost, "/v1/auth/verify-email", `{"token":"`+verificationToken+`"}`, nil)
	if verifyAgain.Code != http.StatusBadRequest {
		t.Fatalf("reused verification token status = %d, want 400", verifyAgain.Code)
	}
	verifiedMe := authRequest(t, mux, http.MethodGet, "/v1/auth/me", "", sessionCookie)
	var verifiedResponse map[string]any
	if err := json.Unmarshal(verifiedMe.Body.Bytes(), &verifiedResponse); err != nil || !strings.HasSuffix(verifiedResponse["email_verified_at"].(string), "+07:00") {
		t.Fatal("verified auth timestamp did not use the GMT+7 offset")
	}
	allowed := authRequest(t, mux, http.MethodGet, "/v1/user/integration", "", sessionCookie)
	if allowed.Code != http.StatusNoContent {
		t.Fatalf("verified protected route status = %d, want 204", allowed.Code)
	}

	if err := pool.QueryRow(context.Background(), "SELECT email_verified_at FROM users WHERE id = $1", registered.ID).Scan(&registered.EmailVerifiedAt); err != nil || registered.EmailVerifiedAt == nil {
		t.Fatal("email verification was not committed")
	}
	if _, offset := registered.EmailVerifiedAt.Zone(); offset != timezone.OffsetSeconds {
		t.Fatalf("verified timestamp offset = %d, want GMT+7", offset)
	}

	if err := service.ForgotPassword(context.Background(), email); err != nil {
		t.Fatal("request password reset")
	}
	resetToken := integrationToken(t, fakeMailer.messages[len(fakeMailer.messages)-1])
	if err := pool.QueryRow(context.Background(), "SELECT token_hash FROM auth_tokens WHERE user_id = $1 AND type = 'password_reset' AND used_at IS NULL", registered.ID).Scan(&rawTokenHash); err != nil {
		t.Fatal("load password reset token hash")
	}
	if rawTokenHash == resetToken || len(rawTokenHash) != 64 {
		t.Fatal("password reset token was not stored as a SHA-256 hash")
	}
	reset := authRequest(t, mux, http.MethodPost, "/v1/auth/reset-password", `{"token":"`+resetToken+`","password":"integration-new-pass"}`, nil)
	if reset.Code != http.StatusOK {
		t.Fatalf("reset password status = %d", reset.Code)
	}
	oldLogin := authRequest(t, mux, http.MethodPost, "/v1/auth/login", `{"email":"`+email+`","password":"integration-old-pass"}`, nil)
	if oldLogin.Code != http.StatusUnauthorized {
		t.Fatalf("old password login status = %d, want 401", oldLogin.Code)
	}
	newLogin := authRequest(t, mux, http.MethodPost, "/v1/auth/login", `{"email":"`+email+`","password":"integration-new-pass"}`, nil)
	if newLogin.Code != http.StatusOK {
		t.Fatalf("new password login status = %d, want 200", newLogin.Code)
	}
	if cookies := newLogin.Result().Cookies(); len(cookies) > 0 {
		sessionCookie = cookies[0]
	}
	logout := authRequest(t, mux, http.MethodPost, "/v1/auth/logout", "", sessionCookie)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d, want 204", logout.Code)
	}
	sessionCookie = nil

	unknown := authRequest(t, mux, http.MethodPost, "/v1/auth/forgot-password", `{"email":"not-registered@example.test"}`, nil)
	if unknown.Code != http.StatusAccepted || !strings.Contains(unknown.Body.String(), `"sent":true`) {
		t.Fatalf("unknown email response = %d, want 202 sent=true", unknown.Code)
	}
}

func authRequest(t *testing.T, mux http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

type integrationMailer struct {
	messages []string
}

func (m *integrationMailer) Send(_ context.Context, _, _, text, _ string) error {
	m.messages = append(m.messages, text)
	return nil
}

func integrationToken(t *testing.T, message string) string {
	t.Helper()
	position := strings.LastIndex(message, "https://")
	if position < 0 {
		t.Fatal("fake mailer did not receive an email link")
	}
	link, err := url.Parse(strings.TrimSpace(message[position:]))
	if err != nil || link.Query().Get("token") == "" {
		t.Fatal("fake mailer received an invalid email link")
	}
	return link.Query().Get("token")
}
