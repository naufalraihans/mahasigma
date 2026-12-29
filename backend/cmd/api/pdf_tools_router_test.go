package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/handler"
	"mahasigma/backend/internal/pdfjobs"
	"mahasigma/backend/internal/pdftools"
	"mahasigma/backend/internal/repository"

	"github.com/alexedwards/scs/v2"
)

// pdfRouterRepo is a small in-memory pdfjobs.Repository for router-level tests
// that exercises the real service, worker, private store, and generated
// OpenAPI handlers without PostgreSQL or Python.
type pdfRouterRepo struct {
	mu             sync.Mutex
	nextID         int64
	jobs           map[int64]*entity.PDFJob
	settings       *entity.PDFToolSettings
	settingsWrites int
}

func (r *pdfRouterRepo) GetSettings(ctx context.Context) (entity.PDFToolSettings, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFToolSettings{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.settings == nil {
		return entity.PDFToolSettings{}, pdfjobs.ErrSettingsNotFound
	}
	return *r.settings, nil
}

func (r *pdfRouterRepo) UpsertSettings(ctx context.Context, baseURL, modelName, apiKeyCiphertext string, updatedBy *int64) (entity.PDFToolSettings, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFToolSettings{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.settingsWrites++
	saved := entity.PDFToolSettings{
		BaseURL: baseURL, ModelName: modelName, APIKeyCiphertext: apiKeyCiphertext,
		UpdatedBy: updatedBy, UpdatedAt: time.Now(),
	}
	r.settings = &saved
	return saved, nil
}

func (r *pdfRouterRepo) settingsWriteCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.settingsWrites
}

func (r *pdfRouterRepo) settingsSnapshot() *entity.PDFToolSettings {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.settings == nil {
		return nil
	}
	copied := *r.settings
	return &copied
}

func (r *pdfRouterRepo) jobCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.jobs)
}

func newPDFRouterRepo() *pdfRouterRepo {
	return &pdfRouterRepo{jobs: make(map[int64]*entity.PDFJob)}
}

func pdfRouterCloneString(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func pdfRouterCloneInt(value *int) *int {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func pdfRouterCloneJob(job *entity.PDFJob) entity.PDFJob {
	cloned := *job
	cloned.ProgressStage = pdfRouterCloneString(job.ProgressStage)
	cloned.ProgressCurrent = pdfRouterCloneInt(job.ProgressCurrent)
	cloned.ProgressTotal = pdfRouterCloneInt(job.ProgressTotal)
	cloned.ProgressMessage = pdfRouterCloneString(job.ProgressMessage)
	cloned.Markdown = pdfRouterCloneString(job.Markdown)
	cloned.ErrorCode = pdfRouterCloneString(job.ErrorCode)
	cloned.ErrorMessage = pdfRouterCloneString(job.ErrorMessage)
	cloned.ResultSummary = append(json.RawMessage(nil), job.ResultSummary...)
	if job.StartedAt != nil {
		value := *job.StartedAt
		cloned.StartedAt = &value
	}
	if job.FinishedAt != nil {
		value := *job.FinishedAt
		cloned.FinishedAt = &value
	}
	return cloned
}

func (r *pdfRouterRepo) CreateQueued(ctx context.Context, createdBy *int64, filename string, prepare func(id int64) error) (entity.PDFJob, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFJob{}, err
	}
	r.mu.Lock()
	r.nextID++
	id := r.nextID
	now := time.Now()
	job := &entity.PDFJob{
		ID: id, CreatedBy: createdBy, OriginalFilename: filename, Status: entity.PDFJobStatusQueued,
		ProgressStage:   pdfRouterCloneString(pdfRouterString("queued")),
		ProgressCurrent: pdfRouterInt(0), ProgressTotal: pdfRouterInt(0),
		CreatedAt: now, UpdatedAt: now,
	}
	r.mu.Unlock()
	if prepare != nil {
		if err := prepare(id); err != nil {
			return entity.PDFJob{}, err
		}
	}
	r.mu.Lock()
	r.jobs[id] = job
	r.mu.Unlock()
	return pdfRouterCloneJob(job), nil
}

func pdfRouterString(value string) *string { return &value }
func pdfRouterInt(value int) *int          { return &value }

func (r *pdfRouterRepo) List(ctx context.Context, limit int, offset int64) ([]entity.PDFJob, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	all := make([]*entity.PDFJob, 0, len(r.jobs))
	for _, job := range r.jobs {
		all = append(all, job)
	}
	sort.Slice(all, func(i, j int) bool {
		if !all[i].CreatedAt.Equal(all[j].CreatedAt) {
			return all[i].CreatedAt.After(all[j].CreatedAt)
		}
		return all[i].ID > all[j].ID
	})
	total := len(all)
	start := int(min(offset, int64(total)))
	end := min(start+limit, total)
	jobs := make([]entity.PDFJob, 0, end-start)
	for _, job := range all[start:end] {
		light := pdfRouterCloneJob(job)
		light.Markdown = nil
		light.ResultSummary = nil
		jobs = append(jobs, light)
	}
	return jobs, total, nil
}

func (r *pdfRouterRepo) Get(ctx context.Context, id int64) (entity.PDFJob, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFJob{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return entity.PDFJob{}, pdfjobs.ErrJobNotFound
	}
	return pdfRouterCloneJob(job), nil
}

func (r *pdfRouterRepo) UpdateMarkdown(ctx context.Context, id int64, markdown string) (entity.PDFJob, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFJob{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return entity.PDFJob{}, pdfjobs.ErrJobNotFound
	}
	if job.Status != entity.PDFJobStatusSucceeded {
		return entity.PDFJob{}, pdfjobs.ErrJobConflict
	}
	job.Markdown = pdfRouterString(markdown)
	job.UpdatedAt = time.Now()
	return pdfRouterCloneJob(job), nil
}

func (r *pdfRouterRepo) DeleteTerminal(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return pdfjobs.ErrJobNotFound
	}
	if job.Status != entity.PDFJobStatusSucceeded && job.Status != entity.PDFJobStatusFailed {
		return pdfjobs.ErrJobConflict
	}
	delete(r.jobs, id)
	return nil
}

