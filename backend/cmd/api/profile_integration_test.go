package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/session"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

func TestProfileGuardsAndSeedAdminPostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_F23_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_F23_INTEGRATION=1 to use the configured local PostgreSQL database")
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

	var unique [12]byte
	if _, err := rand.Read(unique[:]); err != nil {
		t.Fatal("create unique integration identities")
	}
	suffix := hex.EncodeToString(unique[:])
	userEmail := "f23-user-" + suffix + "@example.test"
	staleEmail := "f23-stale-" + suffix + "@example.test"
	seedEmail := "f23-seed-" + suffix + "@example.test"
	defer func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM users WHERE email IN ($1, $2, $3)", userEmail, staleEmail, seedEmail)
	}()

	seedService := usecase.NewSeedAdmin(repository.NewAdminSeed(pool))
	if _, err := seedService.Seed(context.Background(), strings.ToUpper(seedEmail), "test-seed-admin-password-2026"); err != nil {
		t.Fatal("seed admin account")
	}
	if _, err := pool.Exec(context.Background(), "UPDATE users SET role = 'user', is_active = FALSE, email_verified_at = NULL, name = 'Existing Admin Name' WHERE email = $1", seedEmail); err != nil {
		t.Fatal("degrade seed account before idempotence check")
	}
	seededAdmin, err := seedService.Seed(context.Background(), seedEmail, "test-seed-admin-password-updated")
	if err != nil {
		t.Fatal("repeat admin seed")
	}
	var seedCount int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE email = $1", seedEmail).Scan(&seedCount); err != nil || seedCount != 1 {
		t.Fatal("seed admin was not idempotent")
	}
	if seededAdmin.Role != "admin" || !seededAdmin.IsActive || seededAdmin.EmailVerifiedAt == nil || seededAdmin.Name != "Existing Admin Name" || auth.CheckPassword("test-seed-admin-password-2026", seededAdmin.PasswordHash) || !auth.CheckPassword("test-seed-admin-password-updated", seededAdmin.PasswordHash) {
		t.Fatal("seed admin did not set the expected role, active, verified, and password state")
	}

	userHash, err := auth.HashPassword("test-user-password-2026")
	if err != nil {
		t.Fatal("hash user fixture password")
	}
	staleHash, err := auth.HashPassword("test-stale-password-2026")
	if err != nil {
		t.Fatal("hash stale-session fixture password")
	}
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
		VALUES ($1, $2, 'Integration User', 'user', TRUE, NULL),
		       ($3, $4, 'Stale User', 'user', TRUE, now())`, userEmail, userHash, staleEmail, staleHash); err != nil {
		t.Fatal("insert integration users")
	}

	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, cfg.AppEnv == "production")
	if err != nil {
		t.Fatal("configure PostgreSQL sessions")
	}
	defer stopSessions()
	mailer := &testMailer{}
	authService := usecase.NewAuth(repository.NewAuth(pool), mailer, cfg.PublicBaseURL)
	authHandler := handler.NewAuthHandler(authService, sessions, ratelimit.New())
	profileHandler := handler.NewProfileHandler(usecase.NewProfile(repository.NewAuth(pool)), sessions)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	adminUsersHandler := handler.NewAdminUsersHandler(usecase.NewAdminUsers(pool, repository.NewAdminUsers(pool)))
	router := newRouterWithProfile(logger, pool, cfg.AllowedOrigins, authHandler, profileHandler, sessions, adminUsersHandler)

	var cookies []*http.Cookie
	defer func() {
		for _, cookie := range cookies {
			ctx, err := sessions.Load(context.Background(), cookie.Value)
			if err == nil {
				_ = sessions.Destroy(ctx)
			}
		}
	}()

	for _, path := range []string{"/v1/user", "/v1/user/profile", "/v1/user/not-implemented", "/v1/admin", "/v1/admin/not-implemented"} {
		response := apiRequest(t, router, http.MethodGet, path, "", nil)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous protected request %s status = %d, want 401", path, response.Code)
		}
	}

	unverifiedLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+userEmail+`","password":"test-user-password-2026"}`, nil)
	unverifiedCookie := loginCookie(t, unverifiedLogin)
	cookies = append(cookies, unverifiedCookie)
	for _, path := range []string{"/v1/user", "/v1/user/profile", "/v1/user/not-implemented", "/v1/admin", "/v1/admin/not-implemented"} {
		response := apiRequest(t, router, http.MethodGet, path, "", unverifiedCookie)
		if response.Code != http.StatusForbidden {
			t.Fatalf("unverified protected request %s status = %d, want 403", path, response.Code)
		}
	}
	for _, request := range []struct {
		method string
		path   string
		body   string
		want   int
	}{
		{method: http.MethodGet, path: "/v1/auth/me", want: http.StatusOK},
		{method: http.MethodPost, path: "/v1/auth/resend-verification", body: `{"email":"` + userEmail + `"}`, want: http.StatusAccepted},
		{method: http.MethodPost, path: "/v1/auth/logout", want: http.StatusNoContent},
	} {
		response := apiRequest(t, router, request.method, request.path, request.body, unverifiedCookie)
		if response.Code != request.want {
			t.Fatalf("unverified allowed request %s status = %d, want %d", request.path, response.Code, request.want)
		}
	}

	if _, err := pool.Exec(context.Background(), "UPDATE users SET email_verified_at = now() WHERE email = $1", userEmail); err != nil {
		t.Fatal("verify integration user")
	}
	verifiedLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+userEmail+`","password":"test-user-password-2026"}`, nil)
	verifiedCookie := loginCookie(t, verifiedLogin)
	cookies = append(cookies, verifiedCookie)
	profile := apiRequest(t, router, http.MethodGet, "/v1/user/profile", "", verifiedCookie)
	if profile.Code != http.StatusOK {
		t.Fatalf("verified profile status = %d, want 200", profile.Code)
	}
	var profileBody map[string]any
	if err := json.Unmarshal(profile.Body.Bytes(), &profileBody); err != nil {
		t.Fatal("decode profile response")
	}
	_, hasPasswordHash := profileBody["password_hash"]
	_, hasPassword := profileBody["password"]
	if hasPasswordHash || hasPassword || !strings.HasSuffix(profileBody["created_at"].(string), "+07:00") {
		t.Fatal("profile response exposed a password field or used a non-GMT+7 timestamp")
	}
	if _, err := pool.Exec(context.Background(), "UPDATE users SET email_verified_at = NULL WHERE email = $1", userEmail); err != nil {
		t.Fatal("make verified session stale")
	}
	staleVerification := apiRequest(t, router, http.MethodGet, "/v1/user/profile", "", verifiedCookie)
	if staleVerification.Code != http.StatusForbidden {
		t.Fatalf("stale verification state status = %d, want 403", staleVerification.Code)
	}
	if _, err := pool.Exec(context.Background(), "UPDATE users SET email_verified_at = now() WHERE email = $1", userEmail); err != nil {
		t.Fatal("restore integration user verification")
	}
	unknownUser := apiRequest(t, router, http.MethodGet, "/v1/user/not-implemented", "", verifiedCookie)
	if unknownUser.Code != http.StatusNotFound {
		t.Fatalf("verified unknown user route status = %d, want 404", unknownUser.Code)
	}
	userRoot := apiRequest(t, router, http.MethodGet, "/v1/user", "", verifiedCookie)
	if userRoot.Code != http.StatusNotFound {
		t.Fatalf("verified user root status = %d, want 404", userRoot.Code)
	}
	userAdmin := apiRequest(t, router, http.MethodGet, "/v1/admin/not-implemented", "", verifiedCookie)
	if userAdmin.Code != http.StatusForbidden {
		t.Fatalf("verified user admin route status = %d, want 403", userAdmin.Code)
	}
	emptyUpdate := apiRequest(t, router, http.MethodPatch, "/v1/user/profile", `{}`, verifiedCookie)
	if emptyUpdate.Code != http.StatusOK {
		t.Fatalf("empty profile patch status = %d, want 200", emptyUpdate.Code)
	}

	update := apiRequest(t, router, http.MethodPatch, "/v1/user/profile", `{"name":"Updated Integration User","role":"admin"}`, verifiedCookie)
	if update.Code != http.StatusOK {
		t.Fatalf("update profile status = %d, want 200", update.Code)
	}
	var storedRole string
	var storedName string
	if err := pool.QueryRow(context.Background(), "SELECT name, role::text FROM users WHERE email = $1", userEmail).Scan(&storedName, &storedRole); err != nil || storedName != "Updated Integration User" || storedRole != "user" {
		t.Fatal("profile update changed data outside the user's name")
	}

	wrongPassword := apiRequest(t, router, http.MethodPost, "/v1/user/profile/password", `{"current_password":"wrong-password","new_password":"test-user-password-next"}`, verifiedCookie)
	if wrongPassword.Code != http.StatusBadRequest {
		t.Fatalf("wrong current password status = %d, want 400", wrongPassword.Code)
	}
	missingCurrentPassword := apiRequest(t, router, http.MethodPost, "/v1/user/profile/password", `{"new_password":"test-user-password-next"}`, verifiedCookie)
	if missingCurrentPassword.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing current password status = %d, want 422", missingCurrentPassword.Code)
	}
	shortPassword := apiRequest(t, router, http.MethodPost, "/v1/user/profile/password", `{"current_password":"test-user-password-2026","new_password":"short"}`, verifiedCookie)
	if shortPassword.Code != http.StatusUnprocessableEntity {
		t.Fatalf("short new password status = %d, want 422", shortPassword.Code)
	}
	longPassword := strings.Repeat("x", 73)
	invalidLong := apiRequest(t, router, http.MethodPost, "/v1/user/profile/password", `{"current_password":"test-user-password-2026","new_password":"`+longPassword+`"}`, verifiedCookie)
	if invalidLong.Code != http.StatusUnprocessableEntity {
		t.Fatalf("overlong new password status = %d, want 422", invalidLong.Code)
	}
	secondLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+userEmail+`","password":"test-user-password-2026"}`, nil)
	secondCookie := loginCookie(t, secondLogin)
	cookies = append(cookies, secondCookie)
	changed := apiRequest(t, router, http.MethodPost, "/v1/user/profile/password", `{"current_password":"test-user-password-2026","new_password":"test-user-password-next"}`, verifiedCookie)
	if changed.Code != http.StatusNoContent {
		t.Fatalf("change password status = %d, want 204", changed.Code)
	}
	if clearCookies := changed.Result().Cookies(); len(clearCookies) == 0 || clearCookies[0].MaxAge >= 0 {
		t.Fatal("password change did not clear the current session cookie")
	}
	oldSession := apiRequest(t, router, http.MethodGet, "/v1/user/profile", "", verifiedCookie)
	if oldSession.Code != http.StatusUnauthorized {
		t.Fatalf("old session status after password change = %d, want 401", oldSession.Code)
	}
	otherSession := apiRequest(t, router, http.MethodGet, "/v1/user/profile", "", secondCookie)
	if otherSession.Code != http.StatusOK {
		t.Fatalf("unrelated session status after password change = %d, want 200", otherSession.Code)
	}
	oldPasswordLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+userEmail+`","password":"test-user-password-2026"}`, nil)
	if oldPasswordLogin.Code != http.StatusUnauthorized {
		t.Fatalf("old password login status = %d, want 401", oldPasswordLogin.Code)
	}

	staleLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+staleEmail+`","password":"test-stale-password-2026"}`, nil)
	staleCookie := loginCookie(t, staleLogin)
	cookies = append(cookies, staleCookie)
	if _, err := pool.Exec(context.Background(), "UPDATE users SET is_active = FALSE WHERE email = $1", staleEmail); err != nil {
		t.Fatal("deactivate logged-in user")
	}
	staleResponse := apiRequest(t, router, http.MethodGet, "/v1/user/profile", "", staleCookie)
	if staleResponse.Code != http.StatusUnauthorized {
		t.Fatalf("deactivated user's session status = %d, want 401", staleResponse.Code)
	}

	adminLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+seedEmail+`","password":"test-seed-admin-password-updated"}`, nil)
	adminCookie := loginCookie(t, adminLogin)
	cookies = append(cookies, adminCookie)
	adminProfile := apiRequest(t, router, http.MethodGet, "/v1/user/profile", "", adminCookie)
	if adminProfile.Code != http.StatusOK {
		t.Fatalf("admin profile status = %d, want 200", adminProfile.Code)
	}
	if _, err := pool.Exec(context.Background(), "UPDATE users SET role = 'user' WHERE email = $1", seedEmail); err != nil {
		t.Fatal("make admin session role stale")
	}
	downgradedAdmin := apiRequest(t, router, http.MethodGet, "/v1/admin/not-implemented", "", adminCookie)
	if downgradedAdmin.Code != http.StatusForbidden {
		t.Fatalf("stale admin role status = %d, want 403", downgradedAdmin.Code)
	}
	if _, err := pool.Exec(context.Background(), "UPDATE users SET role = 'admin' WHERE email = $1", seedEmail); err != nil {
		t.Fatal("restore admin role")
	}
	adminUnknown := apiRequest(t, router, http.MethodGet, "/v1/admin/not-implemented", "", adminCookie)
	if adminUnknown.Code != http.StatusNotFound {
		t.Fatalf("admin unknown route status = %d, want 404", adminUnknown.Code)
	}
	adminRoot := apiRequest(t, router, http.MethodGet, "/v1/admin", "", adminCookie)
	if adminRoot.Code != http.StatusNotFound {
		t.Fatalf("admin root status = %d, want 404", adminRoot.Code)
	}
}
