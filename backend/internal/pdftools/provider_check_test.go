package pdftools

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"mahasigma/backend/internal/pdfjobs"
)

type capturedProviderRequest struct {
	Method        string
	Path          string
	Authorization string
	ContentType   string
	Accept        string
	Model         string
	Prompt        string
	MaxTokens     int
	Temperature   float64
}

type capturingProvider struct {
	mu      sync.Mutex
	calls   int
	last    capturedProviderRequest
	respond func(w http.ResponseWriter, r *http.Request)
}

func (p *capturingProvider) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		var payload struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
			MaxTokens   int      `json:"max_tokens"`
			Temperature *float64 `json:"temperature"`
		}
		_ = json.Unmarshal(body, &payload)
		captured := capturedProviderRequest{
			Method: r.Method, Path: r.URL.Path, Authorization: r.Header.Get("Authorization"),
			ContentType: r.Header.Get("Content-Type"), Accept: r.Header.Get("Accept"),
			Model: payload.Model, MaxTokens: payload.MaxTokens,
		}
		if len(payload.Messages) > 0 {
			captured.Prompt = payload.Messages[0].Content
		}
		if payload.Temperature != nil {
			captured.Temperature = *payload.Temperature
		}
		p.mu.Lock()
		p.calls++
		p.last = captured
		p.mu.Unlock()
		p.respond(w, r)
	}
}

func (p *capturingProvider) snapshot() (int, capturedProviderRequest) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls, p.last
}

func newTLSProviderTestServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	// Keep expected TLS handshake failures (TLS verification test) out of logs.
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}

