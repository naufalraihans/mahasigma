package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"
)

// RequestLogger logs method, path, response status, duration, and a generated request ID.
func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID := newRequestID()
			w.Header().Set("X-Request-ID", requestID)

			tracked, responseWriter := trackResponseWriter(w)
			startedAt := time.Now()
			next.ServeHTTP(responseWriter, r)
			if !tracked.wroteHeader {
				tracked.WriteHeader(http.StatusOK)
			}

			logger.Info("HTTP request",
				"request_id", requestID,
				"method", r.Method,
				"path", r.URL.Path,
				"status", tracked.status,
				"duration_ms", time.Since(startedAt).Milliseconds(),
			)
		})
	}
}

func newRequestID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "unavailable"
	}
	return hex.EncodeToString(value[:])
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

type flushableStatusWriter struct {
	*statusWriter
	flusher http.Flusher
}

func trackResponseWriter(w http.ResponseWriter) (*statusWriter, http.ResponseWriter) {
	tracked := &statusWriter{ResponseWriter: w}
	if flusher, ok := w.(http.Flusher); ok {
		return tracked, &flushableStatusWriter{statusWriter: tracked, flusher: flusher}
	}
	return tracked, tracked
}

func (w *statusWriter) responseStatusWriter() *statusWriter {
	return w
}

func (w *flushableStatusWriter) Flush() {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	w.flusher.Flush()
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(body []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(body)
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
