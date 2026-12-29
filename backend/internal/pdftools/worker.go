package pdftools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/pdfjobs"
)

const (
	DefaultPollInterval      = 2 * time.Second
	DefaultProgressInterval  = time.Second
	DefaultHeartbeatInterval = 15 * time.Second
	DefaultStaleAfter        = 5 * time.Minute
	DefaultJobTimeout        = 2 * time.Hour
	DefaultMaxOutputBytes    = 64 << 10
	maxJobErrorMessageRunes  = 1000
	finalizeTimeout          = 15 * time.Second
	progressPersistTimeout   = 3 * time.Second
	maxFailureLineRunes      = 240
	maxFailureTailRunes      = 720
	maxFailureLines          = 3
)

// Worker job error codes stored in pdf_jobs.error_code. Messages are sanitized
// and truncated before persistence; provider secrets are redacted.
const (
	ErrorCodeToolFailed     = "TOOL_FAILED"
	ErrorCodeToolExecError  = "TOOL_EXEC_ERROR"
	ErrorCodeTimeout        = "TIMEOUT"
	ErrorCodeInterrupted    = "INTERRUPTED"
	ErrorCodeSourceMissing  = "SOURCE_MISSING"
	ErrorCodeOutputMissing  = "OUTPUT_MISSING"
	ErrorCodeOutputInvalid  = "OUTPUT_INVALID"
	ErrorCodeOutputTooLarge = "OUTPUT_TOO_LARGE"
	ErrorCodeInternal       = "INTERNAL_ERROR"
	// Provider configuration was missing or its stored key could not be
	// decrypted when the worker started processing the claimed job.
	ErrorCodeProviderNotConfigured = "PROVIDER_NOT_CONFIGURED"
	ErrorCodeProviderKeyUnreadable = "PROVIDER_KEY_UNREADABLE"
)

// WorkerOptions configures the background PDF conversion worker.
type WorkerOptions struct {
	Python string
	Script string
	// Provider resolves effective provider settings for each claimed job
	// (database settings override env fallback). It is called per job so admin
	// changes apply to subsequent jobs without restarting the worker.
	Provider func(ctx context.Context) (pdfjobs.ProviderConfig, error)
	// Static provider fields are used only when Provider is nil (legacy/tests).
	BaseURL          string
	ModelName        string
	APIKey           string
	PollInterval     time.Duration
	ProgressInterval time.Duration
	// HeartbeatInterval refreshes updated_at while a job runs so other API
	// instances can tell live jobs from orphaned ones.
	HeartbeatInterval time.Duration
	// StaleAfter is how long a running job may go without a heartbeat before
	// recovery marks it failed with INTERRUPTED.
	StaleAfter     time.Duration
	JobTimeout     time.Duration
	MaxOutputBytes int
	Runner         Runner
	Logger         *slog.Logger
}

// Worker claims queued jobs one at a time, runs the Python tool, mirrors
// progress.json into the database, and persists the outcome. It is designed to
// run as a single goroutine inside the API process; database claiming uses
// FOR UPDATE SKIP LOCKED so multiple API instances remain safe.
type Worker struct {
	repo   Repository
	store  *Store
	opts   WorkerOptions
	logger *slog.Logger
	wake   chan struct{}
}

