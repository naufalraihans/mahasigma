package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"mahasigma/backend/internal/handler"
)

func TestCORSAllowsCredentialedOrigin(t *testing.T) {
	wrapped := CORS([]string{"https://mahasigma.cloud"})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "/v1/lessons", nil)
	request.Header.Set("Origin", "https://mahasigma.cloud")
	recorder := httptest.NewRecorder()

	wrapped.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "https://mahasigma.cloud" {
		t.Errorf("allow origin = %q", got)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("allow credentials = %q, want true", got)
	}
	if got := recorder.Header().Get("Access-Control-Expose-Headers"); !strings.Contains(got, "Content-Disposition") || !strings.Contains(got, "Content-Length") {
		t.Errorf("expose headers = %q, want Content-Disposition and Content-Length", got)
	}
	if got := recorder.Header().Get("Vary"); got != "Origin" {
		t.Errorf("Vary = %q, want Origin", got)
	}
}

func TestCORSRejectsUnconfiguredOrigin(t *testing.T) {
	wrapped := CORS([]string{"https://mahasigma.cloud"})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("handler should not be called for an unconfigured origin")
	}))
	request := httptest.NewRequest(http.MethodGet, "/v1/lessons", nil)
	request.Header.Set("Origin", "https://evil.example")
	recorder := httptest.NewRecorder()

	wrapped.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("unconfigured origin received allow header %q", got)
	}
	if got := recorder.Header().Get("Vary"); got != "Origin" {
		t.Errorf("Vary = %q, want Origin on rejected origin", got)
	}
	var response handler.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("response is not an error envelope: %v", err)
	}
	if response.Error.Code != "FORBIDDEN" {
		t.Errorf("error code = %q, want FORBIDDEN", response.Error.Code)
	}
}

func TestCORSNeverAllowsWildcardOrigin(t *testing.T) {
	wrapped := CORS([]string{"*"})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("wildcard origin must never be allowed")
	}))
	request := httptest.NewRequest(http.MethodGet, "/v1/lessons", nil)
	request.Header.Set("Origin", "*")
	recorder := httptest.NewRecorder()

	wrapped.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("wildcard origin received allow header %q", got)
	}
}

func TestCORSHandlesPreflight(t *testing.T) {
	wrapped := CORS([]string{"http://localhost:5173"})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Fatal("preflight should be handled by CORS middleware")
	}))
	request := httptest.NewRequest(http.MethodOptions, "/v1/auth/login", nil)
	request.Header.Set("Origin", "http://localhost:5173")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type")
	recorder := httptest.NewRecorder()

	wrapped.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusNoContent)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Methods"); got != allowedMethods {
		t.Errorf("allow methods = %q, want %q", got, allowedMethods)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Headers"); got != allowedHeaders {
		t.Errorf("allow headers = %q, want %q", got, allowedHeaders)
	}
	for _, value := range []string{"Origin", "Access-Control-Request-Method", "Access-Control-Request-Headers"} {
		if !headerContainsToken(recorder.Header().Values("Vary"), value) {
			t.Errorf("Vary does not include %q: %q", value, recorder.Header().Values("Vary"))
		}
	}
}

func TestCORSRejectsUnsupportedPreflight(t *testing.T) {
	wrapped := CORS([]string{"http://localhost:5173"})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("unsupported preflight should be rejected")
	}))
	request := httptest.NewRequest(http.MethodOptions, "/v1/auth/login", nil)
	request.Header.Set("Origin", "http://localhost:5173")
	request.Header.Set("Access-Control-Request-Method", http.MethodTrace)
	recorder := httptest.NewRecorder()

	wrapped.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
	for _, value := range []string{"Origin", "Access-Control-Request-Method", "Access-Control-Request-Headers"} {
		if !headerContainsToken(recorder.Header().Values("Vary"), value) {
			t.Errorf("Vary does not include %q: %q", value, recorder.Header().Values("Vary"))
		}
	}
	var response handler.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("response is not an error envelope: %v", err)
	}
	if response.Error.Code != "FORBIDDEN" {
		t.Errorf("error code = %q, want FORBIDDEN", response.Error.Code)
	}
}

func TestCORSRejectsPreflightWithoutOrigin(t *testing.T) {
	wrapped := CORS([]string{"http://localhost:5173"})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("preflight without an origin should be rejected")
	}))
	request := httptest.NewRequest(http.MethodOptions, "/v1/auth/login", nil)
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	recorder := httptest.NewRecorder()

	wrapped.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusForbidden)
	}
}