// testTLSClientFor returns a client that trusts the local httptest TLS servers
// passed in (covers tests that exercise more than one mock provider host).
func testTLSClientFor(servers ...*httptest.Server) *http.Client {
	pool := x509.NewCertPool()
	for _, server := range servers {
		pool.AddCert(server.Certificate())
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
}

func connectedOpenAIResponse(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"id":"chatcmpl-test","choices":[{"index":0,"message":{"role":"assistant","content":"OK"},"finish_reason":"stop"}]}`)
}

func TestProviderTesterConnectedRequestShape(t *testing.T) {
	provider := &capturingProvider{respond: connectedOpenAIResponse}
	server := newTLSProviderTestServer(t, provider.handler())

	tester := ProviderTester{Client: server.Client()}
	result := tester.Check(context.Background(), server.URL+"/v1/", "model-uji", "secret-provider-key-123")
	if !result.OK || result.Code != ProviderCodeConnected || result.Message != ProviderMessageConnected {
		t.Fatalf("result = %+v, want connected", result)
	}
	if result.ModelName != "model-uji" {
		t.Errorf("ModelName = %q, want model-uji", result.ModelName)
	}
	if result.LatencyMS < 0 {
		t.Errorf("LatencyMS = %d, want >= 0", result.LatencyMS)
	}

	calls, captured := provider.snapshot()
	if calls != 1 {
		t.Fatalf("provider calls = %d, want 1", calls)
	}
	if captured.Method != http.MethodPost || captured.Path != "/v1/chat/completions" {
		t.Errorf("request = %s %s, want POST /v1/chat/completions", captured.Method, captured.Path)
	}
	if captured.Authorization != "Bearer secret-provider-key-123" {
		t.Errorf("Authorization = %q", captured.Authorization)
	}
	if !strings.HasPrefix(captured.ContentType, "application/json") || captured.Accept != "application/json" {
		t.Errorf("headers = content-type %q accept %q", captured.ContentType, captured.Accept)
	}
	if captured.Model != "model-uji" || captured.Prompt != "Reply only: OK" || captured.MaxTokens != 256 || captured.Temperature != 0 {
		t.Errorf("payload = %+v", captured)
	}
}

func TestProviderTesterHTTP200ResponseHandling(t *testing.T) {
	cases := []struct {
		name        string
		body        string
		wantOK      bool
		wantCode    string
		wantMessage string
	}{
		{
			name: "content present", body: `{"choices":[{"message":{"content":"OK"}}]}`,
			wantOK: true, wantCode: ProviderCodeConnected, wantMessage: ProviderMessageConnected,
		},
		{
			name: "whitespace content counts as empty", body: `{"choices":[{"message":{"content":"   "}}]}`,
			wantOK: true, wantCode: ProviderCodeConnected, wantMessage: ProviderMessageConnectedEmpty,
		},
		{
			name: "empty string content", body: `{"choices":[{"message":{"content":""}}]}`,
			wantOK: true, wantCode: ProviderCodeConnected, wantMessage: ProviderMessageConnectedEmpty,
		},
		{
			name: "null content", body: `{"choices":[{"message":{"content":null}}]}`,
			wantOK: true, wantCode: ProviderCodeConnected, wantMessage: ProviderMessageConnectedEmpty,
		},
		{
			name: "no choices", body: `{}`,
			wantOK: true, wantCode: ProviderCodeConnected, wantMessage: ProviderMessageConnectedEmpty,
		},
		{
			name: "content parts array", body: `{"choices":[{"message":{"content":[{"type":"text","text":"OK"}]}}]}`,
			wantOK: true, wantCode: ProviderCodeConnected, wantMessage: ProviderMessageConnected,
		},
		{
			name: "invalid json", body: `{"choices":`,
			wantOK: false, wantCode: ProviderCodeInvalidResponse, wantMessage: ProviderMessageInvalidResponse,
		},
		{
			name: "empty body", body: ``,
			wantOK: false, wantCode: ProviderCodeInvalidResponse, wantMessage: ProviderMessageInvalidResponse,
		},
		{
			name: "json null", body: `null`,
			wantOK: false, wantCode: ProviderCodeInvalidResponse, wantMessage: ProviderMessageInvalidResponse,
		},
		{
			name: "json array", body: `[]`,
			wantOK: false, wantCode: ProviderCodeInvalidResponse, wantMessage: ProviderMessageInvalidResponse,
		},
		{
			name: "html error page with 200", body: `<html>login page</html>`,
			wantOK: false, wantCode: ProviderCodeInvalidResponse, wantMessage: ProviderMessageInvalidResponse,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := newTLSProviderTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = io.WriteString(w, tc.body)
			}))
			tester := ProviderTester{Client: server.Client()}
			result := tester.Check(context.Background(), server.URL+"/v1", "model-uji", "secret-key")
			if result.OK != tc.wantOK || result.Code != tc.wantCode || result.Message != tc.wantMessage {
				t.Fatalf("result = %+v, want ok=%v code=%s message=%q", result, tc.wantOK, tc.wantCode, tc.wantMessage)
			}
			if result.ModelName != "model-uji" || result.LatencyMS < 0 {
				t.Errorf("metadata = model %q latency %d", result.ModelName, result.LatencyMS)
			}
		})
	}
}

func TestProviderTesterStatusMappingAndNoRawBodyLeak(t *testing.T) {
	const rawSecretBody = `{"error":{"message":"RAW-PROVIDER-BODY api key secret-key-abc rejected"}}`
	cases := []struct {
		status int
		code   string
		msg    string
	}{
		{status: 401, code: ProviderCodeAuthFailed, msg: ProviderMessageAuthFailed},
		{status: 403, code: ProviderCodeAuthFailed, msg: ProviderMessageAuthFailed},
		{status: 404, code: ProviderCodeModelNotFound, msg: ProviderMessageModelNotFound},
		{status: 429, code: ProviderCodeRateLimited, msg: ProviderMessageRateLimited},
		{status: 500, code: ProviderCodeUnavailable, msg: ProviderMessageUnavailable},
		{status: 502, code: ProviderCodeUnavailable, msg: ProviderMessageUnavailable},
		{status: 503, code: ProviderCodeUnavailable, msg: ProviderMessageUnavailable},
		{status: 400, code: ProviderCodeInvalidResponse, msg: ProviderMessageInvalidResponse},
		{status: 422, code: ProviderCodeInvalidResponse, msg: ProviderMessageInvalidResponse},
		{status: 201, code: ProviderCodeInvalidResponse, msg: ProviderMessageInvalidResponse},
		{status: 204, code: ProviderCodeInvalidResponse, msg: ProviderMessageInvalidResponse},
	}
	for _, tc := range cases {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			server := newTLSProviderTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, rawSecretBody)
			}))
			tester := ProviderTester{Client: server.Client()}
			result := tester.Check(context.Background(), server.URL+"/v1", "model-uji", "secret-key-abc")
			if result.OK || result.Code != tc.code || result.Message != tc.msg {
				t.Fatalf("result = %+v, want ok=false code=%s message=%q", result, tc.code, tc.msg)
			}
			encoded := result.Code + " " + result.Message
			for _, forbidden := range []string{"RAW-PROVIDER-BODY", "secret-key-abc", "api key"} {
				if strings.Contains(encoded, forbidden) {
					t.Fatalf("result leaked %q: %+v", forbidden, result)
				}
			}
			if result.ModelName != "model-uji" || result.LatencyMS < 0 {
				t.Errorf("metadata = model %q latency %d", result.ModelName, result.LatencyMS)
			}
		})
	}
}

func TestProviderTesterUnreachableTimeoutTLSAndRedirect(t *testing.T) {
	t.Run("connection refused", func(t *testing.T) {
		server := httptest.NewTLSServer(http.HandlerFunc(connectedOpenAIResponse))
		client := server.Client()
		url := server.URL
		server.Close()
		result := ProviderTester{Client: client}.Check(context.Background(), url+"/v1", "model-uji", "secret-key")
		if result.OK || result.Code != ProviderCodeUnreachable || result.Message != ProviderMessageUnreachable {
			t.Fatalf("result = %+v, want PROVIDER_UNREACHABLE", result)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		server := newTLSProviderTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(2 * time.Second):
			case <-r.Context().Done():
			}
		}))
		start := time.Now()
		result := ProviderTester{Client: server.Client(), Timeout: 50 * time.Millisecond}.
			Check(context.Background(), server.URL+"/v1", "model-uji", "secret-key")
		if result.OK || result.Code != ProviderCodeUnreachable {
			t.Fatalf("result = %+v, want PROVIDER_UNREACHABLE", result)
		}
		if elapsed := time.Since(start); elapsed > time.Second {
			t.Fatalf("timeout took too long: %v", elapsed)
		}
	})

	t.Run("TLS verification stays enabled with default client", func(t *testing.T) {
		server := newTLSProviderTestServer(t, http.HandlerFunc(connectedOpenAIResponse))
		// Default transport does not trust httptest's self-signed certificate;
		// the request must fail rather than skip verification.
		result := ProviderTester{}.Check(context.Background(), server.URL+"/v1", "model-uji", "secret-key")
		if result.OK || result.Code != ProviderCodeUnreachable || result.Message != ProviderMessageUnreachable {
			t.Fatalf("self-signed TLS server accepted by default client: %+v", result)
		}
	})

	t.Run("redirects are not followed", func(t *testing.T) {
		redirected := false
		mux := http.NewServeMux()
		mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/target", http.StatusFound)
		})
		mux.HandleFunc("/target", func(w http.ResponseWriter, _ *http.Request) {
			redirected = true
			connectedOpenAIResponse(w, nil)
		})
		server := newTLSProviderTestServer(t, mux)
		result := ProviderTester{Client: server.Client()}.Check(context.Background(), server.URL+"/v1", "model-uji", "secret-key")
		if result.OK || result.Code != ProviderCodeUnreachable {
			t.Fatalf("redirect result = %+v, want PROVIDER_UNREACHABLE", result)
		}
		if redirected {
			t.Fatal("provider redirect was followed")
		}
	})

	t.Run("injected client redirect policy is still overridden", func(t *testing.T) {
		server := newTLSProviderTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(http.StatusFound)
		}))
		// Force a client that returns 302 as a normal response to exercise the
		// status mapping branch.
		client := server.Client()
		client.CheckRedirect = nil
		// ProviderTester overrides CheckRedirect, so the redirect error path is
		// enforced first; this test documents that no redirect is ever followed.
		result := ProviderTester{Client: client}.Check(context.Background(), server.URL+"/v1", "model-uji", "secret-key")
		if result.Code != ProviderCodeUnreachable {
			t.Fatalf("result = %+v, want PROVIDER_UNREACHABLE", result)
		}
	})
}

func TestSettingsServiceTestConnectionResolution(t *testing.T) {
	ctx := context.Background()
	secret := testSessionSecret

	t.Run("missing config reports fields in order and does not persist", func(t *testing.T) {
		repo := &memSettingsRepo{}
		service := NewSettingsService(repo, secret, pdfjobs.ProviderConfig{})
		provider := &capturingProvider{respond: connectedOpenAIResponse}
		server := newTLSProviderTestServer(t, provider.handler())
		service.SetHTTPClient(server.Client())

		assertField := func(input SettingsTestInput, wantField string) {
			t.Helper()
			_, err := service.TestConnection(ctx, input)
			var validationErr *ValidationError
			if !errors.As(err, &validationErr) || validationErr.Field != wantField {
				t.Fatalf("TestConnection(%+v) error = %v, want ValidationError field %s", input, err, wantField)
			}
		}
		assertField(SettingsTestInput{}, "base_url")
		assertField(SettingsTestInput{BaseURL: server.URL + "/v1"}, "model_name")
		assertField(SettingsTestInput{BaseURL: server.URL + "/v1", ModelName: "model-uji"}, "api_key")
		if calls, _ := provider.snapshot(); calls != 0 {
			t.Fatalf("provider called %d times despite invalid config", calls)
		}

		// Invalid overrides are rejected with field-specific validation errors.
		assertField(SettingsTestInput{BaseURL: "http://insecure.example.test/v1", ModelName: "m", APIKey: "k"}, "base_url")
		assertField(SettingsTestInput{BaseURL: "https://user:pass@secure.example.test/v1", ModelName: "m", APIKey: "k"}, "base_url")
		assertField(SettingsTestInput{BaseURL: "https://secure.example.test/v1?x=1", ModelName: "m", APIKey: "k"}, "base_url")
		assertField(SettingsTestInput{BaseURL: server.URL + "/v1", ModelName: "bad\nmodel", APIKey: "k"}, "model_name")
		assertField(SettingsTestInput{BaseURL: server.URL + "/v1", ModelName: "m", APIKey: "bad\nkey"}, "api_key")

		// Complete overrides work and never persist.
		result, err := service.TestConnection(ctx, SettingsTestInput{BaseURL: server.URL + "/v1", ModelName: "override-model", APIKey: "override-key"})
		if err != nil || !result.OK || result.Code != ProviderCodeConnected || result.ModelName != "override-model" {
			t.Fatalf("TestConnection(overrides) = %+v, %v", result, err)
		}
		calls, captured := provider.snapshot()
		if calls != 1 || captured.Authorization != "Bearer override-key" || captured.Model != "override-model" || captured.Path != "/v1/chat/completions" {
			t.Fatalf("captured = %+v (calls=%d)", captured, calls)
		}
		if repo.upsertCalls != 0 || repo.snapshot() != nil {
			t.Fatal("TestConnection persisted settings")
		}
	})

	t.Run("env fallback used when no DB row", func(t *testing.T) {
		repo := &memSettingsRepo{}
		provider := &capturingProvider{respond: connectedOpenAIResponse}
		server := newTLSProviderTestServer(t, provider.handler())
		service := NewSettingsService(repo, secret, pdfjobs.ProviderConfig{
			BaseURL: server.URL + "/v1/", ModelName: "env-model", APIKey: "env-key",
		})
		service.SetHTTPClient(server.Client())

		result, err := service.TestConnection(ctx, SettingsTestInput{})
		if err != nil || !result.OK || result.ModelName != "env-model" {
			t.Fatalf("env TestConnection() = %+v, %v", result, err)
		}
		_, captured := provider.snapshot()
		if captured.Authorization != "Bearer env-key" || captured.Model != "env-model" || captured.Path != "/v1/chat/completions" {
			t.Fatalf("env captured = %+v", captured)
		}

		// Only model override: env base URL/key stay effective.
		result, err = service.TestConnection(ctx, SettingsTestInput{ModelName: "override-model"})
		if err != nil || !result.OK || result.ModelName != "override-model" {
			t.Fatalf("partial override = %+v, %v", result, err)
		}
		calls, captured := provider.snapshot()
		if calls != 2 || captured.Authorization != "Bearer env-key" || captured.Model != "override-model" || captured.Path != "/v1/chat/completions" {
			t.Fatalf("partial override captured = %+v (calls=%d)", captured, calls)
		}
		if repo.upsertCalls != 0 {
			t.Fatal("env fallback test persisted settings")
		}
	})

	t.Run("database settings override env and overrides do not persist", func(t *testing.T) {
		envProvider := &capturingProvider{respond: connectedOpenAIResponse}
		envServer := newTLSProviderTestServer(t, envProvider.handler())
		dbProvider := &capturingProvider{respond: connectedOpenAIResponse}
		dbServer := newTLSProviderTestServer(t, dbProvider.handler())
		overrideProvider := &capturingProvider{respond: connectedOpenAIResponse}
		overrideServer := newTLSProviderTestServer(t, overrideProvider.handler())

		repo := &memSettingsRepo{}
		service := NewSettingsService(repo, secret, pdfjobs.ProviderConfig{
			BaseURL: envServer.URL + "/v1", ModelName: "env-model", APIKey: "env-key",
		})
		service.SetHTTPClient(testTLSClientFor(envServer, dbServer, overrideServer))
		if _, err := service.Update(ctx, 1, SettingsUpdate{BaseURL: dbServer.URL + "/v1/", ModelName: "db-model", APIKey: "db-key"}); err != nil {
			t.Fatal(err)
		}
		saved := repo.snapshot()
		upsertsAfterSave := repo.upsertCalls

		result, err := service.TestConnection(ctx, SettingsTestInput{})
		if err != nil || !result.OK || result.ModelName != "db-model" {
			t.Fatalf("db TestConnection() = %+v, %v", result, err)
		}
		dbCalls, dbCaptured := dbProvider.snapshot()
		if dbCalls != 1 || dbCaptured.Authorization != "Bearer db-key" || dbCaptured.Model != "db-model" || dbCaptured.Path != "/v1/chat/completions" {
			t.Fatalf("db captured = %+v (calls=%d)", dbCaptured, dbCalls)
		}
		if envCalls, _ := envProvider.snapshot(); envCalls != 0 {
			t.Fatalf("env provider called %d times even though DB settings exist", envCalls)
		}

		// Full overrides hit the override server; DB row stays untouched.
		result, err = service.TestConnection(ctx, SettingsTestInput{
			BaseURL: overrideServer.URL + "/v1", ModelName: "override-model", APIKey: "override-key",
		})
		if err != nil || !result.OK || result.ModelName != "override-model" {
			t.Fatalf("override TestConnection() = %+v, %v", result, err)
		}
		overrideCalls, overrideCaptured := overrideProvider.snapshot()
		if overrideCalls != 1 || overrideCaptured.Authorization != "Bearer override-key" || overrideCaptured.Model != "override-model" {
			t.Fatalf("override captured = %+v (calls=%d)", overrideCaptured, overrideCalls)
		}
		// Partial override (base + model, no key) uses override target with the stored DB key.
		result, err = service.TestConnection(ctx, SettingsTestInput{BaseURL: overrideServer.URL + "/v1", ModelName: "override-model-2"})
		if err != nil || !result.OK {
			t.Fatalf("partial override TestConnection() = %+v, %v", result, err)
		}
		overrideCalls, overrideCaptured = overrideProvider.snapshot()
		if overrideCalls != 2 || overrideCaptured.Authorization != "Bearer db-key" || overrideCaptured.Model != "override-model-2" {
			t.Fatalf("partial override captured = %+v (calls=%d)", overrideCaptured, overrideCalls)
		}

		after := repo.snapshot()
		if repo.upsertCalls != upsertsAfterSave || after.APIKeyCiphertext != saved.APIKeyCiphertext || after.BaseURL != saved.BaseURL || after.ModelName != saved.ModelName || !after.UpdatedAt.Equal(saved.UpdatedAt) {
			t.Fatalf("TestConnection mutated persisted settings: before=%+v after=%+v upserts=%d/%d", saved, after, upsertsAfterSave, repo.upsertCalls)
		}
	})

	t.Run("unreadable stored key requires explicit api_key override and never uses env silently", func(t *testing.T) {
		envProvider := &capturingProvider{respond: connectedOpenAIResponse}
		envServer := newTLSProviderTestServer(t, envProvider.handler())
		dbProvider := &capturingProvider{respond: connectedOpenAIResponse}
		dbServer := newTLSProviderTestServer(t, dbProvider.handler())

		repo := &memSettingsRepo{}
		original := NewSettingsService(repo, secret, pdfjobs.ProviderConfig{})
		if _, err := original.Update(ctx, 1, SettingsUpdate{BaseURL: dbServer.URL + "/v1", ModelName: "db-model", APIKey: "original-key"}); err != nil {
			t.Fatal(err)
		}
		upsertsAfterSave := repo.upsertCalls

		broken := NewSettingsService(repo, []byte("different-session-secret-material"), pdfjobs.ProviderConfig{
			BaseURL: envServer.URL + "/v1", ModelName: "env-model", APIKey: "env-key",
		})
		broken.SetHTTPClient(testTLSClientFor(envServer, dbServer))
		_, err := broken.TestConnection(ctx, SettingsTestInput{})
		var validationErr *ValidationError
		if !errors.As(err, &validationErr) || validationErr.Field != "api_key" {
			t.Fatalf("broken-secret TestConnection() error = %v, want ValidationError api_key", err)
		}
		if envCalls, _ := envProvider.snapshot(); envCalls != 0 {
			t.Fatalf("env provider called %d times despite stored DB row", envCalls)
		}

		// Overriding api_key allows testing a replacement key against DB base/model.
		result, err := broken.TestConnection(ctx, SettingsTestInput{APIKey: "replacement-key"})
		if err != nil || !result.OK || result.ModelName != "db-model" {
			t.Fatalf("override-key TestConnection() = %+v, %v", result, err)
		}
		dbCalls, dbCaptured := dbProvider.snapshot()
		if dbCalls != 1 || dbCaptured.Authorization != "Bearer replacement-key" || dbCaptured.Model != "db-model" {
			t.Fatalf("replacement captured = %+v (calls=%d)", dbCaptured, dbCalls)
		}
		if repo.upsertCalls != upsertsAfterSave {
			t.Fatal("setting test with api_key override persisted settings")
		}
		if _, decryptErr := pdfjobs.DecryptProviderKey([]byte("different-session-secret-material"), repo.snapshot().APIKeyCiphertext); !errors.Is(decryptErr, pdfjobs.ErrSecretDecrypt) {
			t.Fatal("test unexpectedly rewrote stored ciphertext")
		}
	})

	t.Run("repository errors propagate as internal errors", func(t *testing.T) {
		repoErr := errors.New("settings db down")
		repo := &memSettingsRepo{getErr: repoErr}
		service := NewSettingsService(repo, secret, pdfjobs.ProviderConfig{})
		_, err := service.TestConnection(ctx, SettingsTestInput{BaseURL: "https://vision.example.test/v1", ModelName: "m", APIKey: "k"})
		if !errors.Is(err, repoErr) {
			t.Fatalf("TestConnection() error = %v, want repository error", err)
		}
		var validationErr *ValidationError
		if errors.As(err, &validationErr) {
			t.Fatalf("repository error misclassified as ValidationError: %v", err)
		}
	})
}
