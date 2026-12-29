package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/alexedwards/scs/v2"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/requestctx"
)

type UserResolver interface {
	UserByID(context.Context, int64) (entity.User, error)
}

func RequireAuth(sessions *scs.SessionManager, users UserResolver, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID := sessions.GetInt64(r.Context(), "userID")
		if userID <= 0 {
			writeUnauthorized(w)
			return
		}

		user, err := users.UserByID(r.Context(), userID)
		if errors.Is(err, repository.ErrAuthNotFound) || (err == nil && !user.IsActive) {
			_ = sessions.Destroy(r.Context())
			writeUnauthorized(w)
			return
		}
		if err != nil {
			slog.Error("load authenticated user failed")
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi kesalahan internal")
			return
		}

		ctx := requestctx.WithUser(r.Context(), user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func RequireVerified(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := requestctx.User(r.Context())
		if !ok {
			writeUnauthorized(w)
			return
		}
		if user.EmailVerifiedAt == nil {
			writeForbidden(w, "Verifikasi email diperlukan")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := requestctx.User(r.Context())
		if !ok {
			writeUnauthorized(w)
			return
		}
		if user.EmailVerifiedAt == nil {
			writeForbidden(w, "Verifikasi email diperlukan")
			return
		}
		if user.Role != "admin" {
			writeForbidden(w, "Akses admin diperlukan")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeUnauthorized(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Silakan login terlebih dahulu")
}

func writeForbidden(w http.ResponseWriter, message string) {
	writeError(w, http.StatusForbidden, "FORBIDDEN", message)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}{Error: struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}{Code: code, Message: message}})
}