func NewWorker(repo Repository, store *Store, opts WorkerOptions) *Worker {
	if opts.PollInterval <= 0 {
		opts.PollInterval = DefaultPollInterval
	}
	if opts.ProgressInterval <= 0 {
		opts.ProgressInterval = DefaultProgressInterval
	}
	if opts.HeartbeatInterval <= 0 {
		opts.HeartbeatInterval = DefaultHeartbeatInterval
	}
	if opts.StaleAfter <= 0 {
		opts.StaleAfter = DefaultStaleAfter
	}
	if opts.JobTimeout <= 0 {
		opts.JobTimeout = DefaultJobTimeout
	}
	if opts.MaxOutputBytes <= 0 {
		opts.MaxOutputBytes = DefaultMaxOutputBytes
	}
	if opts.Runner == nil {
		opts.Runner = ExecRunner{}
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{
		repo:   repo,
		store:  store,
		opts:   opts,
		logger: logger,
		wake:   make(chan struct{}, 1),
	}
}

// Notify wakes the worker promptly after a job is enqueued or queued work may
// exist. It never blocks.
func (w *Worker) Notify() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run blocks until ctx is canceled. It marks stale running jobs (no heartbeat
// within StaleAfter) as failed (INTERRUPTED) and removes their partial files on
// startup and periodically afterwards; queued jobs continue. Fresh running jobs
// owned by another live instance are never touched.
func (w *Worker) Run(ctx context.Context) {
	w.recoverStale(ctx)

	ticker := time.NewTicker(w.opts.PollInterval)
	defer ticker.Stop()
	recoveryInterval := min(w.opts.StaleAfter/2, time.Minute)
	if recoveryInterval < 10*time.Millisecond {
		recoveryInterval = 10 * time.Millisecond
	}
	recoveryTicker := time.NewTicker(recoveryInterval)
	defer recoveryTicker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		processed, err := w.ProcessNext(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			w.logger.Error("PDF job worker iteration failed", "error", err)
		}
		if processed {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		case <-recoveryTicker.C:
			w.recoverStale(ctx)
		case <-ticker.C:
		}
	}
}

func (w *Worker) recoverStale(ctx context.Context) {
	recovered, err := w.RecoverInterrupted(ctx)
	if err != nil {
		if ctx.Err() == nil {
			w.logger.Error("recover interrupted PDF jobs failed", "error", err)
		}
		return
	}
	if recovered > 0 {
		w.logger.Warn("marked stale PDF jobs as failed", "count", recovered)
	}
}

// RecoverInterrupted marks running jobs whose last heartbeat/update is older
// than StaleAfter as failed with error_code=INTERRUPTED and removes partial run
// files (bundle, source.pdf, progress.json, tmp). Fresh running jobs and queued
// jobs are left untouched.
func (w *Worker) RecoverInterrupted(ctx context.Context) (int, error) {
	cutoff := time.Now().Add(-w.opts.StaleAfter)
	ids, err := w.repo.MarkInterrupted(ctx, cutoff)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if cleanupErr := w.store.CleanupFailedRun(id); cleanupErr != nil {
			w.logger.Warn("clean interrupted PDF job files failed", "job_id", id, "error", cleanupErr)
		}
	}
	return len(ids), nil
}

// ProcessNext claims and processes at most one queued job. It reports whether
// a job was claimed. Errors are limited to claim failures; per-job execution
// failures are persisted on the job row.
func (w *Worker) ProcessNext(ctx context.Context) (bool, error) {
	if ctx.Err() != nil {
		return false, nil
	}
	job, found, err := w.repo.ClaimNextQueued(ctx)
	if err != nil || !found {
		return false, err
	}
	w.execute(ctx, job)
	return true, nil
}

func (w *Worker) resolveProvider(ctx context.Context) (pdfjobs.ProviderConfig, error) {
	var provider pdfjobs.ProviderConfig
	if w.opts.Provider != nil {
		resolved, err := w.opts.Provider(ctx)
		if err != nil {
			return pdfjobs.ProviderConfig{}, err
		}
		provider = resolved
	} else {
		provider = pdfjobs.ProviderConfig{BaseURL: w.opts.BaseURL, ModelName: w.opts.ModelName, APIKey: w.opts.APIKey}
	}
	if !provider.Complete() {
		return pdfjobs.ProviderConfig{}, pdfjobs.ErrProviderNotConfigured
	}
	return provider, nil
}

