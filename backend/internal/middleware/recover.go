package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"
)

// Recover logs panics and returns the standard internal-error envelope when possible.
func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tracker, ok := w.(interface {
				responseStatusWriter() *statusWriter
			})
			var tracked *statusWriter
			if !ok {
				tracked, w = trackResponseWriter(w)
			} else {
				tracked = tracker.responseStatusWriter()
			}

			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error("HTTP handler panic recovered", "panic", recovered, "stack", string(debug.Stack()))
					if !tracked.wroteHeader {
						writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi kesalahan internal")
					}
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}
