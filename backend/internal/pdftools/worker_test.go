package pdftools

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"mahasigma/backend/internal/pdfjobs"
)

type fakeRunner struct {
	mu       sync.Mutex
	requests []RunRequest
	run      func(ctx context.Context, req RunRequest) RunOutcome
}

func (f *fakeRunner) Run(ctx context.Context, req RunRequest) RunOutcome {
	f.mu.Lock()
	f.requests = append(f.requests, req)
	fn := f.run
	f.mu.Unlock()
	if fn == nil {
		return RunOutcome{ExitCode: 0}
	}
	return fn(ctx, req)
}

func (f *fakeRunner) requestCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakeRunner) lastRequest(t *testing.T) RunRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("runner was never called")
	}
	return f.requests[len(f.requests)-1]
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testWorkerOptions(runner Runner) WorkerOptions {
	return WorkerOptions{
		Python:           "/usr/bin/python3",
		Script:           "/opt/mahasigma/tools/pdf/pdf_to_question_staging.py",
		BaseURL:          "https://vision.example.test/v1",
		ModelName:        "provider/model-vision",
		APIKey:           "super-secret-api-key-123",
		PollInterval:     10 * time.Millisecond,
		ProgressInterval: 5 * time.Millisecond,
		JobTimeout:       5 * time.Second,
		Runner:           runner,
		Logger:           quietLogger(),
	}
}

func writeJSONProgress(t *testing.T, path string, progress Progress) {
	t.Helper()
	if err := os.WriteFile(path, []byte(mustJSON(progress)), 0o600); err != nil {
		t.Fatalf("write progress: %v", err)
	}
}

func mustJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func writeBundleFiles(bundleDir string, files map[string]string) error {
	if err := os.MkdirAll(bundleDir, 0o700); err != nil {
		return err
	}
	for rel, content := range files {
		path := filepath.Join(bundleDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func newQueuedJob(t *testing.T, repo *memRepo, store *Store) int64 {
	t.Helper()
	svc := NewService(repo, store)
	job, err := svc.CreateJob(context.Background(), 9, "soal.pdf", []byte("%PDF-1.7\nkonten"))
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}
	return job.ID
}

func TestWorkerSuccessStoresMarkdownSummaryAndProgress(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://should-not-leak")
	t.Setenv("SESSION_SECRET", "should-not-leak-either")
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	jobID := newQueuedJob(t, repo, store)

	markdown := "---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: q1\n### Stem\nSoal.\n![Gambar](assets/figure-p0001-q0001-0001.png)\n"
	review := `{"mode":"vision-llm","page_count":3,"provider":{"base_url":"https://vision.example.test/v1","model":"provider/model-vision"},` +
		`"vision":{"chunks_total":2,"chunks_succeeded":2,"chunks_failed":0},` +
		`"questions":[{"key":"q1","status":"draft","stem":"RAHASIA-SOAL","image_associations":[{"file":"assets/figure-p0001-q0001-0001.png"}]}],` +
		`"diagnostics":[],"dropped_questions":[],"failed_chunks":[],"unassigned_figures":[],"page_previews":[]}`
	runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
		if _, err := os.Stat(req.BundleDir); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("bundle dir must not exist before the tool starts: %v", err)
		}
		if req.Output != nil {
			_, _ = io.WriteString(req.Output, "Staging vision lokal dibuat\n")
		}
		writeJSONProgress(t, req.ProgressPath, Progress{Stage: "rendering", Current: 1, Total: 4, Message: "Render halaman"})
		time.Sleep(30 * time.Millisecond)
		writeJSONProgress(t, req.ProgressPath, Progress{Stage: "vision_extract", Current: 2, Total: 4})
		time.Sleep(20 * time.Millisecond)
		err := writeBundleFiles(req.BundleDir, map[string]string{
			"staging.md":                         markdown,
			"review.json":                        review,
			"README.md":                          "readme",
			"assets/figure-p0001-q0001-0001.png": "figure-bytes",
			"assets/page-0001.png":               "preview-bytes",
		})
		if err != nil {
			return RunOutcome{ExitCode: -1, Err: err}
		}
		return RunOutcome{ExitCode: 0}
	}}
	worker := NewWorker(repo, store, testWorkerOptions(runner))

	processed, err := worker.ProcessNext(context.Background())
	if err != nil || !processed {
		t.Fatalf("ProcessNext() = (%v, %v), want (true, nil)", processed, err)
	}

	job, err := repo.Get(context.Background(), jobID)
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "succeeded" {
		t.Fatalf("status = %q, error = %v %v", job.Status, derefString(job.ErrorCode), derefString(job.ErrorMessage))
	}
	if job.Markdown == nil || *job.Markdown != markdown {
		t.Fatalf("stored markdown mismatch")
	}
	if job.StartedAt == nil || job.FinishedAt == nil {
		t.Fatal("started_at/finished_at must be set")
	}
	if derefString(job.ProgressStage) != "completed" || job.ProgressCurrent == nil || *job.ProgressCurrent != 2 || job.ProgressTotal == nil || *job.ProgressTotal != 4 {
		t.Fatalf("final progress = stage=%v current=%v total=%v", derefString(job.ProgressStage), job.ProgressCurrent, job.ProgressTotal)
	}
	var summary map[string]any
	if err := json.Unmarshal(job.ResultSummary, &summary); err != nil {
		t.Fatalf("result_summary is not valid JSON: %v (%s)", err, job.ResultSummary)
	}
	if summary["mode"] != "vision-llm" || summary["page_count"] != float64(3) || summary["questions_total"] != float64(1) || summary["figures"] != float64(1) {
		t.Fatalf("result_summary = %v", summary)
	}
	if strings.Contains(string(job.ResultSummary), "RAHASIA-SOAL") {
		t.Fatalf("result_summary leaked question content: %s", job.ResultSummary)
	}

	updates := repo.progressUpdates(jobID)
	seenRendering, seenVision := false, false
	for _, update := range updates {
		if update.Stage == "rendering" && update.Current == 1 && update.Total == 4 && update.Message != nil && *update.Message == "Render halaman" {
			seenRendering = true
		}
		if update.Stage == "vision_extract" && update.Current == 2 && update.Total == 4 && update.Message == nil {
			seenVision = true
		}
	}
	if !seenRendering || !seenVision {
		t.Fatalf("progress updates = %+v, want rendering and vision_extract", updates)
	}

	// Run artifacts are cleaned up; bundle output is kept for asset serving.
	for _, gone := range []string{store.SourcePath(jobID), store.ProgressPath(jobID), store.TmpDir(jobID)} {
		if _, err := os.Lstat(gone); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists after success: %v", gone, err)
		}
	}
	if _, err := os.Stat(filepath.Join(store.AssetsDir(jobID), "figure-p0001-q0001-0001.png")); err != nil {
		t.Errorf("bundle asset missing after success: %v", err)
	}

	request := runner.lastRequest(t)
	args := BuildArgs(request)
	wantArgs := []string{
		"/opt/mahasigma/tools/pdf/pdf_to_question_staging.py",
		store.SourcePath(jobID),
		"--vision-llm",
		"-o", store.BundleDir(jobID),
		"--progress-file", store.ProgressPath(jobID),
	}
	if len(args) != len(wantArgs) {
		t.Fatalf("args = %v, want %v", args, wantArgs)
	}
	for i := range wantArgs {
		if args[i] != wantArgs[i] {
			t.Errorf("args[%d] = %q, want %q", i, args[i], wantArgs[i])
		}
	}
	for _, arg := range args {
		if strings.Contains(arg, "--env-file") {
			t.Fatalf("args must not include --env-file: %v", args)
		}
	}
	if request.JobDir != store.JobDir(jobID) || request.Python != "/usr/bin/python3" {
		t.Errorf("request = %+v", request)
	}
	envMap := envToMap(request.Env)
	if envMap["BASE_URL"] != "https://vision.example.test/v1" || envMap["MODEL_NAME"] != "provider/model-vision" || envMap["API_KEY"] != "super-secret-api-key-123" {
		t.Errorf("child env provider mapping wrong: %v", envKeys(envMap))
	}
	if envMap["LANG"] != "C.UTF-8" || envMap["PYTHONIOENCODING"] != "utf-8" || envMap["HOME"] != store.JobDir(jobID) || envMap["TMPDIR"] != store.TmpDir(jobID) {
		t.Errorf("child env defaults wrong: %v", envKeys(envMap))
	}
	if _, exists := envMap["PATH"]; !exists {
		t.Error("child env must include PATH")
	}
	for _, forbidden := range []string{"DATABASE_URL", "SESSION_SECRET", "PDF_TOOLS_VISION_API_KEY"} {
		if _, exists := envMap[forbidden]; exists {
			t.Errorf("child env inherited unrelated variable %q", forbidden)
		}
	}
	if len(envMap) != 9 {
		t.Errorf("child env has %d keys, want 9: %v", len(envMap), envKeys(envMap))
	}
}

