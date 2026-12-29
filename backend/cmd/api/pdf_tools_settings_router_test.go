package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/pdfjobs"
	"mahasigma/backend/internal/pdftools"

	"github.com/alexedwards/scs/v2"
)

// recordingPDFRunner records the child environment of each run and writes a
// valid minimal tool bundle so worker processing succeeds.
type recordingPDFRunner struct {
	mu      sync.Mutex
	envs    []map[string]string
	bundles []string
}

func (r *recordingPDFRunner) Run(_ context.Context, req pdftools.RunRequest) pdftools.RunOutcome {
	env := make(map[string]string, len(req.Env))
	for _, entry := range req.Env {
		key, value, _ := strings.Cut(entry, "=")
		env[key] = value
	}
	r.mu.Lock()
	r.envs = append(r.envs, env)
	r.bundles = append(r.bundles, req.BundleDir)
	r.mu.Unlock()

	if _, err := os.Stat(req.BundleDir); !errors.Is(err, os.ErrNotExist) {
		return pdftools.RunOutcome{ExitCode: -1, Err: errors.New("bundle dir existed before run")}
	}
	markdown := "---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: q1\nsubtest: PU\ntype: single_choice\nstatus: draft\n\n### Stem\nSoal.\n![Gambar](assets/figure-p0001-q0001-0001.png)\n"
	files := map[string]string{
		"staging.md":                         markdown,
		"review.json":                        `{"mode":"vision-llm","page_count":1,"questions":[{"status":"draft","stem":"RAHASIA"}]}`,
		"assets/figure-p0001-q0001-0001.png": "figure-bytes",
	}
	for rel, content := range files {
		path := filepath.Join(req.BundleDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return pdftools.RunOutcome{ExitCode: -1, Err: err}
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return pdftools.RunOutcome{ExitCode: -1, Err: err}
		}
	}
	return pdftools.RunOutcome{ExitCode: 0}
}

func (r *recordingPDFRunner) envAt(t *testing.T, index int) map[string]string {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if index >= len(r.envs) {
		t.Fatalf("runner calls = %d, want at least %d", len(r.envs), index+1)
	}
	return r.envs[index]
}

func (r *recordingPDFRunner) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.envs)
}

func waitPDFRouterJob(t *testing.T, router http.Handler, cookie *http.Cookie, jobBase string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var last map[string]any
	for {
		rec := pdfRouterRequest(router, http.MethodGet, jobBase, nil, "", cookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("get job status = %d: %s", rec.Code, rec.Body.String())
		}
		last = decodeJSONMap(t, rec.Body.Bytes())
		status, _ := last["status"].(string)
		if status == "succeeded" {
			return last
		}
		if status == "failed" {
			t.Fatalf("job failed: code=%v message=%v", last["error_code"], last["error_message"])
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish in time: %v", last)
		}
		time.Sleep(15 * time.Millisecond)
	}
}

func decodeJSONMap(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("invalid JSON: %v (%s)", err, data)
	}
	return decoded
}

func errorEnvelopeMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var envelope struct {
		Error map[string]any `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("invalid error envelope: %v (%s)", err, body)
	}
	return envelope.Error
}

func assertSettingsShape(t *testing.T, decoded map[string]any, want map[string]any) {
	t.Helper()
	if len(decoded) != 6 {
		t.Errorf("settings response has %d fields, want exactly 6: %v", len(decoded), decoded)
	}
	for _, key := range []string{"base_url", "model_name", "api_key_set", "configured", "source", "updated_at"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("settings response missing %q: %v", key, decoded)
		}
	}
	for key, expected := range want {
		if decoded[key] != expected {
			t.Errorf("settings[%q] = %v, want %v (full: %v)", key, decoded[key], expected, decoded)
		}
	}
}

func TestPDFToolsRouterSettingsDatabaseOverrideAndWorker(t *testing.T) {
	store, err := pdftools.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newPDFRouterRepo()
	secret := bytes.Repeat([]byte{0x3C}, 32)
	// Env provider is intentionally incomplete/empty: DB settings must be
	// configured before jobs can be created.
	settingsService := pdftools.NewSettingsService(repo, secret, pdfjobs.ProviderConfig{})
	service := pdftools.NewService(repo, store)
	service.SetProviderResolver(settingsService)

	runner := &recordingPDFRunner{}
	worker := pdftools.NewWorker(repo, store, pdftools.WorkerOptions{
		Python: "/usr/bin/python3", Script: "/opt/mahasigma/tools/pdf/pdf_to_question_staging.py",
		Provider:     settingsService.EffectiveProvider,
		PollInterval: 10 * time.Millisecond, ProgressInterval: 5 * time.Millisecond, JobTimeout: 5 * time.Second,
		Runner: runner, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	service.SetNotifier(worker.Notify)
	workerCtx, cancelWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		worker.Run(workerCtx)
	}()
	defer func() {
		cancelWorker()
		<-workerDone
	}()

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
		pdfToolsHandler: handler.NewPDFToolsHandler(service, settingsService, quiet),
	})
	adminCookie := pdfRouterSessionCookie(t, sessions, 1)
	userCookie := pdfRouterSessionCookie(t, sessions, 2)

	const settingsPath = "/v1/admin/pdf-tools/settings"
	const jobsPath = "/v1/admin/pdf-tools/jobs"
	upload := func() *httptest.ResponseRecorder {
		body, contentType := pdfRouterMultipartUpload(t, "Soal.pdf", []byte("%PDF-1.7\n1 0 obj\n"))
		return pdfRouterRequest(router, http.MethodPost, jobsPath, body, contentType, adminCookie)
	}

	// Settings endpoints follow the same admin auth as jobs endpoints.
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, settingsPath, nil, "", nil), http.StatusUnauthorized, "UNAUTHORIZED")
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, settingsPath, nil, "", userCookie), http.StatusForbidden, "FORBIDDEN")
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodPut, settingsPath, []byte(`{}`), "application/json", userCookie), http.StatusForbidden, "FORBIDDEN")

	// 1. Initially no DB row and no env provider: settings readable, unconfigured.
	settingsRec := pdfRouterRequest(router, http.MethodGet, settingsPath, nil, "", adminCookie)
	if settingsRec.Code != http.StatusOK {
		t.Fatalf("initial GET settings = %d: %s", settingsRec.Code, settingsRec.Body.String())
	}
	assertSettingsShape(t, decodeJSONMap(t, settingsRec.Body.Bytes()), map[string]any{
		"base_url": "", "model_name": "", "api_key_set": false, "configured": false, "source": "none", "updated_at": nil,
	})

	// 2. Job creation is blocked without provider config (no row, no directory).
	blockedRec := upload()
	pdfRouterDecodeError(t, blockedRec, http.StatusConflict, "PROVIDER_NOT_CONFIGURED")
	if msg := errorEnvelopeMap(t, blockedRec.Body.Bytes())["message"].(string); !strings.Contains(msg, "Pengaturan PDF Tools") {
		t.Errorf("blocked message = %q, want settings hint", msg)
	}
	if repo.jobCount() != 0 {
		t.Fatalf("blocked upload enqueued %d jobs", repo.jobCount())
	}
	if entries, err := os.ReadDir(store.JobsDir()); err != nil || len(entries) != 0 {
		t.Fatalf("blocked upload created job directories: %v, %v", entries, err)
	}

	// 3. First save without api_key and without env key is rejected clearly.
	noKeyRec := pdfRouterRequest(router, http.MethodPut, settingsPath, []byte(`{"base_url":"https://vision.example.test/v1","model_name":"provider/model-vision"}`), "application/json", adminCookie)
	if noKeyRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("no-key first save = %d: %s", noKeyRec.Code, noKeyRec.Body.String())
	}
	if field := errorEnvelopeMap(t, noKeyRec.Body.Bytes())["details"].([]any)[0].(map[string]any)["field"]; field != "api_key" {
		t.Errorf("no-key first save field = %v, want api_key", field)
	}
	if repo.settingsSnapshot() != nil {
		t.Fatal("rejected first save persisted a settings row")
	}

	// 4. Invalid URL/model are rejected with field-specific validation errors.
	for name, tc := range map[string]struct {
		body  string
		field string
	}{
		"http url":        {`{"base_url":"http://vision.example.test/v1","model_name":"m","api_key":"k"}`, "base_url"},
		"url credentials": {`{"base_url":"https://user:pass@vision.example.test/v1","model_name":"m","api_key":"k"}`, "base_url"},
		"url query":       {`{"base_url":"https://vision.example.test/v1?x=1","model_name":"m","api_key":"k"}`, "base_url"},
		"empty model":     {`{"base_url":"https://vision.example.test/v1","model_name":"   ","api_key":"k"}`, "model_name"},
	} {
		t.Run(name, func(t *testing.T) {
			rec := pdfRouterRequest(router, http.MethodPut, settingsPath, []byte(tc.body), "application/json", adminCookie)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
			}
			errVal := errorEnvelopeMap(t, rec.Body.Bytes())
			if errVal["code"] != "VALIDATION_ERROR" || errVal["details"].([]any)[0].(map[string]any)["field"] != tc.field {
				t.Errorf("error = %v, want VALIDATION_ERROR field %s", errVal, tc.field)
			}
		})
	}

	// 5. Save DB settings with API key.
	const key1 = "db-secret-key-1"
	saveBody := mustMarshal(map[string]string{
		"base_url": " https://vision.example.test/v1/ ", "model_name": " provider/model-vision ", "api_key": key1,
	})
	saveRec := pdfRouterRequest(router, http.MethodPut, settingsPath, []byte(saveBody), "application/json", adminCookie)
	if saveRec.Code != http.StatusOK {
		t.Fatalf("save settings = %d: %s", saveRec.Code, saveRec.Body.String())
	}
	if strings.Contains(saveRec.Body.String(), key1) || strings.Contains(saveRec.Body.String(), "ciphertext") {
		t.Fatalf("save response leaked key material: %s", saveRec.Body.String())
	}
	saved := decodeJSONMap(t, saveRec.Body.Bytes())
	assertSettingsShape(t, saved, map[string]any{
		"base_url": "https://vision.example.test/v1", "model_name": "provider/model-vision",
		"api_key_set": true, "configured": true, "source": "database",
	})
	if saved["updated_at"] == nil {
		t.Error("updated_at must be set after save")
	}
	stored := repo.settingsSnapshot()
	if stored == nil {
		t.Fatal("settings row not persisted")
	}
	if stored.APIKeyCiphertext == "" || stored.APIKeyCiphertext == key1 || strings.Contains(stored.APIKeyCiphertext, key1) {
		t.Fatalf("API key stored without encryption: %q", stored.APIKeyCiphertext)
	}
	if stored.UpdatedBy == nil || *stored.UpdatedBy != 1 {
		t.Errorf("updated_by = %v, want 1", stored.UpdatedBy)
	}
	decrypted, err := pdfjobs.DecryptProviderKey(secret, stored.APIKeyCiphertext)
	if err != nil || decrypted != key1 {
		t.Fatalf("stored ciphertext did not decrypt to saved key: %q, %v", decrypted, err)
	}
	if _, err := pdfjobs.DecryptProviderKey([]byte("different-session-secret-material"), stored.APIKeyCiphertext); !errors.Is(err, pdfjobs.ErrSecretDecrypt) {
		t.Fatalf("ciphertext decrypted with wrong secret: %v", err)
	}
	firstCiphertext := stored.APIKeyCiphertext

	// GET returns the same masked settings.
	settingsRec = pdfRouterRequest(router, http.MethodGet, settingsPath, nil, "", adminCookie)
	assertSettingsShape(t, decodeJSONMap(t, settingsRec.Body.Bytes()), map[string]any{
		"base_url": "https://vision.example.test/v1", "model_name": "provider/model-vision",
		"api_key_set": true, "configured": true, "source": "database",
	})
	if strings.Contains(settingsRec.Body.String(), key1) || strings.Contains(settingsRec.Body.String(), firstCiphertext) {
		t.Fatalf("GET settings leaked key material: %s", settingsRec.Body.String())
	}

	// 6. Job creation now succeeds and the worker receives DB provider settings.
	job1Rec := upload()
	if job1Rec.Code != http.StatusCreated {
		t.Fatalf("job1 upload = %d: %s", job1Rec.Code, job1Rec.Body.String())
	}
	job1ID := int64(decodeJSONMap(t, job1Rec.Body.Bytes())["id"].(float64))
	_ = waitPDFRouterJob(t, router, adminCookie, "/v1/admin/pdf-tools/jobs/"+mustMarshal(job1ID))
	env1 := runner.envAt(t, 0)
	if env1["BASE_URL"] != "https://vision.example.test/v1" || env1["MODEL_NAME"] != "provider/model-vision" || env1["API_KEY"] != key1 {
		t.Fatalf("job1 child env provider = %q/%q/%q", env1["BASE_URL"], env1["MODEL_NAME"], env1["API_KEY"])
	}
	if _, exists := env1["DATABASE_URL"]; exists {
		t.Error("child env leaked DATABASE_URL")
	}

	// 7. Update URL/model without api_key keeps the existing ciphertext.
	keepRec := pdfRouterRequest(router, http.MethodPut, settingsPath,
		[]byte(`{"base_url":"https://vision-2.example.test/v1","model_name":"provider/model-vision-2"}`), "application/json", adminCookie)
	if keepRec.Code != http.StatusOK {
		t.Fatalf("keep-key update = %d: %s", keepRec.Code, keepRec.Body.String())
	}
	keptMeta := decodeJSONMap(t, keepRec.Body.Bytes())
	assertSettingsShape(t, keptMeta, map[string]any{
		"base_url": "https://vision-2.example.test/v1", "model_name": "provider/model-vision-2",
		"api_key_set": true, "configured": true, "source": "database",
	})
	afterKeep := repo.settingsSnapshot()
	if afterKeep.APIKeyCiphertext != firstCiphertext {
		t.Fatal("omitted api_key changed the stored ciphertext")
	}

	// Empty/null api_key also preserves the stored key.
	for _, body := range []string{
		`{"base_url":"https://vision-2.example.test/v1","model_name":"provider/model-vision-2","api_key":""}`,
		`{"base_url":"https://vision-2.example.test/v1","model_name":"provider/model-vision-2","api_key":null}`,
	} {
		rec := pdfRouterRequest(router, http.MethodPut, settingsPath, []byte(body), "application/json", adminCookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("preserve-key update = %d: %s", rec.Code, rec.Body.String())
		}
		if repo.settingsSnapshot().APIKeyCiphertext != firstCiphertext {
			t.Fatal("empty/null api_key changed the stored ciphertext")
		}
	}

	// 8. Next job uses the new URL/model from DB with the preserved key.
	job2Rec := upload()
	if job2Rec.Code != http.StatusCreated {
		t.Fatalf("job2 upload = %d: %s", job2Rec.Code, job2Rec.Body.String())
	}
	job2ID := int64(decodeJSONMap(t, job2Rec.Body.Bytes())["id"].(float64))
	_ = waitPDFRouterJob(t, router, adminCookie, "/v1/admin/pdf-tools/jobs/"+mustMarshal(job2ID))
	env2 := runner.envAt(t, 1)
	if env2["BASE_URL"] != "https://vision-2.example.test/v1" || env2["MODEL_NAME"] != "provider/model-vision-2" || env2["API_KEY"] != key1 {
		t.Fatalf("job2 child env provider = %q/%q/%q", env2["BASE_URL"], env2["MODEL_NAME"], env2["API_KEY"])
	}

	// 9. Saving a new api_key replaces the ciphertext and applies to the next job.
	const key2 = "db-secret-key-2"
	replaceRec := pdfRouterRequest(router, http.MethodPut, settingsPath,
		[]byte(mustMarshal(map[string]string{"base_url": "https://vision-2.example.test/v1", "model_name": "provider/model-vision-2", "api_key": key2})), "application/json", adminCookie)
	if replaceRec.Code != http.StatusOK || strings.Contains(replaceRec.Body.String(), key2) {
		t.Fatalf("replace-key update = %d: %s", replaceRec.Code, replaceRec.Body.String())
	}
	replaced := repo.settingsSnapshot()
	if replaced.APIKeyCiphertext == firstCiphertext {
		t.Fatal("new api_key did not replace the stored ciphertext")
	}
	if decrypted, err := pdfjobs.DecryptProviderKey(secret, replaced.APIKeyCiphertext); err != nil || decrypted != key2 {
		t.Fatalf("new ciphertext did not decrypt to new key: %q, %v", decrypted, err)
	}
	job3Rec := upload()
	if job3Rec.Code != http.StatusCreated {
		t.Fatalf("job3 upload = %d: %s", job3Rec.Code, job3Rec.Body.String())
	}
	job3ID := int64(decodeJSONMap(t, job3Rec.Body.Bytes())["id"].(float64))
	_ = waitPDFRouterJob(t, router, adminCookie, "/v1/admin/pdf-tools/jobs/"+mustMarshal(job3ID))
	env3 := runner.envAt(t, 2)
	if env3["BASE_URL"] != "https://vision-2.example.test/v1" || env3["MODEL_NAME"] != "provider/model-vision-2" || env3["API_KEY"] != key2 {
		t.Fatalf("job3 child env provider = %q/%q/%q", env3["BASE_URL"], env3["MODEL_NAME"], env3["API_KEY"])
	}
	if runner.callCount() != 3 {
		t.Errorf("runner calls = %d, want 3", runner.callCount())
	}

	// 10. A changed SESSION_SECRET makes the stored key unreadable: settings
	// stay answerable (configured=false) and provider resolution fails clearly
	// instead of panicking or silently falling back to env credentials.
	broken := pdftools.NewSettingsService(repo, bytes.Repeat([]byte{0x11}, 32), pdfjobs.ProviderConfig{
		BaseURL: "https://env-fallback.example.test/v1", ModelName: "env-model", APIKey: "env-key",
	})
	brokenMeta, err := broken.Metadata(context.Background())
	if err != nil {
		t.Fatalf("Metadata() with undecryptable key error = %v, want masked metadata", err)
	}
	if brokenMeta.Source != "database" || brokenMeta.APIKeySet || brokenMeta.Configured || brokenMeta.BaseURL != "https://vision-2.example.test/v1" || brokenMeta.ModelName != "provider/model-vision-2" || brokenMeta.UpdatedAt == nil {
		t.Errorf("broken-secret metadata = %+v", brokenMeta)
	}
	if _, err := broken.EffectiveProvider(context.Background()); !errors.Is(err, pdfjobs.ErrProviderKeyUnreadable) {
		t.Errorf("broken-secret EffectiveProvider() error = %v, want ErrProviderKeyUnreadable", err)
	}
}
