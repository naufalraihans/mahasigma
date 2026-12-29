package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mahasigma/backend/internal/handler"
)

type routerPinger struct {
	err error
}

func (p routerPinger) Ping(context.Context) error { return p.err }

func TestUnknownRouteUsesNotFoundEnvelope(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/v1/unimplemented", nil)
	recorder := httptest.NewRecorder()

	newRouter(slog.Default(), routerPinger{}, []string{"http://localhost:5173"}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNotFound)
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}

	var got handler.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}
	if got.Error.Code != "NOT_FOUND" {
		t.Errorf("error code = %q, want NOT_FOUND", got.Error.Code)
	}
}

func TestHealthzIsRegisteredOnRouter(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	newRouter(slog.Default(), routerPinger{}, []string{"http://localhost:5173"}).ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not valid JSON: %v", err)
	}
	for _, field := range []string{"status", "db", "time"} {
		if _, ok := got[field]; !ok {
			t.Errorf("health response is missing %q: %s", field, recorder.Body.Bytes())
		}
	}
}

func TestValidateLocalDatabaseHost(t *testing.T) {
	tests := []struct {
		host    string
		wantErr bool
	}{
		{host: "localhost"},
		{host: "LOCALHOST."},
		{host: "127.0.0.1"},
		{host: "::1"},
		{host: "db.example.com", wantErr: true},
		{host: "192.168.1.10", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.host, func(t *testing.T) {
			err := validateLocalDatabaseHost(test.host)
			if (err != nil) != test.wantErr {
				t.Errorf("validateLocalDatabaseHost(%q) error = %v, wantErr %t", test.host, err, test.wantErr)
			}
		})
	}
}

func TestReadSeedAdminPassword(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "stdin password", input: "password-123", want: "password-123"},
		{name: "line ending", input: "password-123\r\n", want: "password-123"},
		{name: "empty", wantErr: true},
		{name: "short but nonempty", input: "short", want: "short"},
		{name: "too long", input: strings.Repeat("x", 73), wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := readSeedAdminPassword(strings.NewReader(test.input))
			if (err != nil) != test.wantErr {
				t.Fatalf("readSeedAdminPassword() error = %v, wantErr %t", err, test.wantErr)
			}
			if !test.wantErr && got != test.want {
				t.Fatalf("readSeedAdminPassword() = %q, want %q", got, test.want)
			}
		})
	}
}
