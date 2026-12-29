// Package pdfjobs is the neutral contract shared by the PDF tools HTTP
// handler, service/worker module, and PostgreSQL repository. It contains no
// transport, storage, or database implementation details.
package pdfjobs

import (
	"context"
	"errors"
	"strings"
	"time"

	"mahasigma/backend/internal/entity"
)

const (
	// MaxPDFBytes is the maximum accepted source PDF size (32 MiB).
	MaxPDFBytes = 32 << 20
	// MaxMarkdownBytes is the importer's UTF-8 markdown limit (1,000,000 bytes).
	MaxMarkdownBytes = 1_000_000

	// Importer-compatible ZIP constraints (mirrors apps/src/lib/question/zip-package.ts).
	MaxImportArchiveBytes      = 32 << 20
	MaxImportTotalUncompressed = 64 << 20
	MaxImportEntries           = 500
	MaxImportImages            = 200
	MaxImportImageBytes        = 5 << 20
)

// Repository and job-state sentinel errors shared across layers.
var (
	ErrJobNotFound = errors.New("pdf job not found")
	// ErrJobConflict means a conditional database mutation did not match the
	// expected job state (for example the job is no longer running).
	ErrJobConflict = errors.New("pdf job state conflict")

	ErrInvalidPDF       = errors.New("invalid pdf upload")
	ErrJobNotEditable   = errors.New("pdf job markdown is not editable")
	ErrJobNotReady      = errors.New("pdf job has no result to export")
	ErrJobActive        = errors.New("pdf job is still queued or running")
	ErrMarkdownTooLarge = errors.New("markdown exceeds the size limit")
	ErrMarkdownInvalid  = errors.New("markdown is not valid text")
	ErrAssetNotFound    = errors.New("pdf job asset not found")
	ErrInvalidJobID     = errors.New("invalid pdf job id")
	ErrSourceMissing    = errors.New("pdf job source file missing")

	// Provider/settings errors.
	ErrSettingsNotFound      = errors.New("pdf tool settings not found")
	ErrProviderNotConfigured = errors.New("pdf tools vision provider is not configured")
	ErrProviderKeyUnreadable = errors.New("pdf tools provider api key cannot be decrypted")
)

// ProviderConfig is the effective vision provider configuration passed to the
// Python tool subprocess. It must never be logged.
type ProviderConfig struct {
	BaseURL   string
	ModelName string
	APIKey    string
}

// Complete reports whether all provider fields needed by the tool are present.
func (p ProviderConfig) Complete() bool {
	return strings.TrimSpace(p.BaseURL) != "" && strings.TrimSpace(p.ModelName) != "" && strings.TrimSpace(p.APIKey) != ""
}

// SettingsRepository persists the singleton admin-managed provider settings.
// It stores only encrypted API key ciphertext.
type SettingsRepository interface {
	GetSettings(ctx context.Context) (entity.PDFToolSettings, error)
	UpsertSettings(ctx context.Context, baseURL, modelName, apiKeyCiphertext string, updatedBy *int64) (entity.PDFToolSettings, error)
}

// Repository is the persistence contract for PDF jobs, implemented by the
// PostgreSQL repository and by in-memory test doubles.
type Repository interface {
	CreateQueued(ctx context.Context, createdBy *int64, filename string, prepare func(id int64) error) (entity.PDFJob, error)
	List(ctx context.Context, limit int, offset int64) ([]entity.PDFJob, int, error)
	Get(ctx context.Context, id int64) (entity.PDFJob, error)
	UpdateMarkdown(ctx context.Context, id int64, markdown string) (entity.PDFJob, error)
	DeleteTerminal(ctx context.Context, id int64) error
	ClaimNextQueued(ctx context.Context) (entity.PDFJob, bool, error)
	Heartbeat(ctx context.Context, id int64) error
	UpdateProgress(ctx context.Context, id int64, stage string, current, total int, message *string) error
	CompleteJob(ctx context.Context, id int64, markdown string, summary []byte) error
	FailJob(ctx context.Context, id int64, code, message string) error
	MarkInterrupted(ctx context.Context, updatedBefore time.Time) ([]int64, error)
}
