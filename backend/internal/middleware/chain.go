package middleware

import (
	"log/slog"
	"net/http"
)

// Chain wraps the router with recovery, request logging, and CORS middleware.
func Chain(next http.Handler, logger *slog.Logger, allowedOrigins []string) http.Handler {
	wrapped := CORS(allowedOrigins)(next)
	wrapped = Recover(logger)(wrapped)
	wrapped = RequestLogger(logger)(wrapped)
	return wrapped
}