func TestBuildChildEnvRedactsNothingButAlsoDropsUnrelatedProcessEnv(t *testing.T) {
	t.Setenv("RESEND_API_KEY", "mail-secret")
	t.Setenv("DOKU_PRODUCTION_SECRET_KEY", "payment-secret")
	env := BuildChildEnv("https://vision.example.test/v1", "model", "key", "/home/job", "/home/job/tmp")
	joined := strings.Join(env, "\n")
	for _, forbidden := range []string{"mail-secret", "payment-secret", "RESEND_API_KEY", "DOKU_PRODUCTION_SECRET_KEY"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("BuildChildEnv leaked %q", forbidden)
		}
	}
}

func TestWorkerFailureSanitizesOutputAndCleansPartialBundle(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	jobID := newQueuedJob(t, repo, store)
	secret := "super-secret-api-key-123"
	runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
		writeJSONProgress(t, req.ProgressPath, Progress{Stage: "vision_extract", Current: 1, Total: 3})
		_ = writeBundleFiles(req.BundleDir, map[string]string{"staging.md": "partial", "assets/partial.png": "x"})
		_, _ = io.WriteString(req.Output, "Staging lokal dibuat\n")
		_, _ = io.WriteString(req.Output, "Gagal membuat staging lokal: HTTP 401 dengan API_KEY="+secret+"\n")
		_, _ = io.WriteString(req.Output, "  pesan terakhir yang aman  \n\n")
		return RunOutcome{ExitCode: 2}
	}}
	worker := NewWorker(repo, store, testWorkerOptions(runner))
	processed, err := worker.ProcessNext(context.Background())
	if err != nil || !processed {
		t.Fatalf("ProcessNext() = (%v, %v)", processed, err)
	}
	job, err := repo.Get(context.Background(), jobID)
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "failed" || derefString(job.ErrorCode) != ErrorCodeToolFailed {
		t.Fatalf("job = status %q code %q", job.Status, derefString(job.ErrorCode))
	}
	message := derefString(job.ErrorMessage)
	if !strings.Contains(message, "kode keluar 2") || !strings.Contains(message, "HTTP 401") || !strings.Contains(message, "pesan terakhir yang aman") {
		t.Errorf("error message = %q", message)
	}
	if strings.Contains(message, secret) || !strings.Contains(message, "[REDACTED]") {
		t.Errorf("error message did not redact API key: %q", message)
	}
	if len([]rune(message)) > maxJobErrorMessageRunes {
		t.Errorf("error message runes = %d, want <= %d", len([]rune(message)), maxJobErrorMessageRunes)
	}
	if job.Markdown != nil || len(job.ResultSummary) != 0 {
		t.Errorf("failed job must not store markdown/summary: %+v", job)
	}
	if derefString(job.ProgressStage) != "failed" || job.ErrorCode == nil || job.FinishedAt == nil {
		t.Errorf("failed job progress/finished not set: %+v", job)
	}
	if _, err := os.Lstat(store.BundleDir(jobID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("partial bundle must be removed on failure: %v", err)
	}
	for _, gone := range []string{store.SourcePath(jobID), store.ProgressPath(jobID)} {
		if _, err := os.Lstat(gone); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists after failure: %v", gone, err)
		}
	}
}