func (w *Worker) execute(ctx context.Context, job entity.PDFJob) {
	jobDir := w.store.JobDir(job.ID)
	sourcePath := w.store.SourcePath(job.ID)
	bundleDir := w.store.BundleDir(job.ID)
	progressPath := w.store.ProgressPath(job.ID)
	tmpDir := w.store.TmpDir(job.ID)
	secret := w.opts.APIKey

	failJob := func(code, message string) {
		message = sanitizeWorkerText(message, secret, maxJobErrorMessageRunes)
		if err := w.store.CleanupFailedRun(job.ID); err != nil {
			w.logger.Warn("clean failed PDF job files failed", "job_id", job.ID, "error", err)
		}
		finalizeCtx, cancel := context.WithTimeout(context.Background(), finalizeTimeout)
		defer cancel()
		if err := w.repo.FailJob(finalizeCtx, job.ID, code, message); err != nil {
			w.logger.Error("mark PDF job failed", "job_id", job.ID, "error", err)
		}
	}

	provider, providerErr := w.resolveProvider(ctx)
	if providerErr != nil {
		switch {
		case ctx.Err() != nil:
			failJob(ErrorCodeInterrupted, "Pemrosesan dihentikan karena server berhenti")
		case errors.Is(providerErr, pdfjobs.ErrProviderKeyUnreadable):
			failJob(ErrorCodeProviderKeyUnreadable, "API key provider tersimpan tidak dapat didekripsi (SESSION_SECRET berubah?). Simpan ulang API key di Pengaturan PDF Tools.")
		case errors.Is(providerErr, pdfjobs.ErrProviderNotConfigured):
			failJob(ErrorCodeProviderNotConfigured, "Konfigurasi provider vision belum lengkap. Simpan Base URL, Model, dan API Key di Pengaturan PDF Tools.")
		default:
			w.logger.Error("resolve PDF job provider failed", "job_id", job.ID, "error", providerErr)
			failJob(ErrorCodeInternal, "Gagal memuat konfigurasi provider")
		}
		return
	}
	secret = provider.APIKey

	if err := w.store.PrepareRun(job.ID); err != nil {
		if errors.Is(err, ErrSourceMissing) {
			failJob(ErrorCodeSourceMissing, "File PDF sumber tidak ditemukan")
		} else {
			w.logger.Error("prepare PDF job directory failed", "job_id", job.ID, "error", err)
			failJob(ErrorCodeInternal, "Gagal menyiapkan direktori job")
		}
		return
	}

	runCtx, cancelRun := context.WithTimeout(ctx, w.opts.JobTimeout)
	defer cancelRun()

	output := newLimitedBuffer(w.opts.MaxOutputBytes)
	request := RunRequest{
		Python:       w.opts.Python,
		Script:       w.opts.Script,
		JobDir:       jobDir,
		SourcePath:   sourcePath,
		BundleDir:    bundleDir,
		ProgressPath: progressPath,
		Env:          BuildChildEnv(provider.BaseURL, provider.ModelName, provider.APIKey, jobDir, tmpDir),
		Output:       output,
	}

	stopProgress := w.startProgressReporter(job.ID, progressPath, secret)
	outcome := w.opts.Runner.Run(runCtx, request)
	stopProgress()

	switch {
	case ctx.Err() != nil:
		failJob(ErrorCodeInterrupted, "Pemrosesan dihentikan karena server berhenti")
		return
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		failJob(ErrorCodeTimeout, fmt.Sprintf("Pemrosesan melebihi batas waktu %s", formatTimeout(w.opts.JobTimeout)))
		return
	case outcome.Err != nil:
		detail := sanitizeWorkerText(outcome.Err.Error(), secret, 300)
		message := "Tool PDF tidak dapat dijalankan"
		if detail != "" {
			message += ": " + detail
		}
		failJob(ErrorCodeToolExecError, message)
		return
	case outcome.ExitCode != 0:
		message := fmt.Sprintf("Tool PDF gagal (kode keluar %d)", outcome.ExitCode)
		if tail := failureTail(output.String(), secret); tail != "" {
			message += ": " + tail
		}
		failJob(ErrorCodeToolFailed, message)
		return
	}

	markdown, code, message, ok := w.readOutput(job.ID)
	if !ok {
		failJob(code, message)
		return
	}
	summary := ReadResultSummary(bundleDir)

	finalizeCtx, cancelFinalize := context.WithTimeout(context.Background(), finalizeTimeout)
	defer cancelFinalize()
	if err := w.repo.CompleteJob(finalizeCtx, job.ID, markdown, summary); err != nil {
		// Leave the bundle intact: the job stays running and startup recovery
		// marks it INTERRUPTED on the next boot.
		w.logger.Error("complete PDF job failed", "job_id", job.ID, "error", err)
		return
	}
	if err := w.store.CleanupRunArtifacts(job.ID); err != nil {
		w.logger.Warn("clean PDF job run artifacts failed", "job_id", job.ID, "error", err)
	}
	w.logger.Info("PDF job succeeded", "job_id", job.ID, "markdown_bytes", len(markdown))
}