func (r *pdfRouterRepo) ClaimNextQueued(ctx context.Context) (entity.PDFJob, bool, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFJob{}, false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var next *entity.PDFJob
	for _, job := range r.jobs {
		if job.Status != entity.PDFJobStatusQueued {
			continue
		}
		if next == nil || job.CreatedAt.Before(next.CreatedAt) || (job.CreatedAt.Equal(next.CreatedAt) && job.ID < next.ID) {
			next = job
		}
	}
	if next == nil {
		return entity.PDFJob{}, false, nil
	}
	now := time.Now()
	next.Status = entity.PDFJobStatusRunning
	next.StartedAt = &now
	next.UpdatedAt = now
	next.ProgressStage = pdfRouterString("starting")
	next.ProgressCurrent = pdfRouterInt(0)
	next.ProgressTotal = pdfRouterInt(0)
	next.ProgressMessage = nil
	next.ErrorCode = nil
	next.ErrorMessage = nil
	return pdfRouterCloneJob(next), true, nil
}

func (r *pdfRouterRepo) Heartbeat(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if job, ok := r.jobs[id]; ok && job.Status == entity.PDFJobStatusRunning {
		job.UpdatedAt = time.Now()
	}
	return nil
}

func (r *pdfRouterRepo) UpdateProgress(ctx context.Context, id int64, stage string, current, total int, message *string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok || job.Status != entity.PDFJobStatusRunning {
		return nil
	}
	job.ProgressStage = pdfRouterString(stage)
	job.ProgressCurrent = pdfRouterInt(current)
	job.ProgressTotal = pdfRouterInt(total)
	job.ProgressMessage = pdfRouterCloneString(message)
	job.UpdatedAt = time.Now()
	return nil
}

func (r *pdfRouterRepo) CompleteJob(ctx context.Context, id int64, markdown string, summary []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok || job.Status != entity.PDFJobStatusRunning {
		return pdfjobs.ErrJobConflict
	}
	now := time.Now()
	job.Status = entity.PDFJobStatusSucceeded
	job.Markdown = pdfRouterString(markdown)
	job.ResultSummary = append(json.RawMessage(nil), summary...)
	job.ProgressStage = pdfRouterString("completed")
	job.ProgressMessage = nil
	job.ErrorCode = nil
	job.ErrorMessage = nil
	job.FinishedAt = &now
	job.UpdatedAt = now
	return nil
}

func (r *pdfRouterRepo) FailJob(ctx context.Context, id int64, code, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok || job.Status != entity.PDFJobStatusRunning {
		return pdfjobs.ErrJobConflict
	}
	now := time.Now()
	job.Status = entity.PDFJobStatusFailed
	job.ErrorCode = pdfRouterString(code)
	job.ErrorMessage = pdfRouterString(message)
	job.ProgressStage = pdfRouterString("failed")
	job.ProgressMessage = nil
	job.FinishedAt = &now
	job.UpdatedAt = now
	return nil
}

