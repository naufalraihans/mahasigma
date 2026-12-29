package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/config"
	"mahasigma/backend/internal/database"
	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/ratelimit"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/session"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdminUsersPostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_F24_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_F24_INTEGRATION=1 to use the configured local PostgreSQL database")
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

	baselineAdmins := countVerifiedAdmins(t, pool)
	suffix := uniqueSuffix(t)
	emails := []string{
		"f24-admin-a-" + suffix + "@example.test",
		"f24-admin-b-" + suffix + "@example.test",
		"f24-admin-c-" + suffix + "@example.test",
		"f24-target-" + suffix + "@example.test",
		"f24-needle-inactive-" + suffix + "@example.test",
		"f24-admin-d-" + suffix + "@example.test",
	}
	defer deleteUsers(t, pool, emails...)

	userHash, err := auth.HashPassword("f24-integration-password")
	if err != nil {
		t.Fatal("hash integration fixture password")
	}
	verifiedAt := timezone.Now()
	fixtures := []struct {
		email    string
		name     string
		role     string
		active   bool
		verified *time.Time
	}{
		{email: emails[0], name: "Admin A", role: "admin", active: true, verified: &verifiedAt},
		{email: emails[1], name: "Admin B", role: "admin", active: true, verified: &verifiedAt},
		{email: emails[2], name: "Admin C", role: "admin", active: true, verified: &verifiedAt},
		{email: emails[3], name: "Needle Match", role: "user", active: true, verified: &verifiedAt},
		{email: emails[4], name: "Inactive Match", role: "user", active: false, verified: nil},
	}
	ids := make(map[string]int64, len(fixtures))
	for _, fixture := range fixtures {
		var id int64
		err := pool.QueryRow(context.Background(), `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id`, fixture.email, userHash, fixture.name, fixture.role, fixture.active, fixture.verified).Scan(&id)
		if err != nil {
			t.Fatal("insert integration user")
		}
		ids[fixture.email] = id
	}
	sameCreatedAt := verifiedAt.Add(-time.Hour)
	if _, err := pool.Exec(context.Background(), "UPDATE users SET created_at = $1 WHERE id = ANY($2)", sameCreatedAt, []int64{ids[emails[3]], ids[emails[4]]}); err != nil {
		t.Fatal("set stable pagination fixture timestamps")
	}

	var tokenUserID int64
	if err := pool.QueryRow(context.Background(), "SELECT id FROM users WHERE email = $1", emails[3]).Scan(&tokenUserID); err != nil {
		t.Fatal("load integration target id")
	}
	tokenHash := hex.EncodeToString([]byte("f24-token-fixture-" + suffix))
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO auth_tokens (user_id, type, token_hash, expires_at)
		VALUES ($1, 'email_verification', $2, $3)`, tokenUserID, tokenHash, verifiedAt.Add(24*time.Hour)); err != nil {
		t.Fatal("insert auth token fixture")
	}

	sessions, stopSessions, err := session.NewManager(pool, cfg.SessionSecret, cfg.AppEnv == "production")
	if err != nil {
		t.Fatal("configure PostgreSQL sessions")
	}
	defer stopSessions()
	authHandler := handler.NewAuthHandler(usecase.NewAuth(repository.NewAuth(pool), &testMailer{}, cfg.PublicBaseURL), sessions, ratelimit.New())
	profileHandler := handler.NewProfileHandler(usecase.NewProfile(repository.NewAuth(pool)), sessions)
	adminUsersHandler := handler.NewAdminUsersHandler(usecase.NewAdminUsers(pool, repository.NewAdminUsers(pool)))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := newRouterWithProfile(logger, pool, cfg.AllowedOrigins, authHandler, profileHandler, sessions, adminUsersHandler)

	adminLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+emails[0]+`","password":"f24-integration-password"}`, nil)
	adminCookie := loginCookie(t, adminLogin)
	targetLogin := apiRequest(t, router, http.MethodPost, "/v1/auth/login", `{"email":"`+emails[3]+`","password":"f24-integration-password"}`, nil)
	targetCookie := loginCookie(t, targetLogin)
	var cookies []*http.Cookie
	cookies = append(cookies, adminCookie, targetCookie)
	defer func() {
		for _, cookie := range cookies {
			ctx, err := sessions.Load(context.Background(), cookie.Value)
			if err == nil {
				_ = sessions.Destroy(ctx)
			}
		}
	}()

	profileBefore := apiRequest(t, router, http.MethodGet, "/v1/user/profile", "", targetCookie)
	if profileBefore.Code != http.StatusOK {
		t.Fatalf("verified user profile before PATCH status = %d, want 200", profileBefore.Code)
	}

	defaultPage := apiRequest(t, router, http.MethodGet, "/v1/admin/users?q=NEEDLE", "", adminCookie)
	var defaultPageBody api.UserSummaryPage
	if defaultPage.Code != http.StatusOK || json.Unmarshal(defaultPage.Body.Bytes(), &defaultPageBody) != nil {
		t.Fatalf("default user list status = %d, want 200", defaultPage.Code)
	}
	if defaultPageBody.Meta.Page != 1 || defaultPageBody.Meta.PerPage != 20 || defaultPageBody.Meta.Total != 2 || defaultPageBody.Meta.TotalPages != 1 || len(defaultPageBody.Data) != 2 {
		t.Fatalf("default user list metadata or count incorrect: %#v", defaultPageBody.Meta)
	}
	if strings.Contains(defaultPage.Body.String(), "password_hash") || strings.Contains(defaultPage.Body.String(), `"password"`) {
		t.Fatal("user list exposed password data")
	}
	if defaultPageBody.Data[0].Id != ids[emails[4]] || defaultPageBody.Data[1].Id != ids[emails[3]] {
		t.Fatal("user list order did not use created_at DESC, id DESC")
	}
	if defaultPageBody.Data[1].EmailVerifiedAt == nil {
		t.Fatal("verified user list item omitted email_verified_at")
	}
	if _, offset := defaultPageBody.Data[1].EmailVerifiedAt.Zone(); offset != timezone.OffsetSeconds {
		t.Fatalf("list timestamp offset = %d, want GMT+7", offset)
	}

	filtered := apiRequest(t, router, http.MethodGet, "/v1/admin/users?q=needle&role=user&is_active=false", "", adminCookie)
	var filteredBody api.UserSummaryPage
	if filtered.Code != http.StatusOK || json.Unmarshal(filtered.Body.Bytes(), &filteredBody) != nil || filteredBody.Meta.Total != 1 || len(filteredBody.Data) != 1 || filteredBody.Data[0].Id != ids[emails[4]] {
		t.Fatalf("AND filters did not return the inactive user (status %d)", filtered.Code)
	}
	activeFilter := apiRequest(t, router, http.MethodGet, "/v1/admin/users?q=needle&is_active=true", "", adminCookie)
	var activeFilterBody api.UserSummaryPage
	if activeFilter.Code != http.StatusOK || json.Unmarshal(activeFilter.Body.Bytes(), &activeFilterBody) != nil || activeFilterBody.Meta.Total != 1 || len(activeFilterBody.Data) != 1 || activeFilterBody.Data[0].Id != ids[emails[3]] {
		t.Fatalf("is_active=true filter did not return the active user (status %d)", activeFilter.Code)
	}

	pageOne := apiRequest(t, router, http.MethodGet, "/v1/admin/users?q=needle&per_page=1", "", adminCookie)
	pageTwo := apiRequest(t, router, http.MethodGet, "/v1/admin/users?q=needle&page=2&per_page=1", "", adminCookie)
	var pageOneBody, pageTwoBody api.UserSummaryPage
	if pageOne.Code != http.StatusOK || pageTwo.Code != http.StatusOK || json.Unmarshal(pageOne.Body.Bytes(), &pageOneBody) != nil || json.Unmarshal(pageTwo.Body.Bytes(), &pageTwoBody) != nil || len(pageOneBody.Data) != 1 || len(pageTwoBody.Data) != 1 || pageOneBody.Data[0].Id != ids[emails[4]] || pageTwoBody.Data[0].Id != ids[emails[3]] || pageOneBody.Meta.TotalPages != 2 {
		t.Fatal("user list page boundaries or ordering were incorrect")
	}
	outOfRange := apiRequest(t, router, http.MethodGet, "/v1/admin/users?q=needle&page=99&per_page=1", "", adminCookie)
	var outOfRangeBody api.UserSummaryPage
	if outOfRange.Code != http.StatusOK || json.Unmarshal(outOfRange.Body.Bytes(), &outOfRangeBody) != nil || len(outOfRangeBody.Data) != 0 || outOfRangeBody.Meta.Page != 99 || outOfRangeBody.Meta.Total != 2 || outOfRangeBody.Meta.TotalPages != 2 {
		t.Fatal("out-of-range user page did not return empty data and metadata")
	}

	for _, path := range []string{
		"/v1/admin/users?role=owner",
		"/v1/admin/users?is_active=unknown",
		"/v1/admin/users?page=0",
		"/v1/admin/users?per_page=101",
	} {
		response := apiRequest(t, router, http.MethodGet, path, "", adminCookie)
		if response.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid query %s status = %d, want 422", strings.SplitN(path, "?", 2)[1], response.Code)
		}
	}

	detailPath := "/v1/admin/users/" + strconv.FormatInt(ids[emails[3]], 10)
	detail := apiRequest(t, router, http.MethodGet, detailPath, "", adminCookie)
	if detail.Code != http.StatusOK || strings.Contains(detail.Body.String(), "password_hash") || strings.Contains(detail.Body.String(), `"password"`) {
		t.Fatal("user detail did not return a safe User response")
	}
	notFound := apiRequest(t, router, http.MethodGet, "/v1/admin/users/9223372036854775807", "", adminCookie)
	if notFound.Code != http.StatusNotFound || !strings.Contains(notFound.Body.String(), `"code":"NOT_FOUND"`) {
		t.Fatalf("missing user detail status = %d, want 404 NOT_FOUND", notFound.Code)
	}

	before := userSnapshot(t, pool, tokenUserID)
	patched := apiRequest(t, router, http.MethodPatch, detailPath, `{"role":"admin","is_active":false}`, adminCookie)
	if patched.Code != http.StatusOK || strings.Contains(patched.Body.String(), "password_hash") || strings.Contains(patched.Body.String(), `"password"`) {
		t.Fatalf("admin user PATCH status = %d, want 200 safe User", patched.Code)
	}
	after := userSnapshot(t, pool, tokenUserID)
	if after.Email != before.Email || after.Name != before.Name || after.PasswordHash != before.PasswordHash || after.TokenCount != before.TokenCount || after.Role != "admin" || after.IsActive {
		t.Fatal("admin user PATCH changed fields outside role/is_active or failed to apply false")
	}
	targetAfterDeactivate := apiRequest(t, router, http.MethodGet, "/v1/user/profile", "", targetCookie)
	if targetAfterDeactivate.Code != http.StatusUnauthorized {
		t.Fatalf("deactivated user's next request status = %d, want 401", targetAfterDeactivate.Code)
	}

	// The local database starts with no active verified admin, so this fixture can
	// exercise the exact last-admin conflict without touching unrelated accounts.
	if baselineAdmins == 0 {
		if response := apiRequest(t, router, http.MethodPatch, "/v1/admin/users/"+strconv.FormatInt(ids[emails[1]], 10), `{"role":"user"}`, adminCookie); response.Code != http.StatusOK {
			t.Fatalf("demoting one of three admins status = %d, want 200", response.Code)
		}
		if response := apiRequest(t, router, http.MethodPatch, "/v1/admin/users/"+strconv.FormatInt(ids[emails[2]], 10), `{"is_active":false}`, adminCookie); response.Code != http.StatusOK {
			t.Fatalf("deactivating an admin with another active admin status = %d, want 200", response.Code)
		}
		lastAdmin := apiRequest(t, router, http.MethodPatch, "/v1/admin/users/"+strconv.FormatInt(ids[emails[0]], 10), `{"role":"user"}`, adminCookie)
		if lastAdmin.Code != http.StatusConflict || !strings.Contains(lastAdmin.Body.String(), `"code":"CONFLICT"`) {
			t.Fatalf("last active verified admin PATCH status = %d, want 409 CONFLICT", lastAdmin.Code)
		}
	}

	newAdminEmail := emails[5]
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
		VALUES ($1, $2, 'Admin D', 'admin', TRUE, $3)`, newAdminEmail, userHash, verifiedAt); err != nil {
		t.Fatal("insert replacement verified admin")
	}
	roleUser := apiRequest(t, router, http.MethodPatch, "/v1/admin/users/"+strconv.FormatInt(ids[emails[0]], 10), `{"role":"user"}`, adminCookie)
	if roleUser.Code != http.StatusOK {
		t.Fatalf("admin role change status = %d, want 200", roleUser.Code)
	}
	staleAdmin := apiRequest(t, router, http.MethodGet, "/v1/admin/users", "", adminCookie)
	if staleAdmin.Code != http.StatusForbidden {
		t.Fatalf("demoted admin's next request status = %d, want 403", staleAdmin.Code)
	}
	adminAsUser := apiRequest(t, router, http.MethodGet, "/v1/user/profile", "", adminCookie)
	if adminAsUser.Code != http.StatusOK {
		t.Fatalf("demoted active admin's user profile status = %d, want 200", adminAsUser.Code)
	}
}

func TestAdminUserConcurrentLastAdminPostgres(t *testing.T) {
	if os.Getenv("MAHASIGMA_F24_INTEGRATION") != "1" {
		t.Skip("set MAHASIGMA_F24_INTEGRATION=1 to use the configured local PostgreSQL database")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal("load integration configuration")
	}
	pool, err := database.NewPool(context.Background(), cfg.PoolConfig)
	if err != nil {
		t.Fatal("connect to configured local PostgreSQL database")
	}
	defer pool.Close()

	baselineAdmins := countVerifiedAdmins(t, pool)
	suffix := uniqueSuffix(t)
	emails := []string{"f24-concurrent-a-" + suffix + "@example.test", "f24-concurrent-b-" + suffix + "@example.test"}
	defer deleteUsers(t, pool, emails...)
	passwordHash, err := auth.HashPassword("f24-concurrency-fixture-password")
	if err != nil {
		t.Fatal("hash concurrency fixture password")
	}
	verifiedAt := timezone.Now()
	ids := make([]int64, 2)
	for index, email := range emails {
		if err := pool.QueryRow(context.Background(), `
			INSERT INTO users (email, password_hash, name, role, is_active, email_verified_at)
			VALUES ($1, $2, $3, 'admin', TRUE, $4) RETURNING id`, email, passwordHash, "Concurrent Admin", verifiedAt).Scan(&ids[index]); err != nil {
			t.Fatal("insert concurrent admin fixture")
		}
	}

	service := usecase.NewAdminUsers(pool, repository.NewAdminUsers(pool))
	var wait sync.WaitGroup
	results := make(chan error, len(ids))
	for _, id := range ids {
		wait.Add(1)
		go func(id int64) {
			defer wait.Done()
			role := "user"
			_, err := service.Update(context.Background(), id, &role, nil)
			results <- err
		}(id)
	}
	wait.Wait()
	close(results)
	conflicts, successes := 0, 0
	for err := range results {
		switch {
		case errors.Is(err, usecase.ErrLastVerifiedAdmin):
			conflicts++
		case err == nil:
			successes++
		default:
			t.Fatal("concurrent admin update failed unexpectedly")
		}
	}
	finalAdmins := countVerifiedAdmins(t, pool)
	if baselineAdmins == 0 {
		if conflicts != 1 || successes != 1 || finalAdmins != 1 {
			t.Fatalf("concurrent last-admin changes: conflicts=%d successes=%d final active admins=%d", conflicts, successes, finalAdmins)
		}
	} else if finalAdmins < baselineAdmins {
		t.Fatalf("concurrent changes reduced existing verified admins: before=%d after=%d", baselineAdmins, finalAdmins)
	}
}

func apiRequest(t *testing.T, mux http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

func loginCookie(t *testing.T, response *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	if response.Code != http.StatusOK {
		t.Fatalf("fixture login status = %d, want 200", response.Code)
	}
	cookies := response.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("fixture login did not set a session cookie")
	}
	return cookies[0]
}

type userState struct {
	Email        string
	Name         string
	Role         string
	IsActive     bool
	PasswordHash string
	TokenCount   int
}

func userSnapshot(t *testing.T, pool *pgxpool.Pool, userID int64) userState {
	t.Helper()
	var state userState
	err := pool.QueryRow(context.Background(), `
		SELECT email, name, role::text, is_active, password_hash,
		       (SELECT count(*) FROM auth_tokens WHERE user_id = users.id)
		FROM users WHERE id = $1`, userID).Scan(&state.Email, &state.Name, &state.Role, &state.IsActive, &state.PasswordHash, &state.TokenCount)
	if err != nil {
		t.Fatal("load integration user state")
	}
	return state
}

func countVerifiedAdmins(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE role = 'admin' AND is_active = TRUE AND email_verified_at IS NOT NULL").Scan(&count); err != nil {
		t.Fatal("count active verified admins")
	}
	return count
}

func uniqueSuffix(t *testing.T) string {
	t.Helper()
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal("create unique integration identities")
	}
	return hex.EncodeToString(random[:])
}

func deleteUsers(t *testing.T, pool *pgxpool.Pool, emails ...string) {
	t.Helper()
	if len(emails) == 0 {
		return
	}
	query := "DELETE FROM users WHERE email IN ("
	args := make([]any, len(emails))
	for index, email := range emails {
		if index > 0 {
			query += ","
		}
		query += "$" + strconv.Itoa(index+1)
		args[index] = email
	}
	query += ")"
	if _, err := pool.Exec(context.Background(), query, args...); err != nil {
		t.Error("clean integration user fixtures")
	}
}

type testMailer struct{}

func (*testMailer) Send(context.Context, string, string, string, string) error { return nil }