func TestWorkerTruncatesLongFailureOutputAndKeepsTail(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	jobID := newQueuedJob(t, repo, store)
	runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
		_, _ = io.WriteString(req.Output, strings.Repeat("awal ", 30000))
		_, _ = io.WriteString(req.Output, "\nPESAN-AKHIR\n")
		return RunOutcome{ExitCode: 1}
	}}
	opts := testWorkerOptions(runner)
	opts.MaxOutputBytes = 1024
	worker := NewWorker(repo, store, opts)
	if _, err := worker.ProcessNext(context.Background()); err != nil {
		t.Fatal(err)
	}
	job, _ := repo.Get(context.Background(), jobID)
	message := derefString(job.ErrorMessage)
	if !strings.Contains(message, "PESAN-AKHIR") {
		t.Errorf("error message lost the tail output: %q", message)
	}
	if len([]rune(message)) > maxJobErrorMessageRunes {
		t.Errorf("error message too long: %d runes", len([]rune(message)))
	}
}

func TestWorkerExecError(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	jobID := newQueuedJob(t, repo, store)
	secret := "super-secret-api-key-123"
	runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
		return RunOutcome{ExitCode: -1, Err: errors.New("fork/exec /usr/bin/python3: no such file or directory " + secret)}
	}}
	worker := NewWorker(repo, store, testWorkerOptions(runner))
	if _, err := worker.ProcessNext(context.Background()); err != nil {
		t.Fatal(err)
	}
	job, _ := repo.Get(context.Background(), jobID)
	if job.Status != "failed" || derefString(job.ErrorCode) != ErrorCodeToolExecError {
		t.Fatalf("status/code = %q/%q", job.Status, derefString(job.ErrorCode))
	}
	message := derefString(job.ErrorMessage)
	if !strings.Contains(message, "tidak dapat dijalankan") || strings.Contains(message, secret) {
		t.Errorf("error message = %q", message)
	}
}

func TestWorkerTimeoutFailsAndCleansUp(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	jobID := newQueuedJob(t, repo, store)
	runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
		_ = writeBundleFiles(req.BundleDir, map[string]string{"partial.txt": "x"})
		<-ctx.Done()
		return RunOutcome{ExitCode: -1, Err: ctx.Err()}
	}}
	opts := testWorkerOptions(runner)
	opts.JobTimeout = 30 * time.Millisecond
	worker := NewWorker(repo, store, opts)
	start := time.Now()
	if _, err := worker.ProcessNext(context.Background()); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("timeout handling took too long: %v", elapsed)
	}
	job, _ := repo.Get(context.Background(), jobID)
	if job.Status != "failed" || derefString(job.ErrorCode) != ErrorCodeTimeout || !strings.Contains(derefString(job.ErrorMessage), "batas waktu") {
		t.Fatalf("job = status %q code %q message %q", job.Status, derefString(job.ErrorCode), derefString(job.ErrorMessage))
	}
	if _, err := os.Lstat(store.BundleDir(jobID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("partial bundle must be removed after timeout: %v", err)
	}
	if _, err := os.Lstat(store.SourcePath(jobID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("source.pdf must be removed after timeout: %v", err)
	}
}

func TestWorkerOutputValidation(t *testing.T) {
	cases := []struct {
		name   string
		files  map[string]string
		code   string
		detail string
	}{
		{name: "missing staging.md", files: map[string]string{"assets/page-0001.png": "x"}, code: ErrorCodeOutputMissing},
		{name: "oversized staging.md", files: map[string]string{"staging.md": strings.Repeat("a", MaxMarkdownBytes+1)}, code: ErrorCodeOutputTooLarge},
		{name: "invalid utf8 staging.md", files: map[string]string{"staging.md": "ok\xff\xfe"}, code: ErrorCodeOutputInvalid},
		{name: "nul byte staging.md", files: map[string]string{"staging.md": "ok\x00"}, code: ErrorCodeOutputInvalid},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			store, err := NewStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			repo := newMemRepo()
			jobID := newQueuedJob(t, repo, store)
			files := test.files
			runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
				if err := writeBundleFiles(req.BundleDir, files); err != nil {
					return RunOutcome{ExitCode: -1, Err: err}
				}
				return RunOutcome{ExitCode: 0}
			}}
			worker := NewWorker(repo, store, testWorkerOptions(runner))
			if _, err := worker.ProcessNext(context.Background()); err != nil {
				t.Fatal(err)
			}
			job, _ := repo.Get(context.Background(), jobID)
			if job.Status != "failed" || derefString(job.ErrorCode) != test.code {
				t.Fatalf("status/code = %q/%q, want failed/%s", job.Status, derefString(job.ErrorCode), test.code)
			}
			if _, err := os.Lstat(store.BundleDir(jobID)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("invalid output bundle must be removed: %v", err)
			}
			if job.Markdown != nil {
				t.Error("failed output validation must not store markdown")
			}
		})
	}
}