func (r *pdfRouterRepo) MarkInterrupted(ctx context.Context, updatedBefore time.Time) ([]int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]int64, 0)
	for id, job := range r.jobs {
		if job.Status != entity.PDFJobStatusRunning || !job.UpdatedAt.Before(updatedBefore) {
			continue
		}
		now := time.Now()
		job.Status = entity.PDFJobStatusFailed
		job.ErrorCode = pdfRouterString(pdftools.ErrorCodeInterrupted)
		job.ErrorMessage = pdfRouterString("Pemrosesan terhenti karena server dimulai ulang")
		job.ProgressStage = pdfRouterString("failed")
		job.ProgressMessage = nil
		job.FinishedAt = &now
		job.UpdatedAt = now
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

type pdfRouterRunner struct {
	run func(ctx context.Context, req pdftools.RunRequest) pdftools.RunOutcome
}

func (r *pdfRouterRunner) Run(ctx context.Context, req pdftools.RunRequest) pdftools.RunOutcome {
	return r.run(ctx, req)
}

// pdfRouterAuthService embeds the AuthService interface (unused methods panic
// if called) and implements only UserByID, which RequireAuth uses.
type pdfRouterAuthService struct {
	handler.AuthService
	users map[int64]entity.User
}

func (s pdfRouterAuthService) UserByID(_ context.Context, id int64) (entity.User, error) {
	user, ok := s.users[id]
	if !ok {
		return entity.User{}, repository.ErrAuthNotFound
	}
	return user, nil
}

func pdfRouterSessionCookie(t *testing.T, sessions *scs.SessionManager, userID int64) *http.Cookie {
	t.Helper()
	ctx, err := sessions.Load(context.Background(), "")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	sessions.Put(ctx, "userID", userID)
	token, _, err := sessions.Commit(ctx)
	if err != nil {
		t.Fatalf("commit session: %v", err)
	}
	return &http.Cookie{Name: sessions.Cookie.Name, Value: token}
}

func pdfRouterMultipartUpload(t *testing.T, filename string, content []byte) ([]byte, string) {
	t.Helper()
	var buffer bytes.Buffer
	writer := multipart.NewWriter(&buffer)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, filename))
	header.Set("Content-Type", "application/pdf")
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes(), writer.FormDataContentType()
}

func pdfRouterRequest(router http.Handler, method, target string, body []byte, contentType string, cookie *http.Cookie) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, bytes.NewReader(body))
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func pdfRouterTestUsers() map[int64]entity.User {
	verified := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return map[int64]entity.User{
		1: {ID: 1, Email: "admin@example.test", Role: "admin", IsActive: true, EmailVerifiedAt: &verified},
		2: {ID: 2, Email: "user@example.test", Role: "user", IsActive: true, EmailVerifiedAt: &verified},
		3: {ID: 3, Email: "pending-admin@example.test", Role: "admin", IsActive: true},
	}
}

func pdfRouterDecodeError(t *testing.T, recorder *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if recorder.Code != status {
		t.Fatalf("status = %d, want %d (body: %s)", recorder.Code, status, recorder.Body.String())
	}
	var envelope handler.ErrorResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("invalid error envelope: %v (%s)", err, recorder.Body.String())
	}
	if envelope.Error.Code != code {
		t.Fatalf("error code = %q, want %q (body: %s)", envelope.Error.Code, code, recorder.Body.String())
	}
}

