package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/requestctx"

	"github.com/alexedwards/scs/v2"
)

func TestRequireAuthLoadsFreshUserFromDatabase(t *testing.T) {
	sessions := scs.New()
	users := &resolverStub{user: entity.User{
		ID:              42,
		Role:            "user",
		IsActive:        true,
		EmailVerifiedAt: timePointer(time.Date(2026, time.December, 18, 0, 0, 0, 0, time.FixedZone("GMT+7", 7*60*60))),
		CreatedAt:       time.Date(2026, time.December, 18, 0, 0, 0, 0, time.FixedZone("GMT+7", 7*60*60)),
	}}
	protected := RequireAuth(sessions, users, RequireVerified(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := requestctx.User(r.Context())
		if !ok || user.ID != 42 {
			t.Errorf("request context user = %#v, ok = %t", user, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	})))

	anonymousContext, err := sessions.Load(context.Background(), "")
	if err != nil {
		t.Fatal("initialize anonymous session context")
	}
	response := httptest.NewRecorder()
	protected.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/user/profile", nil).WithContext(anonymousContext))
	if response.Code != http.StatusUnauthorized || users.calls != 0 {
		t.Fatalf("anonymous response = %d, resolver calls = %d; want 401 with no lookup", response.Code, users.calls)
	}

	ctx, err := sessions.Load(context.Background(), "")
	if err != nil {
		t.Fatal("initialize session context")
	}
	sessions.Put(ctx, "userID", int64(42))
	request := httptest.NewRequest(http.MethodGet, "/v1/user/profile", nil).WithContext(ctx)
	response = httptest.NewRecorder()
	protected.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || users.calls != 1 {
		t.Fatalf("verified fresh user response = %d, resolver calls = %d; want 204 and one lookup", response.Code, users.calls)
	}
}

func TestRequireAuthRejectsMissingInactiveAndDatabaseErrors(t *testing.T) {
	tests := []struct {
		name   string
		user   entity.User
		err    error
		status int
	}{
		{name: "missing", err: repository.ErrAuthNotFound, status: http.StatusUnauthorized},
		{name: "inactive", user: entity.User{ID: 7}, status: http.StatusUnauthorized},
		{name: "database error", err: errors.New("database unavailable"), status: http.StatusInternalServerError},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sessions := scs.New()
			ctx, err := sessions.Load(context.Background(), "")
			if err != nil {
				t.Fatal("initialize session context")
			}
			sessions.Put(ctx, "userID", int64(7))
			users := &resolverStub{user: test.user, err: test.err}
			protected := RequireAuth(sessions, users, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Fatal("protected handler called after failed authentication")
			}))
			request := httptest.NewRequest(http.MethodGet, "/v1/user/profile", nil).WithContext(ctx)
			response := httptest.NewRecorder()
			protected.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("response status = %d, want %d", response.Code, test.status)
			}
			var body map[string]map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body["error"]["code"] == "" {
				t.Fatal("authentication failure did not return the standard error envelope")
			}
		})
	}
}

func TestRequireAdminAndRequireVerified(t *testing.T) {
	protected := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	tests := []struct {
		name   string
		user   entity.User
		guard  func(http.Handler) http.Handler
		status int
	}{
		{name: "unverified user", user: entity.User{ID: 1, Role: "admin"}, guard: RequireAdmin, status: http.StatusForbidden},
		{name: "verified user", user: entity.User{ID: 1, Role: "user", EmailVerifiedAt: timePointer(time.Now())}, guard: RequireAdmin, status: http.StatusForbidden},
		{name: "verified admin", user: entity.User{ID: 1, Role: "admin", EmailVerifiedAt: timePointer(time.Now())}, guard: RequireAdmin, status: http.StatusNoContent},
		{name: "verified user route", user: entity.User{ID: 1, Role: "user", EmailVerifiedAt: timePointer(time.Now())}, guard: RequireVerified, status: http.StatusNoContent},
		{name: "unverified user route", user: entity.User{ID: 1, Role: "user"}, guard: RequireVerified, status: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(requestctx.WithUser(context.Background(), test.user))
			response := httptest.NewRecorder()
			test.guard(protected).ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("response status = %d, want %d", response.Code, test.status)
			}
		})
	}
}

type resolverStub struct {
	user  entity.User
	err   error
	calls int
}

func (s *resolverStub) UserByID(context.Context, int64) (entity.User, error) {
	s.calls++
	return s.user, s.err
}

func timePointer(value time.Time) *time.Time { return &value }