func TestWorkerSourceMissing(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	jobID := newQueuedJob(t, repo, store)
	if err := os.Remove(store.SourcePath(jobID)); err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	worker := NewWorker(repo, store, testWorkerOptions(runner))
	if _, err := worker.ProcessNext(context.Background()); err != nil {
		t.Fatal(err)
	}
	job, _ := repo.Get(context.Background(), jobID)
	if job.Status != "failed" || derefString(job.ErrorCode) != ErrorCodeSourceMissing {
		t.Fatalf("status/code = %q/%q", job.Status, derefString(job.ErrorCode))
	}
	if runner.requestCount() != 0 {
		t.Error("runner must not be invoked when source.pdf is missing")
	}
}

func TestWorkerOnceProcessesEverythingAndHandlesEmptyQueue(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
		if err := writeBundleFiles(req.BundleDir, map[string]string{"staging.md": "---\nformat: mahasigma-questions\n---\n"}); err != nil {
			return RunOutcome{ExitCode: -1, Err: err}
		}
		return RunOutcome{ExitCode: 0}
	}}
	worker := NewWorker(repo, store, testWorkerOptions(runner))
	if processed, err := worker.ProcessNext(context.Background()); processed || err != nil {
		t.Fatalf("ProcessNext() on empty queue = (%v, %v), want (false, nil)", processed, err)
	}
	first := newQueuedJob(t, repo, store)
	second := newQueuedJob(t, repo, store)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		firstJob, _ := repo.Get(context.Background(), first)
		secondJob, _ := repo.Get(context.Background(), second)
		if firstJob.Status == "succeeded" && secondJob.Status == "succeeded" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("worker.Run did not return after context cancellation")
	}
	for _, id := range []int64{first, second} {
		job, _ := repo.Get(context.Background(), id)
		if job.Status != "succeeded" {
			t.Errorf("job %d status = %q, want succeeded", id, job.Status)
		}
	}
}

func TestWorkerShutdownInterruptsRunningJob(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	jobID := newQueuedJob(t, repo, store)
	started := make(chan struct{})
	runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
		_ = writeBundleFiles(req.BundleDir, map[string]string{"staging.md": "partial"})
		close(started)
		<-ctx.Done()
		return RunOutcome{ExitCode: -1, Err: ctx.Err()}
	}}
	opts := testWorkerOptions(runner)
	opts.JobTimeout = time.Hour
	worker := NewWorker(repo, store, opts)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("runner did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("worker.Run did not stop after cancellation")
	}
	job, _ := repo.Get(context.Background(), jobID)
	if job.Status != "failed" || derefString(job.ErrorCode) != ErrorCodeInterrupted {
		t.Fatalf("status/code = %q/%q, want failed/INTERRUPTED", job.Status, derefString(job.ErrorCode))
	}
	if !strings.Contains(derefString(job.ErrorMessage), "server berhenti") {
		t.Errorf("interrupt message = %q", derefString(job.ErrorMessage))
	}
	if _, err := os.Lstat(store.BundleDir(jobID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("partial bundle must be removed on shutdown: %v", err)
	}
	if _, err := os.Lstat(store.SourcePath(jobID)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("source.pdf must be removed on shutdown: %v", err)
	}
}