func TestPDFToolsRouterEndToEndWithWorkerAndAuth(t *testing.T) {
	store, err := pdftools.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newPDFRouterRepo()
	service := pdftools.NewService(repo, store)
	// No database settings row: env fallback provider config is used.
	settingsService := pdftools.NewSettingsService(repo, bytes.Repeat([]byte{0x5A}, 32), pdfjobs.ProviderConfig{
		BaseURL: "https://vision.example.test/v1", ModelName: "provider/model-vision", APIKey: "router-test-secret-key",
	})
	service.SetProviderResolver(settingsService)

	const figureName = "figure-p0001-q0001-0001.png"
	const previewName = "page-0001.png"
	markdown := "---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: q1\nsubtest: PU\ntype: single_choice\nstatus: draft\n\n### Stem\nSoal.\n![Gambar](assets/" + figureName + ")\n"
	review := `{"mode":"vision-llm","page_count":2,"provider":{"model":"provider/model-vision"},` +
		`"questions":[{"key":"q1","status":"draft","stem":"RAHASIA-STEM","image_associations":[{"file":"assets/` + figureName + `"}]}],` +
		`"diagnostics":[],"dropped_questions":[],"failed_chunks":[],"unassigned_figures":[],"page_previews":[]}`

	runner := &pdfRouterRunner{run: func(ctx context.Context, req pdftools.RunRequest) pdftools.RunOutcome {
		if _, statErr := os.Stat(req.BundleDir); !errors.Is(statErr, os.ErrNotExist) {
			return pdftools.RunOutcome{ExitCode: -1, Err: errors.New("bundle dir existed before start")}
		}
		progress := `{"stage":"vision_extract","current":1,"total":2,"message":"Halaman 1"}`
		if writeErr := os.WriteFile(req.ProgressPath, []byte(progress), 0o600); writeErr != nil {
			return pdftools.RunOutcome{ExitCode: -1, Err: writeErr}
		}
		time.Sleep(15 * time.Millisecond)
		files := map[string]string{
			"staging.md":            markdown,
			"review.json":           review,
			"README.md":             "readme",
			"assets/" + figureName:  "figure-png-bytes",
			"assets/" + previewName: "preview-png-bytes",
		}
		for rel, content := range files {
			path := filepath.Join(req.BundleDir, filepath.FromSlash(rel))
			if mkErr := os.MkdirAll(filepath.Dir(path), 0o700); mkErr != nil {
				return pdftools.RunOutcome{ExitCode: -1, Err: mkErr}
			}
			if writeErr := os.WriteFile(path, []byte(content), 0o600); writeErr != nil {
				return pdftools.RunOutcome{ExitCode: -1, Err: writeErr}
			}
		}
		_, _ = io.WriteString(req.Output, "Staging vision lokal dibuat\n")
		return pdftools.RunOutcome{ExitCode: 0}
	}}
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
	var stopOnce sync.Once
	stopWorker := func() {
		stopOnce.Do(func() {
			cancelWorker()
			<-workerDone
		})
	}
	defer stopWorker()

	sessions := scs.New()
	sessions.ErrorFunc = func(w http.ResponseWriter, _ *http.Request, _ error) {
		w.WriteHeader(http.StatusInternalServerError)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	authHandler := handler.NewAuthHandler(pdfRouterAuthService{users: pdfRouterTestUsers()}, sessions, nil)
	pdfHandler := handler.NewPDFToolsHandler(service, settingsService, quiet)
	router := buildRouter(routerDeps{
		logger:          quiet,
		pinger:          routerPinger{},
		allowedOrigins:  []string{"http://localhost:5173"},
		authHandlers:    []*handler.AuthHandler{authHandler},
		profileHandler:  handler.NewProfileHandler(nil, sessions),
		sessions:        sessions,
		pdfToolsHandler: pdfHandler,
	})
	adminCookie := pdfRouterSessionCookie(t, sessions, 1)
	userCookie := pdfRouterSessionCookie(t, sessions, 2)
	pendingAdminCookie := pdfRouterSessionCookie(t, sessions, 3)

	const jobsPath = "/v1/admin/pdf-tools/jobs"

	// Auth guards are enforced by the existing RequireAuth + RequireAdmin chain.
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobsPath, nil, "", nil), http.StatusUnauthorized, "UNAUTHORIZED")
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobsPath, nil, "", userCookie), http.StatusForbidden, "FORBIDDEN")
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobsPath, nil, "", pendingAdminCookie), http.StatusForbidden, "FORBIDDEN")

	// Env fallback (no database row): settings show source=env and never leak the key.
	envSettingsRec := pdfRouterRequest(router, http.MethodGet, "/v1/admin/pdf-tools/settings", nil, "", adminCookie)
	if envSettingsRec.Code != http.StatusOK {
		t.Fatalf("env settings status = %d: %s", envSettingsRec.Code, envSettingsRec.Body.String())
	}
	assertSettingsShape(t, decodeJSONMap(t, envSettingsRec.Body.Bytes()), map[string]any{
		"base_url": "https://vision.example.test/v1", "model_name": "provider/model-vision",
		"api_key_set": true, "configured": true, "source": "env", "updated_at": nil,
	})
	if strings.Contains(envSettingsRec.Body.String(), "router-test-secret-key") {
		t.Fatal("env settings response leaked API key")
	}

	// Upload -> queued job -> worker processes in background.
	uploadBody, uploadType := pdfRouterMultipartUpload(t, "Soal Ujian.pdf", []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"))
	uploadRec := pdfRouterRequest(router, http.MethodPost, jobsPath, uploadBody, uploadType, adminCookie)
	if uploadRec.Code != http.StatusCreated {
		t.Fatalf("upload status = %d, want 201 (body: %s)", uploadRec.Code, uploadRec.Body.String())
	}
	var created struct {
		ID               int64  `json:"id"`
		Status           string `json:"status"`
		OriginalFilename string `json:"original_filename"`
		Stage            string `json:"stage"`
	}
	if err := json.Unmarshal(uploadRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID <= 0 || created.Status != "queued" || created.OriginalFilename != "Soal Ujian.pdf" || created.Stage != "queued" {
		t.Fatalf("created job = %+v (body: %s)", created, uploadRec.Body.String())
	}
	jobBase := fmt.Sprintf("%s/%d", jobsPath, created.ID)

	var detail struct {
		ID            int64          `json:"id"`
		Status        string         `json:"status"`
		Stage         *string        `json:"stage"`
		Markdown      *string        `json:"markdown"`
		MarkdownBytes int            `json:"markdown_bytes"`
		ResultSummary map[string]any `json:"result_summary"`
		Assets        []struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
			Mime string `json:"mime"`
			URL  string `json:"url"`
		} `json:"assets"`
		ErrorMessage *string `json:"error_message"`
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		rec := pdfRouterRequest(router, http.MethodGet, jobBase, nil, "", adminCookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("get job status = %d: %s", rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &detail); err != nil {
			t.Fatalf("decode detail: %v (%s)", err, rec.Body.String())
		}
		if detail.Status == "succeeded" || detail.Status == "failed" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("job did not finish in time: %+v", detail)
		}
		time.Sleep(15 * time.Millisecond)
	}
	if detail.Status != "succeeded" {
		t.Fatalf("job status = %q, error = %v", detail.Status, detail.ErrorMessage)
	}
	if detail.Markdown == nil || *detail.Markdown != markdown || detail.MarkdownBytes != len(markdown) {
		t.Fatalf("detail markdown mismatch: bytes=%d", detail.MarkdownBytes)
	}
	if detail.Stage == nil || *detail.Stage != "completed" {
		t.Fatalf("detail stage = %v, want completed", detail.Stage)
	}
	if detail.ResultSummary["questions_total"] != float64(1) || detail.ResultSummary["figures"] != float64(1) {
		t.Fatalf("result_summary = %v", detail.ResultSummary)
	}
	if strings.Contains(mustMarshal(detail.ResultSummary), "RAHASIA-STEM") {
		t.Fatalf("result_summary leaked question content")
	}
	if len(detail.Assets) != 2 || detail.Assets[0].Name != figureName || detail.Assets[0].Kind != "figure" || detail.Assets[0].Mime != "image/png" || detail.Assets[1].Name != previewName || detail.Assets[1].Kind != "preview" {
		t.Fatalf("assets = %+v", detail.Assets)
	}
	if detail.Assets[0].URL != jobBase+"/assets/"+figureName {
		t.Errorf("asset URL = %q", detail.Assets[0].URL)
	}
	// Source PDF is removed after success; bundle assets stay for serving.
	if _, err := os.Lstat(store.SourcePath(created.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("source.pdf still exists after success: %v", err)
	}
	if _, err := os.Stat(filepath.Join(store.AssetsDir(created.ID), figureName)); err != nil {
		t.Errorf("bundle asset missing after success: %v", err)
	}

	// Asset endpoint: admin only, private headers, only real safe assets.
	assetRec := pdfRouterRequest(router, http.MethodGet, jobBase+"/assets/"+figureName, nil, "", adminCookie)
	if assetRec.Code != http.StatusOK || assetRec.Body.String() != "figure-png-bytes" {
		t.Fatalf("asset response = %d %q", assetRec.Code, assetRec.Body.String())
	}
	for key, want := range map[string]string{
		"Content-Type":           "image/png",
		"Cache-Control":          "private, no-store",
		"X-Content-Type-Options": "nosniff",
		"Content-Length":         fmt.Sprint(len("figure-png-bytes")),
	} {
		if got := assetRec.Header().Get(key); got != want {
			t.Errorf("asset %s = %q, want %q", key, got, want)
		}
	}
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobBase+"/assets/"+figureName, nil, "", nil), http.StatusUnauthorized, "UNAUTHORIZED")
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobBase+"/assets/"+figureName, nil, "", userCookie), http.StatusForbidden, "FORBIDDEN")
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobBase+"/assets/a..b.png", nil, "", adminCookie), http.StatusNotFound, "NOT_FOUND")
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobBase+"/assets/missing.png", nil, "", adminCookie), http.StatusNotFound, "NOT_FOUND")
	if rec := pdfRouterRequest(router, http.MethodGet, jobBase+"/assets/"+previewName, nil, "", adminCookie); rec.Code != http.StatusOK || rec.Body.String() != "preview-png-bytes" {
		t.Errorf("preview asset response = %d %q", rec.Code, rec.Body.String())
	}

	// Download: importer ZIP with questions.md + only referenced figure/ image.
	assertZip := func(rec *httptest.ResponseRecorder, expectedMarkdown string) {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("download status = %d: %s", rec.Code, rec.Body.String())
		}
		headers := map[string]string{
			"Content-Type":           "application/zip",
			"Cache-Control":          "no-store",
			"X-Content-Type-Options": "nosniff",
			"Content-Disposition":    fmt.Sprintf(`attachment; filename="pdf-soal-%d.zip"`, created.ID),
			"Content-Length":         fmt.Sprint(rec.Body.Len()),
		}
		for key, want := range headers {
			if got := rec.Header().Get(key); got != want {
				t.Errorf("download %s = %q, want %q", key, got, want)
			}
		}
		reader, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
		if err != nil {
			t.Fatalf("download is not a valid ZIP: %v", err)
		}
		entries := make(map[string]string, len(reader.File))
		for _, file := range reader.File {
			handle, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			content, err := io.ReadAll(handle)
			_ = handle.Close()
			if err != nil {
				t.Fatal(err)
			}
			entries[file.Name] = string(content)
		}
		if len(entries) != 2 {
			t.Fatalf("ZIP entries = %v, want questions.md + referenced figure only", entries)
		}
		if entries["questions.md"] != expectedMarkdown {
			t.Errorf("ZIP questions.md does not match current markdown")
		}
		if entries["figure/"+figureName] != "figure-png-bytes" {
			t.Errorf("ZIP figure content = %q", entries["figure/"+figureName])
		}
		for _, forbidden := range []string{"figure/" + previewName, "assets/" + figureName, "README.md", "review.json", "staging.md"} {
			if _, exists := entries[forbidden]; exists {
				t.Errorf("ZIP must not contain %q", forbidden)
			}
		}
	}
	downloadRec := pdfRouterRequest(router, http.MethodGet, jobBase+"/download", nil, "", adminCookie)
	assertZip(downloadRec, markdown)
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobBase+"/download", nil, "", nil), http.StatusUnauthorized, "UNAUTHORIZED")
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobBase+"/download", nil, "", userCookie), http.StatusForbidden, "FORBIDDEN")

	// Markdown edit -> detail and download reflect the edited content.
	editedMarkdown := strings.Replace(markdown, "Soal.", "Soal diperbarui.", 1)
	editRec := pdfRouterRequest(router, http.MethodPut, jobBase+"/markdown", []byte(mustMarshal(map[string]string{"markdown": editedMarkdown})), "application/json", adminCookie)
	if editRec.Code != http.StatusOK {
		t.Fatalf("edit markdown status = %d: %s", editRec.Code, editRec.Body.String())
	}
	if err := json.Unmarshal(editRec.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Markdown == nil || *detail.Markdown != editedMarkdown || detail.MarkdownBytes != len(editedMarkdown) {
		t.Fatalf("edited detail = bytes %d, markdown match %v", detail.MarkdownBytes, detail.Markdown != nil && *detail.Markdown == editedMarkdown)
	}
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodPut, jobBase+"/markdown", []byte(`{"markdown":"x","extra":1}`), "application/json", adminCookie), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	assertZip(pdfRouterRequest(router, http.MethodGet, jobBase+"/download", nil, "", adminCookie), editedMarkdown)

	// Referencing a missing asset makes ZIP export fail with a clear 422.
	missingRefMarkdown := editedMarkdown + "\n![Hilang](assets/figure-missing.png)\n"
	if rec := pdfRouterRequest(router, http.MethodPut, jobBase+"/markdown", []byte(mustMarshal(map[string]string{"markdown": missingRefMarkdown})), "application/json", adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("edit to missing asset ref status = %d: %s", rec.Code, rec.Body.String())
	}
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobBase+"/download", nil, "", adminCookie), http.StatusUnprocessableEntity, "ASSET_MISSING")
	if rec := pdfRouterRequest(router, http.MethodPut, jobBase+"/markdown", []byte(mustMarshal(map[string]string{"markdown": editedMarkdown})), "application/json", adminCookie); rec.Code != http.StatusOK {
		t.Fatalf("restore markdown status = %d: %s", rec.Code, rec.Body.String())
	}

	// Stop the worker so a newly uploaded job stays queued; active jobs cannot
	// be deleted, terminal jobs delete their row and private directory.
	stopWorker()
	activeBody, activeType := pdfRouterMultipartUpload(t, "aktif.pdf", []byte("%PDF-1.7\n"))
	activeRec := pdfRouterRequest(router, http.MethodPost, jobsPath, activeBody, activeType, adminCookie)
	if activeRec.Code != http.StatusCreated {
		t.Fatalf("second upload status = %d: %s", activeRec.Code, activeRec.Body.String())
	}
	var active struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(activeRec.Body.Bytes(), &active); err != nil {
		t.Fatal(err)
	}
	activeBase := fmt.Sprintf("%s/%d", jobsPath, active.ID)
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodDelete, activeBase, nil, "", adminCookie), http.StatusConflict, "JOB_ACTIVE")
	if _, err := os.Stat(store.JobDir(active.ID)); err != nil {
		t.Errorf("active job directory removed by rejected delete: %v", err)
	}

	listRec := pdfRouterRequest(router, http.MethodGet, jobsPath, nil, "", adminCookie)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", listRec.Code, listRec.Body.String())
	}
	var list struct {
		Data []map[string]any `json:"data"`
		Meta map[string]any   `json:"meta"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Meta["total"] != float64(2) || len(list.Data) != 2 {
		t.Fatalf("list = %+v", list)
	}
	if list.Data[0]["id"] != float64(active.ID) || list.Data[0]["status"] != "queued" {
		t.Errorf("newest list item = %v", list.Data[0])
	}
	if _, exists := list.Data[0]["markdown"]; exists {
		t.Error("list items must not include markdown")
	}

	deleteRec := pdfRouterRequest(router, http.MethodDelete, jobBase, nil, "", adminCookie)
	if deleteRec.Code != http.StatusNoContent || deleteRec.Body.Len() != 0 {
		t.Fatalf("delete status = %d body=%q, want 204 empty", deleteRec.Code, deleteRec.Body.String())
	}
	if _, err := os.Lstat(store.JobDir(created.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("job directory still exists after delete: %v", err)
	}
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodGet, jobBase, nil, "", adminCookie), http.StatusNotFound, "NOT_FOUND")
	pdfRouterDecodeError(t, pdfRouterRequest(router, http.MethodDelete, jobBase, nil, "", adminCookie), http.StatusNotFound, "NOT_FOUND")
}

func TestPDFToolsRouterCORSCredentialedDownloadAndAssets(t *testing.T) {
	store, err := pdftools.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const jobID = int64(7)
	const assetName = "figure-p0001-q0001-0001.png"
	assetsDir := store.AssetsDir(jobID)
	if err := os.MkdirAll(assetsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assetsDir, assetName), []byte("figure-png-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	markdown := "![Gambar](assets/" + assetName + ")\n"
	repo := newPDFRouterRepo()
	repo.jobs[jobID] = &entity.PDFJob{ID: jobID, Status: entity.PDFJobStatusSucceeded, Markdown: &markdown}

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	sessions := scs.New()
	sessions.ErrorFunc = func(w http.ResponseWriter, _ *http.Request, _ error) {
		w.WriteHeader(http.StatusInternalServerError)
	}
	authHandler := handler.NewAuthHandler(pdfRouterAuthService{users: pdfRouterTestUsers()}, sessions, nil)
	pdfService := pdftools.NewService(repo, store)
	settingsService := pdftools.NewSettingsService(repo, bytes.Repeat([]byte{0x5A}, 32), pdfjobs.ProviderConfig{})
	router := buildRouter(routerDeps{
		logger:          quiet,
		pinger:          routerPinger{},
		allowedOrigins:  []string{"https://admin.mahasigma.cloud", "https://mahasigma.cloud"},
		authHandlers:    []*handler.AuthHandler{authHandler},
		profileHandler:  handler.NewProfileHandler(nil, sessions),
		sessions:        sessions,
		pdfToolsHandler: handler.NewPDFToolsHandler(pdfService, settingsService, quiet),
	})
	adminCookie := pdfRouterSessionCookie(t, sessions, 1)
	jobBase := fmt.Sprintf("/v1/admin/pdf-tools/jobs/%d", jobID)
	paths := []string{jobBase + "/download", jobBase + "/assets/" + assetName}

	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			preReq := httptest.NewRequest(http.MethodOptions, path, nil)
			preReq.Header.Set("Origin", "https://admin.mahasigma.cloud")
			preReq.Header.Set("Access-Control-Request-Method", http.MethodGet)
			preReq.Header.Set("Access-Control-Request-Headers", "content-type, authorization")
			preRec := httptest.NewRecorder()
			router.ServeHTTP(preRec, preReq)
			if preRec.Code != http.StatusNoContent {
				t.Fatalf("preflight status = %d, want 204 (body: %s)", preRec.Code, preRec.Body.String())
			}
			if got := preRec.Header().Get("Access-Control-Allow-Origin"); got != "https://admin.mahasigma.cloud" {
				t.Errorf("preflight allow origin = %q", got)
			}
			if got := preRec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
				t.Errorf("preflight allow credentials = %q", got)
			}
			if got := preRec.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, "GET") || !strings.Contains(got, "OPTIONS") {
				t.Errorf("preflight allow methods = %q", got)
			}
			if got := preRec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Content-Type") || !strings.Contains(got, "Authorization") {
				t.Errorf("preflight allow headers = %q", got)
			}

			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("Origin", "https://admin.mahasigma.cloud")
			req.AddCookie(adminCookie)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://admin.mahasigma.cloud" {
				t.Errorf("GET allow origin = %q", got)
			}
			if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
				t.Errorf("GET allow credentials = %q", got)
			}
			expose := rec.Header().Get("Access-Control-Expose-Headers")
			if !strings.Contains(expose, "Content-Disposition") || !strings.Contains(expose, "Content-Length") {
				t.Errorf("GET expose headers = %q", expose)
			}
			if strings.HasSuffix(path, "/download") && rec.Header().Get("Content-Disposition") != `attachment; filename="pdf-soal-7.zip"` {
				t.Errorf("GET Content-Disposition = %q", rec.Header().Get("Content-Disposition"))
			}

			for _, origin := range []string{"https://evil.example", "*"} {
				badPre := httptest.NewRequest(http.MethodOptions, path, nil)
				badPre.Header.Set("Origin", origin)
				badPre.Header.Set("Access-Control-Request-Method", http.MethodGet)
				badPreRec := httptest.NewRecorder()
				router.ServeHTTP(badPreRec, badPre)
				if badPreRec.Header().Get("Access-Control-Allow-Origin") != "" {
					t.Errorf("origin %q got reflected on preflight: %q", origin, badPreRec.Header().Get("Access-Control-Allow-Origin"))
				}

				badGet := httptest.NewRequest(http.MethodGet, path, nil)
				badGet.Header.Set("Origin", origin)
				badGet.AddCookie(adminCookie)
				badGetRec := httptest.NewRecorder()
				router.ServeHTTP(badGetRec, badGet)
				if badGetRec.Header().Get("Access-Control-Allow-Origin") != "" {
					t.Errorf("origin %q got reflected on GET: %q", origin, badGetRec.Header().Get("Access-Control-Allow-Origin"))
				}
			}
		})
	}
}

func mustMarshal(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func TestPDFToolsRouterDisabledReturns503AfterAuth(t *testing.T) {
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
		pdfToolsHandler: handler.NewPDFToolsHandler(nil, nil, quiet),
	})
	adminCookie := pdfRouterSessionCookie(t, sessions, 1)
	userCookie := pdfRouterSessionCookie(t, sessions, 2)

	const base = "/v1/admin/pdf-tools/jobs"
	requests := []struct{ method, target string }{
		{http.MethodPost, base},
		{http.MethodGet, base},
		{http.MethodGet, base + "/1"},
		{http.MethodPut, base + "/1/markdown"},
		{http.MethodGet, base + "/1/download"},
		{http.MethodDelete, base + "/1"},
		{http.MethodGet, base + "/1/assets/page-0001.png"},
		{http.MethodGet, "/v1/admin/pdf-tools/settings"},
		{http.MethodPut, "/v1/admin/pdf-tools/settings"},
		{http.MethodPost, "/v1/admin/pdf-tools/settings/test"},
	}
	for _, item := range requests {
		t.Run(item.method+" "+item.target, func(t *testing.T) {
			pdfRouterDecodeError(t, pdfRouterRequest(router, item.method, item.target, nil, "", nil), http.StatusUnauthorized, "UNAUTHORIZED")
			pdfRouterDecodeError(t, pdfRouterRequest(router, item.method, item.target, nil, "", userCookie), http.StatusForbidden, "FORBIDDEN")
			pdfRouterDecodeError(t, pdfRouterRequest(router, item.method, item.target, nil, "", adminCookie), http.StatusServiceUnavailable, "PDF_TOOLS_UNAVAILABLE")
		})
	}
}
