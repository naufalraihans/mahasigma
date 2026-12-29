package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestLoggerAddsRequestIDAndLogsStatus(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	wrapped := RequestLogger(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	recorder := httptest.NewRecorder()

	request := httptest.NewRequest(http.MethodPost, "/v1/admin/questions?token=private-query&dsn=private-dsn", strings.NewReader("private-body"))
	request.Header.Set("Cookie", "mahasigma_session=private-cookie")
	request.Header.Set("Authorization", "Bearer private-authorization")
	wrapped.ServeHTTP(recorder, request)

	requestID := recorder.Header().Get("X-Request-ID")
	if len(requestID) != 32 {
		t.Fatalf("X-Request-ID length = %d, want 32", len(requestID))
	}
	for _, field := range []string{requestID, `"method":"POST"`, `"path":"/v1/admin/questions"`, `"status":201`} {
		if !strings.Contains(logs.String(), field) {
			t.Errorf("log does not contain %q: %s", field, logs.String())
		}
	}
	for _, secret := range []string{"private-query", "private-dsn", "private-body", "private-cookie", "private-authorization"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("request log leaked %q: %s", secret, logs.String())
		}
	}
}

func TestRequestLoggerPreservesOnlySupportedFlusher(t *testing.T) {
	t.Run("supported flusher", func(t *testing.T) {
		recorder := httptest.NewRecorder()
		wrapped := RequestLogger(slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			flusher, ok := w.(http.Flusher)
			if !ok {
				t.Fatal("underlying flusher was not preserved")
			}
			flusher.Flush()
		}))
		wrapped.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
		if !recorder.Flushed {
			t.Fatal("underlying response writer was not flushed")
		}
	})

	t.Run("unsupported flusher", func(t *testing.T) {
		writer := &basicResponseWriter{header: make(http.Header)}
		wrapped := RequestLogger(slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if _, ok := w.(http.Flusher); ok {
				t.Fatal("middleware advertised a flusher unsupported by the underlying writer")
			}
		}))
		wrapped.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/", nil))
	})
}

func TestRecoverWritesInternalErrorEnvelope(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	wrapped := Recover(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("private panic detail")
	}))
	recorder := httptest.NewRecorder()

	wrapped.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusInternalServerError)
	}
	if strings.Contains(recorder.Body.String(), "private panic detail") {
		t.Fatalf("panic detail leaked into response: %s", recorder.Body.String())
	}
	if !strings.Contains(logs.String(), "private panic detail") || !strings.Contains(logs.String(), "stack") {
		t.Fatalf("panic details and stack were not logged: %s", logs.String())
	}
}

func TestRecoverDoesNotRewriteCommittedResponse(t *testing.T) {
	wrapped := Recover(slog.Default())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Original", "kept")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("partial response"))
		panic("panic after commit")
	}))
	recorder := httptest.NewRecorder()

	wrapped.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))

	if recorder.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusAccepted)
	}
	if got := recorder.Header().Get("X-Original"); got != "kept" {
		t.Errorf("committed response header = %q, want kept", got)
	}
	if got := recorder.Body.String(); got != "partial response" {
		t.Errorf("committed response body = %q, want original body", got)
	}
}

type basicResponseWriter struct {
	header http.Header
	status int
}

func (w *basicResponseWriter) Header() http.Header { return w.header }

func (w *basicResponseWriter) WriteHeader(status int) { w.status = status }

func (w *basicResponseWriter) Write(body []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return len(body), nil
}
