package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakePinger struct {
	err error
}

func (p fakePinger) Ping(context.Context) error { return p.err }

func TestHealthzReportsDatabaseStatus(t *testing.T) {
	tests := []struct {
		name       string
		pingErr    error
		wantCode   int
		wantStatus string
		wantDB     string
	}{
		{name: "available", wantCode: http.StatusOK, wantStatus: "ok", wantDB: "ok"},
		{name: "unavailable", pingErr: errors.New("private database diagnostic"), wantCode: http.StatusServiceUnavailable, wantStatus: "degraded", wantDB: "down"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			Healthz(fakePinger{err: test.pingErr}, logger).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))

			if recorder.Code != test.wantCode {
				t.Fatalf("status = %d, want %d", recorder.Code, test.wantCode)
			}
			if got := recorder.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
			if test.pingErr != nil && strings.Contains(recorder.Body.String(), test.pingErr.Error()) {
				t.Fatalf("health response exposed database error: %s", recorder.Body.String())
			}

			var got HealthStatus
			if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
				t.Fatalf("response is not valid JSON: %v", err)
			}
			if got.Status != test.wantStatus || got.DB != test.wantDB {
				t.Errorf("health status = %#v, want status=%q db=%q", got, test.wantStatus, test.wantDB)
			}
			if _, err := time.Parse(time.RFC3339, got.Time); err != nil {
				t.Errorf("time = %q, want RFC3339: %v", got.Time, err)
			}
			if !strings.HasSuffix(got.Time, "+07:00") {
				t.Errorf("time = %q, want fixed GMT+7 offset", got.Time)
			}
		})
	}
}