func TestWorkerStartupMarksStaleRunningJobsInterruptedAndContinuesQueue(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	staleID := int64(500)
	repo.seedJob(entityStubJob(staleID, "running", time.Now().Add(-10*time.Minute)))
	if err := store.EnsureJobDir(staleID); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteSource(staleID, []byte("%PDF-1.7\nstale")); err != nil {
		t.Fatal(err)
	}
	if err := writeBundleFiles(store.BundleDir(staleID), map[string]string{"staging.md": "partial", "assets/page-0001.png": "x"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.ProgressPath(staleID), []byte(`{"stage":"vision_extract"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.TmpDir(staleID), 0o700); err != nil {
		t.Fatal(err)
	}

	// A fresh running job may belong to another live API instance; recovery
	// must leave it (and its files) alone.
	freshID := int64(600)
	fresh := entityStubJob(freshID, "running", time.Now())
	repo.seedJob(fresh)
	if err := store.EnsureJobDir(freshID); err != nil {
		t.Fatal(err)
	}
	if err := writeBundleFiles(store.BundleDir(freshID), map[string]string{"staging.md": "in-progress"}); err != nil {
		t.Fatal(err)
	}

	queuedID := newQueuedJob(t, repo, store)
	runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
		if req.JobDir != store.JobDir(queuedID) {
			t.Errorf("unexpected job dir %q", req.JobDir)
		}
		if err := writeBundleFiles(req.BundleDir, map[string]string{"staging.md": "---\nformat: mahasigma-questions\n---\n"}); err != nil {
			return RunOutcome{ExitCode: -1, Err: err}
		}
		return RunOutcome{ExitCode: 0}
	}}
	worker := NewWorker(repo, store, testWorkerOptions(runner))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		job, _ := repo.Get(context.Background(), queuedID)
		if job.Status == "succeeded" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done

	stale, err := repo.Get(context.Background(), staleID)
	if err != nil {
		t.Fatal(err)
	}
	if stale.Status != "failed" || derefString(stale.ErrorCode) != ErrorCodeInterrupted {
		t.Fatalf("stale job = %q/%q, want failed/INTERRUPTED", stale.Status, derefString(stale.ErrorCode))
	}
	if stale.FinishedAt == nil {
		t.Error("stale job finished_at must be set")
	}
	for _, gone := range []string{store.BundleDir(staleID), store.SourcePath(staleID), store.ProgressPath(staleID), store.TmpDir(staleID)} {
		if _, err := os.Lstat(gone); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("stale partial path %s still exists: %v", gone, err)
		}
	}
	queued, _ := repo.Get(context.Background(), queuedID)
	if queued.Status != "succeeded" {
		t.Fatalf("queued job status = %q, want succeeded (queued jobs must continue)", queued.Status)
	}
	freshAfter, err := repo.Get(context.Background(), freshID)
	if err != nil {
		t.Fatal(err)
	}
	if freshAfter.Status != "running" || derefString(freshAfter.ErrorCode) != "" {
		t.Fatalf("fresh running job was touched by recovery: status=%q code=%q", freshAfter.Status, derefString(freshAfter.ErrorCode))
	}
	if _, err := os.Stat(filepath.Join(store.BundleDir(freshID), "staging.md")); err != nil {
		t.Errorf("fresh running job files were removed: %v", err)
	}
}

func TestWorkerSendsHeartbeatsWhileRunning(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	jobID := newQueuedJob(t, repo, store)
	runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
		time.Sleep(40 * time.Millisecond)
		if err := writeBundleFiles(req.BundleDir, map[string]string{"staging.md": "---\nformat: mahasigma-questions\n---\n"}); err != nil {
			return RunOutcome{ExitCode: -1, Err: err}
		}
		return RunOutcome{ExitCode: 0}
	}}
	opts := testWorkerOptions(runner)
	opts.HeartbeatInterval = 5 * time.Millisecond
	opts.ProgressInterval = time.Hour
	worker := NewWorker(repo, store, opts)
	if _, err := worker.ProcessNext(context.Background()); err != nil {
		t.Fatal(err)
	}
	repo.mu.Lock()
	heartbeats := repo.heartbeatCount
	repo.mu.Unlock()
	if heartbeats == 0 {
		t.Fatal("worker sent no heartbeats during a long-running job")
	}
	job, _ := repo.Get(context.Background(), jobID)
	if job.Status != "succeeded" {
		t.Fatalf("job status = %q, want succeeded", job.Status)
	}
}

func TestWorkerUsesDynamicProviderPerJob(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := newMemRepo()
	firstJob := newQueuedJob(t, repo, store)
	secondJob := newQueuedJob(t, repo, store)

	providerCalls := 0
	runner := &fakeRunner{run: func(ctx context.Context, req RunRequest) RunOutcome {
		env := envToMap(req.Env)
		switch env["API_KEY"] {
		case "dynamic-key-one":
			if err := writeBundleFiles(req.BundleDir, map[string]string{"staging.md": "---\nformat: mahasigma-questions\n---\n"}); err != nil {
				return RunOutcome{ExitCode: -1, Err: err}
			}
			if env["BASE_URL"] != "https://one.example.test/v1" || env["MODEL_NAME"] != "model-one" {
				t.Errorf("job1 env = %q/%q", env["BASE_URL"], env["MODEL_NAME"])
			}
			return RunOutcome{ExitCode: 0}
		case "dynamic-key-two":
			if env["BASE_URL"] != "https://two.example.test/v1" || env["MODEL_NAME"] != "model-two" {
				t.Errorf("job2 env = %q/%q", env["BASE_URL"], env["MODEL_NAME"])
			}
			_, _ = io.WriteString(req.Output, "Gagal memanggil provider dengan dynamic-key-two\n")
			return RunOutcome{ExitCode: 1}
		default:
			t.Errorf("unexpected API_KEY in child env: %q", env["API_KEY"])
			return RunOutcome{ExitCode: 1}
		}
	}}
	opts := testWorkerOptions(runner)
	opts.BaseURL, opts.ModelName, opts.APIKey = "", "", "" // static config must not be needed
	opts.Provider = func(context.Context) (pdfjobs.ProviderConfig, error) {
		providerCalls++
		if providerCalls == 1 {
			return pdfjobs.ProviderConfig{BaseURL: "https://one.example.test/v1", ModelName: "model-one", APIKey: "dynamic-key-one"}, nil
		}
		return pdfjobs.ProviderConfig{BaseURL: "https://two.example.test/v1", ModelName: "model-two", APIKey: "dynamic-key-two"}, nil
	}
	worker := NewWorker(repo, store, opts)

	if processed, err := worker.ProcessNext(context.Background()); err != nil || !processed {
		t.Fatalf("first ProcessNext() = (%v, %v)", processed, err)
	}
	if processed, err := worker.ProcessNext(context.Background()); err != nil || !processed {
		t.Fatalf("second ProcessNext() = (%v, %v)", processed, err)
	}
	if providerCalls != 2 {
		t.Errorf("provider calls = %d, want 2 (resolved per job)", providerCalls)
	}

	first, _ := repo.Get(context.Background(), firstJob)
	if first.Status != "succeeded" {
		t.Fatalf("first job status = %q (%v %v)", first.Status, derefString(first.ErrorCode), derefString(first.ErrorMessage))
	}
	envFirst := envToMap(runner.requests[0].Env)
	if envFirst["BASE_URL"] != "https://one.example.test/v1" || envFirst["MODEL_NAME"] != "model-one" || envFirst["API_KEY"] != "dynamic-key-one" {
		t.Errorf("first request env = %v", envKeys(envFirst))
	}
	second, _ := repo.Get(context.Background(), secondJob)
	if second.Status != "failed" || derefString(second.ErrorCode) != ErrorCodeToolFailed {
		t.Fatalf("second job = %q/%q", second.Status, derefString(second.ErrorCode))
	}
	message := derefString(second.ErrorMessage)
	if strings.Contains(message, "dynamic-key-two") || !strings.Contains(message, "[REDACTED]") {
		t.Errorf("dynamic provider key was not redacted from failure message: %q", message)
	}
	// First job kept its bundle; second failed job was cleaned up.
	if _, err := os.Stat(filepath.Join(store.BundleDir(firstJob), "staging.md")); err != nil {
		t.Errorf("first bundle missing: %v", err)
	}
	if _, err := os.Lstat(store.BundleDir(secondJob)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("second failed bundle still exists: %v", err)
	}
}

func TestWorkerProviderFailures(t *testing.T) {
	cases := []struct {
		name        string
		provider    func(context.Context) (pdfjobs.ProviderConfig, error)
		errorCode   string
		messagePart string
	}{
		{
			name: "not configured", errorCode: ErrorCodeProviderNotConfigured, messagePart: "Pengaturan PDF Tools",
			provider: func(context.Context) (pdfjobs.ProviderConfig, error) {
				return pdfjobs.ProviderConfig{}, pdfjobs.ErrProviderNotConfigured
			},
		},
		{
			name: "incomplete provider config", errorCode: ErrorCodeProviderNotConfigured, messagePart: "Pengaturan PDF Tools",
			provider: func(context.Context) (pdfjobs.ProviderConfig, error) {
				return pdfjobs.ProviderConfig{BaseURL: "https://vision.example.test/v1", ModelName: "model"}, nil
			},
		},
		{
			name: "stored key unreadable", errorCode: ErrorCodeProviderKeyUnreadable, messagePart: "API key",
			provider: func(context.Context) (pdfjobs.ProviderConfig, error) {
				return pdfjobs.ProviderConfig{}, pdfjobs.ErrProviderKeyUnreadable
			},
		},
		{
			name: "provider lookup error", errorCode: ErrorCodeInternal, messagePart: "Gagal memuat konfigurasi provider",
			provider: func(context.Context) (pdfjobs.ProviderConfig, error) {
				return pdfjobs.ProviderConfig{}, errors.New("settings db down")
			},
		},
		{
			name: "no provider function and no static config", errorCode: ErrorCodeProviderNotConfigured, messagePart: "Pengaturan PDF Tools",
			provider: nil,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			store, err := NewStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			repo := newMemRepo()
			jobID := newQueuedJob(t, repo, store)
			runner := &fakeRunner{}
			opts := testWorkerOptions(runner)
			opts.BaseURL, opts.ModelName, opts.APIKey = "", "", ""
			opts.Provider = test.provider
			worker := NewWorker(repo, store, opts)
			if processed, err := worker.ProcessNext(context.Background()); err != nil || !processed {
				t.Fatalf("ProcessNext() = (%v, %v)", processed, err)
			}
			job, _ := repo.Get(context.Background(), jobID)
			if job.Status != "failed" || derefString(job.ErrorCode) != test.errorCode {
				t.Fatalf("status/code = %q/%q, want failed/%s", job.Status, derefString(job.ErrorCode), test.errorCode)
			}
			if message := derefString(job.ErrorMessage); !strings.Contains(message, test.messagePart) {
				t.Errorf("error message = %q, want part %q", message, test.messagePart)
			}
			if runner.requestCount() != 0 {
				t.Errorf("runner was invoked %d times despite provider failure", runner.requestCount())
			}
			for _, gone := range []string{store.SourcePath(jobID), store.ProgressPath(jobID), store.BundleDir(jobID)} {
				if _, err := os.Lstat(gone); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s still exists after provider failure: %v", gone, err)
				}
			}
		})
	}
}

func envToMap(env []string) map[string]string {
	result := make(map[string]string, len(env))
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		result[key] = value
	}
	return result
}

func envKeys(env map[string]string) []string {
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	return keys
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
