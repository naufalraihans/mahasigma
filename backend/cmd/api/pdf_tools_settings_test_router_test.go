package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/pdfjobs"
	"mahasigma/backend/internal/pdftools"

	"github.com/alexedwards/scs/v2"
)

type providerCallRecord struct {
	Path          string
	Authorization string
	Model         string
}

func TestPDFToolsRouterSettingsConnectionTest(t *testing.T) {
	const (
		savedKey    = "saved-key-123"
		wrongKey    = "wrong-key-999"
		overrideKey = "override-key-777"
	)

	var providerMu sync.Mutex
	providerCalls := make([]providerCallRecord, 0)
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&payload)
		providerMu.Lock()
		providerCalls = append(providerCalls, providerCallRecord{
			Path: r.URL.Path, Authorization: r.Header.Get("Authorization"), Model: payload.Model,
		})
		providerMu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+savedKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"message":"RAW-PROVIDER-BODY invalid credential `+wrongKey+`"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"OK"}}]}`)
	})
	mux.HandleFunc("/alt/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&payload)
		providerMu.Lock()
		providerCalls = append(providerCalls, providerCallRecord{
			Path: r.URL.Path, Authorization: r.Header.Get("Authorization"), Model: payload.Model,
		})
		providerMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"OK"}}]}`)
	})
	providerServer := httptest.NewTLSServer(mux)
	t.Cleanup(providerServer.Close)

	providerCallSnapshot := func() []providerCallRecord {
		providerMu.Lock()
		defer providerMu.Unlock()
		return append([]providerCallRecord(nil), providerCalls...)
	}

	repo := newPDFRouterRepo()
	store, err := pdftools.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	secret := bytes.Repeat([]byte{0x4D}, 32)
	// No env provider: effective values come from DB settings after save.
	settingsService := pdftools.NewSettingsService(repo, secret, pdfjobs.ProviderConfig{})
	// The test TLS server client trusts only the local mock provider cert;
	// ProviderTester still enforces timeout and no-redirect policy.
	settingsService.SetHTTPClient(providerServer.Client())
	jobService := pdftools.NewService(repo, store)
	jobService.SetProviderResolver(settingsService)

	sessions := scs.New()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	authHandler := handler.NewAuthHandler(pdfRouterAuthService{users: pdfRouterTestUsers()}, sessions, nil)
	router := buildRouter(routerDeps{
		logger:          quiet,
		pinger:          routerPinger{},
		allowedOrigins:  []string{"http://localhost:5173"},
		authHandlers:    []*handler.AuthHandler{authHandler},
		profileHandler:  handler.NewProfileHandler(nil, sessions),
		sessions:        sessions,
		pdfToolsHandler: handler.NewPDFToolsHandler(jobService, settingsService, quiet),
	})
	adminCookie := pdfRouterSessionCookie(t, sessions, 1)
	userCookie := pdfRouterSessionCookie(t, sessions, 2)

	const settingsPath = "/v1/admin/pdf-tools/settings"
	const testPath = "/v1/admin/pdf-tools/settings/test"
	postTest := func(body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		return pdfRouterRequest(router, http.MethodPost, testPath, []byte(body), "application/json", cookie)
	}

	// Admin auth applies to the connection test endpoint.
	pdfRouterDecodeError(t, postTest(`{}`, nil), http.StatusUnauthorized, "UNAUTHORIZED")
	pdfRouterDecodeError(t, postTest(`{}`, userCookie), http.StatusForbidden, "FORBIDDEN")

	// No DB row and no env: missing config is 422 with fields in order, no HTTP call made.
	rec := postTest(`{}`, adminCookie)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("empty config test = %d: %s", rec.Code, rec.Body.String())
	}
	if field := errorEnvelopeMap(t, rec.Body.Bytes())["details"].([]any)[0].(map[string]any)["field"]; field != "base_url" {
		t.Errorf("empty config field = %v, want base_url", field)
	}
	rec = postTest(`{"base_url":"`+providerServer.URL+`/v1"}`, adminCookie)
	if field := errorEnvelopeMap(t, rec.Body.Bytes())["details"].([]any)[0].(map[string]any)["field"]; rec.Code != http.StatusUnprocessableEntity || field != "model_name" {
		t.Errorf("missing model = %d field %v, want 422 model_name", rec.Code, field)
	}
	rec = postTest(`{"base_url":"`+providerServer.URL+`/v1","model_name":"model-1"}`, adminCookie)
	if field := errorEnvelopeMap(t, rec.Body.Bytes())["details"].([]any)[0].(map[string]any)["field"]; rec.Code != http.StatusUnprocessableEntity || field != "api_key" {
		t.Errorf("missing key = %d field %v, want 422 api_key", rec.Code, field)
	}
	if calls := providerCallSnapshot(); len(calls) != 0 {
		t.Fatalf("provider called %d times despite invalid config", len(calls))
	}

	// Save DB settings pointing to the local mock provider.
	saveRec := pdfRouterRequest(router, http.MethodPut, settingsPath, []byte(mustMarshal(map[string]string{
		"base_url": providerServer.URL + "/v1/", "model_name": "model-1", "api_key": savedKey,
	})), "application/json", adminCookie)
	if saveRec.Code != http.StatusOK {
		t.Fatalf("save settings = %d: %s", saveRec.Code, saveRec.Body.String())
	}
	savedSnapshot := repo.settingsSnapshot()
	writesAfterSave := repo.settingsWriteCount()
	if savedSnapshot == nil || writesAfterSave != 1 {
		t.Fatalf("settings not saved correctly: writes=%d snapshot=%+v", writesAfterSave, savedSnapshot)
	}

	// 1. Empty body uses saved DB base_url/model/key; nothing is persisted or leaked.
	rec = postTest(`{}`, adminCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("connected test = %d: %s", rec.Code, rec.Body.String())
	}
	result := decodeJSONMap(t, rec.Body.Bytes())
	if len(result) != 5 {
		t.Errorf("test result has %d fields, want 5: %v", len(result), result)
	}
	if result["ok"] != true || result["code"] != "CONNECTED" || result["message"] != "Terhubung ke provider AI." || result["model_name"] != "model-1" {
		t.Fatalf("connected result = %v", result)
	}
	if latency, ok := result["latency_ms"].(float64); !ok || latency < 0 {
		t.Errorf("latency_ms = %v, want number >= 0", result["latency_ms"])
	}
	if strings.Contains(rec.Body.String(), savedKey) || strings.Contains(rec.Body.String(), savedSnapshot.APIKeyCiphertext) {
		t.Fatalf("test response leaked key material: %s", rec.Body.String())
	}
	calls := providerCallSnapshot()
	if len(calls) != 1 || calls[0].Path != "/v1/chat/completions" || calls[0].Authorization != "Bearer "+savedKey || calls[0].Model != "model-1" {
		t.Fatalf("provider calls = %+v", calls)
	}
	if repo.settingsWriteCount() != writesAfterSave {
		t.Fatal("connection test persisted settings")
	}
	afterConnected := repo.settingsSnapshot()
	if afterConnected.APIKeyCiphertext != savedSnapshot.APIKeyCiphertext || afterConnected.BaseURL != savedSnapshot.BaseURL || !afterConnected.UpdatedAt.Equal(savedSnapshot.UpdatedAt) {
		t.Fatal("connection test mutated persisted settings")
	}

	// 2. Override api_key with a rejected key: HTTP 401 from provider maps to 200 ok=false.
	rec = postTest(`{"api_key":"`+wrongKey+`"}`, adminCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("auth-failed test = %d: %s", rec.Code, rec.Body.String())
	}
	result = decodeJSONMap(t, rec.Body.Bytes())
	if result["ok"] != false || result["code"] != "PROVIDER_AUTH_FAILED" || result["message"] != "API key ditolak provider." || result["model_name"] != "model-1" {
		t.Fatalf("auth-failed result = %v", result)
	}
	for _, forbidden := range []string{wrongKey, "RAW-PROVIDER-BODY", "invalid credential"} {
		if strings.Contains(rec.Body.String(), forbidden) {
			t.Fatalf("auth-failed response leaked %q: %s", forbidden, rec.Body.String())
		}
	}
	calls = providerCallSnapshot()
	if len(calls) != 2 || calls[1].Authorization != "Bearer "+wrongKey || calls[1].Model != "model-1" || calls[1].Path != "/v1/chat/completions" {
		t.Fatalf("provider calls after override key = %+v", calls)
	}
	if repo.settingsWriteCount() != writesAfterSave {
		t.Fatal("override api_key test persisted settings")
	}

	// 3. Full overrides (base_url/model_name/api_key) hit the override endpoint only.
	rec = postTest(mustMarshal(map[string]string{
		"base_url": providerServer.URL + "/alt/v1", "model_name": "model-override", "api_key": overrideKey,
	}), adminCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("override test = %d: %s", rec.Code, rec.Body.String())
	}
	result = decodeJSONMap(t, rec.Body.Bytes())
	if result["ok"] != true || result["code"] != "CONNECTED" || result["model_name"] != "model-override" {
		t.Fatalf("override result = %v", result)
	}
	if strings.Contains(rec.Body.String(), overrideKey) {
		t.Fatal("override response leaked API key")
	}
	calls = providerCallSnapshot()
	if len(calls) != 3 || calls[2].Path != "/alt/v1/chat/completions" || calls[2].Authorization != "Bearer "+overrideKey || calls[2].Model != "model-override" {
		t.Fatalf("provider calls after full override = %+v", calls)
	}
	if repo.settingsWriteCount() != writesAfterSave {
		t.Fatal("full override test persisted settings")
	}
	afterOverride := repo.settingsSnapshot()
	if afterOverride.APIKeyCiphertext != savedSnapshot.APIKeyCiphertext || afterOverride.BaseURL != savedSnapshot.BaseURL || afterOverride.ModelName != savedSnapshot.ModelName || !afterOverride.UpdatedAt.Equal(savedSnapshot.UpdatedAt) {
		t.Fatal("override test mutated persisted settings")
	}

	// 4. Invalid overrides and malformed strict JSON are 422 without provider calls.
	for name, tc := range map[string]struct {
		body  string
		field string
	}{
		"http override":   {`{"base_url":"http://insecure.example.test/v1"}`, "base_url"},
		"model control":   {`{"model_name":"bad\nmodel"}`, "model_name"},
		"unknown field":   {`{"unknown":1}`, "body"},
		"numeric api key": {`{"api_key":123}`, "api_key"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := postTest(tc.body, adminCookie)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
			}
			errVal := errorEnvelopeMap(t, rec.Body.Bytes())
			if errVal["code"] != "VALIDATION_ERROR" || errVal["details"].([]any)[0].(map[string]any)["field"] != tc.field {
				t.Errorf("error = %v, want VALIDATION_ERROR field %s", errVal, tc.field)
			}
		})
	}
	if calls := providerCallSnapshot(); len(calls) != 3 {
		t.Fatalf("invalid test requests reached provider: %+v", calls)
	}

	// 5. Worker/job service is untouched: no jobs were created by connection tests.
	if repo.jobCount() != 0 {
		t.Errorf("connection tests created %d jobs", repo.jobCount())
	}
}