func TestCORSPDFDownloadAndAssetsCredentialed(t *testing.T) {
	allowedOrigins := []string{"https://admin.mahasigma.cloud", "https://mahasigma.cloud"}
	wrapped := CORS(allowedOrigins)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="pdf-soal-7.zip"`)
		w.Header().Set("Content-Length", "3")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("zip"))
	}))

	paths := []string{
		"/v1/admin/pdf-tools/jobs/7/download",
		"/v1/admin/pdf-tools/jobs/7/assets/figure-p0001-q0001-0001.png",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			preflight := httptest.NewRequest(http.MethodOptions, path, nil)
			preflight.Header.Set("Origin", "https://admin.mahasigma.cloud")
			preflight.Header.Set("Access-Control-Request-Method", http.MethodGet)
			preflight.Header.Set("Access-Control-Request-Headers", "authorization, content-type")
			preRec := httptest.NewRecorder()
			wrapped.ServeHTTP(preRec, preflight)

			if preRec.Code != http.StatusNoContent {
				t.Fatalf("preflight status = %d, want %d", preRec.Code, http.StatusNoContent)
			}
			for header, tokens := range map[string][]string{
				"Access-Control-Allow-Origin":      {"https://admin.mahasigma.cloud"},
				"Access-Control-Allow-Credentials": {"true"},
				"Access-Control-Allow-Methods":     {"GET", "POST", "PUT", "DELETE", "OPTIONS"},
				"Access-Control-Allow-Headers":     {"Content-Type", "Authorization"},
				"Access-Control-Expose-Headers":    {"Content-Disposition", "Content-Length"},
			} {
				value := preRec.Header().Get(header)
				if header == "Access-Control-Allow-Origin" || header == "Access-Control-Allow-Credentials" {
					if value != tokens[0] {
						t.Errorf("preflight %s = %q, want %q", header, value, tokens[0])
					}
					continue
				}
				for _, token := range tokens {
					if !headerContainsToken([]string{value}, token) {
						t.Errorf("preflight %s = %q, missing %q", header, value, token)
					}
				}
			}

			get := httptest.NewRequest(http.MethodGet, path, nil)
			get.Header.Set("Origin", "https://admin.mahasigma.cloud")
			get.AddCookie(&http.Cookie{Name: "mahasigma_session", Value: "session-token"})
			getRec := httptest.NewRecorder()
			wrapped.ServeHTTP(getRec, get)

			if getRec.Code != http.StatusOK {
				t.Fatalf("GET status = %d, want %d", getRec.Code, http.StatusOK)
			}
			if got := getRec.Header().Get("Access-Control-Allow-Origin"); got != "https://admin.mahasigma.cloud" {
				t.Errorf("GET allow origin = %q", got)
			}
			if got := getRec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
				t.Errorf("GET allow credentials = %q", got)
			}
			for _, token := range []string{"Content-Disposition", "Content-Length"} {
				if got := getRec.Header().Get("Access-Control-Expose-Headers"); !headerContainsToken([]string{got}, token) {
					t.Errorf("GET expose headers = %q, missing %q", got, token)
				}
			}
			if got := getRec.Header().Get("Content-Disposition"); got == "" {
				t.Error("GET Content-Disposition missing")
			}

			badOriginPreflight := httptest.NewRequest(http.MethodOptions, path, nil)
			badOriginPreflight.Header.Set("Origin", "https://evil.example")
			badOriginPreflight.Header.Set("Access-Control-Request-Method", http.MethodGet)
			badPreRec := httptest.NewRecorder()
			wrapped.ServeHTTP(badPreRec, badOriginPreflight)
			if badPreRec.Code != http.StatusForbidden || badPreRec.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Errorf("disallowed preflight status = %d, allow origin = %q", badPreRec.Code, badPreRec.Header().Get("Access-Control-Allow-Origin"))
			}

			badOriginGet := httptest.NewRequest(http.MethodGet, path, nil)
			badOriginGet.Header.Set("Origin", "https://evil.example")
			badGetRec := httptest.NewRecorder()
			wrapped.ServeHTTP(badGetRec, badOriginGet)
			if badGetRec.Code != http.StatusForbidden || badGetRec.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Errorf("disallowed GET status = %d, allow origin = %q", badGetRec.Code, badGetRec.Header().Get("Access-Control-Allow-Origin"))
			}
		})
	}
}

func headerContainsToken(values []string, want string) bool {
	for _, value := range values {
		for _, token := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(token), want) {
				return true
			}
		}
	}
	return false
}