func (w *Worker) readOutput(id int64) (markdown, code, message string, ok bool) {
	bundleDir := w.store.BundleDir(id)
	bundleInfo, err := os.Lstat(bundleDir)
	if err != nil || !bundleInfo.IsDir() || bundleInfo.Mode()&os.ModeSymlink != 0 {
		return "", ErrorCodeOutputMissing, "Folder hasil tool tidak ditemukan", false
	}
	stagingPath := filepath.Join(bundleDir, "staging.md")
	info, err := os.Lstat(stagingPath)
	if err != nil || !info.Mode().IsRegular() {
		return "", ErrorCodeOutputMissing, "File staging.md tidak ditemukan", false
	}
	if info.Size() > MaxMarkdownBytes {
		return "", ErrorCodeOutputTooLarge, fmt.Sprintf("staging.md melebihi batas %d byte", MaxMarkdownBytes), false
	}
	data, err := os.ReadFile(stagingPath)
	if err != nil {
		return "", ErrorCodeOutputMissing, "File staging.md tidak dapat dibaca", false
	}
	if len(data) > MaxMarkdownBytes {
		return "", ErrorCodeOutputTooLarge, fmt.Sprintf("staging.md melebihi batas %d byte", MaxMarkdownBytes), false
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", ErrorCodeOutputInvalid, "staging.md bukan teks UTF-8 yang valid", false
	}
	return string(data), "", "", true
}

// startProgressReporter mirrors progress.json into the database and sends
// periodic heartbeats while the tool runs. Missing or invalid progress files
// are ignored. The returned stop function blocks until the reporter goroutine
// has exited, so no progress update or heartbeat can land after the final job
// status is written.
func (w *Worker) startProgressReporter(jobID int64, progressPath, secret string) func() {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(w.opts.ProgressInterval)
		defer ticker.Stop()
		heartbeatTicker := time.NewTicker(w.opts.HeartbeatInterval)
		defer heartbeatTicker.Stop()
		var last Progress
		haveLast := false
		for {
			select {
			case <-stop:
				return
			case <-heartbeatTicker.C:
				heartbeatCtx, cancel := context.WithTimeout(context.Background(), progressPersistTimeout)
				err := w.repo.Heartbeat(heartbeatCtx, jobID)
				cancel()
				if err != nil {
					w.logger.Warn("PDF job heartbeat failed", "job_id", jobID, "error", err)
				}
			case <-ticker.C:
				progress, ok := ReadProgressFile(progressPath)
				if !ok {
					continue
				}
				stage := SanitizeProgressText(progress.Stage, maxProgressStage, secret)
				if stage == "" {
					continue
				}
				message := SanitizeProgressText(progress.Message, maxProgressMessage, secret)
				current := Progress{Stage: stage, Current: progress.Current, Total: progress.Total, Message: message}
				if haveLast && current == last {
					continue
				}
				last, haveLast = current, true
				updateCtx, cancel := context.WithTimeout(context.Background(), progressPersistTimeout)
				var messagePointer *string
				if message != "" {
					messagePointer = &message
				}
				err := w.repo.UpdateProgress(updateCtx, jobID, stage, current.Current, current.Total, messagePointer)
				cancel()
				if err != nil {
					w.logger.Warn("update PDF job progress failed", "job_id", jobID, "error", err)
				}
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stop)
			<-done
		})
	}
}

func sanitizeWorkerText(value, secret string, maxRunes int) string {
	return SanitizeProgressText(value, maxRunes, secret)
}

func failureTail(output, secret string) string {
	rawLines := strings.Split(output, "\n")
	lines := make([]string, 0, maxFailureLines)
	for i := len(rawLines) - 1; i >= 0 && len(lines) < maxFailureLines; i-- {
		line := strings.TrimSpace(strings.TrimRight(rawLines[i], "\r"))
		if line == "" {
			continue
		}
		lines = append(lines, sanitizeWorkerText(line, secret, maxFailureLineRunes))
	}
	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}
	return truncateRunes(strings.Join(lines, " | "), maxFailureTailRunes)
}

func formatTimeout(value time.Duration) string {
	if value >= time.Hour && value%time.Hour == 0 {
		return fmt.Sprintf("%d jam", int(value/time.Hour))
	}
	if value >= time.Minute {
		return fmt.Sprintf("%d menit", int(value/time.Minute))
	}
	return value.String()
}
