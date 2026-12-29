package pdftools

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/pdfjobs"
)

// Repository is the persistence contract for PDF jobs, defined in the neutral
// pdfjobs package and implemented by the PostgreSQL repository and test doubles.
type Repository = pdfjobs.Repository

// JobDetail is a job row together with its servable bundle assets.
type JobDetail struct {
	Job    entity.PDFJob
	Assets []Asset
}

// ProviderResolver resolves the effective vision provider configuration. It is
// implemented by *SettingsService (database settings override env fallback).
type ProviderResolver interface {
	EffectiveProvider(ctx context.Context) (pdfjobs.ProviderConfig, error)
}

// Service coordinates job persistence, private storage, and worker wake-ups for
// the admin HTTP handler.
type Service struct {
	repo      Repository
	store     *Store
	notify    func()
	providers ProviderResolver
}

func NewService(repo Repository, store *Store) *Service {
	return &Service{repo: repo, store: store}
}

// SetNotifier registers the callback used to wake the background worker.
func (s *Service) SetNotifier(notify func()) {
	s.notify = notify
}

// SetProviderResolver wires the effective provider check used before enqueueing
// a job. When nil (unit tests), provider readiness is not enforced.
func (s *Service) SetProviderResolver(resolver ProviderResolver) {
	s.providers = resolver
}

func (s *Service) wakeWorker() {
	if s.notify != nil {
		s.notify()
	}
}

// CreateJob validates the uploaded bytes, inserts a queued row, and writes the
// source PDF into the private per-job directory inside the insert transaction
// (so the worker can never claim a row before its source file exists).
func (s *Service) CreateJob(ctx context.Context, createdBy int64, filename string, content []byte) (entity.PDFJob, error) {
	if len(content) == 0 || len(content) > MaxPDFBytes || !bytes.HasPrefix(content, []byte("%PDF-")) {
		return entity.PDFJob{}, ErrInvalidPDF
	}
	// Refuse to enqueue a job that the worker could only fail: effective
	// provider settings (database override or env fallback) must be complete.
	if s.providers != nil {
		if _, err := s.providers.EffectiveProvider(ctx); err != nil {
			return entity.PDFJob{}, err
		}
	}
	filename = SanitizeFilename(filename)
	var preparedID int64
	job, err := s.repo.CreateQueued(ctx, &createdBy, filename, func(id int64) error {
		if err := s.store.EnsureJobDir(id); err != nil {
			return err
		}
		if err := s.store.WriteSource(id, content); err != nil {
			_ = s.store.RemoveJobDir(id)
			return err
		}
		preparedID = id
		return nil
	})
	if err != nil {
		if preparedID > 0 {
			_ = s.store.RemoveJobDir(preparedID)
		}
		return entity.PDFJob{}, err
	}
	s.wakeWorker()
	return job, nil
}

// ListJobs returns one page of jobs (light rows without Markdown) and the
// total row count. page is 1-based.
func (s *Service) ListJobs(ctx context.Context, page, perPage int) ([]entity.PDFJob, int, error) {
	offset := int64(page-1) * int64(perPage)
	jobs, total, err := s.repo.List(ctx, perPage, offset)
	if err != nil {
		return nil, 0, err
	}
	if jobs == nil {
		jobs = []entity.PDFJob{}
	}
	return jobs, total, nil
}

// GetJob returns full job metadata, current Markdown, and the asset listing.
func (s *Service) GetJob(ctx context.Context, id int64) (JobDetail, error) {
	if id <= 0 {
		return JobDetail{}, ErrJobNotFound
	}
	job, err := s.repo.Get(ctx, id)
	if err != nil {
		if errors.Is(err, ErrJobNotFound) {
			return JobDetail{}, ErrJobNotFound
		}
		return JobDetail{}, err
	}
	assets, err := s.store.ListAssets(id)
	if err != nil {
		return JobDetail{}, err
	}
	return JobDetail{Job: job, Assets: assets}, nil
}

// UpdateMarkdown replaces the editable Markdown of a succeeded job.
func (s *Service) UpdateMarkdown(ctx context.Context, id int64, markdown string) (JobDetail, error) {
	if id <= 0 {
		return JobDetail{}, ErrJobNotFound
	}
	if len(markdown) > MaxMarkdownBytes {
		return JobDetail{}, ErrMarkdownTooLarge
	}
	if !utf8.ValidString(markdown) || strings.IndexByte(markdown, 0) >= 0 {
		return JobDetail{}, ErrMarkdownInvalid
	}
	job, err := s.repo.Get(ctx, id)
	if err != nil {
		if errors.Is(err, ErrJobNotFound) {
			return JobDetail{}, ErrJobNotFound
		}
		return JobDetail{}, err
	}
	if job.Status != entity.PDFJobStatusSucceeded {
		return JobDetail{}, ErrJobNotEditable
	}
	updated, err := s.repo.UpdateMarkdown(ctx, id, markdown)
	if err != nil {
		switch {
		case errors.Is(err, ErrJobNotFound):
			return JobDetail{}, ErrJobNotFound
		case errors.Is(err, ErrJobConflict):
			return JobDetail{}, ErrJobNotEditable
		default:
			return JobDetail{}, err
		}
	}
	assets, err := s.store.ListAssets(id)
	if err != nil {
		return JobDetail{}, err
	}
	return JobDetail{Job: updated, Assets: assets}, nil
}

// DeleteJob removes a terminal (succeeded or failed) job's files and row.
// Queued and running jobs are rejected with ErrJobActive.
func (s *Service) DeleteJob(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrJobNotFound
	}
	job, err := s.repo.Get(ctx, id)
	if err != nil {
		if errors.Is(err, ErrJobNotFound) {
			return ErrJobNotFound
		}
		return err
	}
	if job.Status != entity.PDFJobStatusSucceeded && job.Status != entity.PDFJobStatusFailed {
		return ErrJobActive
	}
	if err := s.store.RemoveJobDir(id); err != nil {
		return err
	}
	err = s.repo.DeleteTerminal(ctx, id)
	switch {
	case errors.Is(err, ErrJobNotFound):
		return ErrJobNotFound
	case errors.Is(err, ErrJobConflict):
		return ErrJobActive
	default:
		return err
	}
}

// OpenAsset opens one asset file from a job's private bundle for streaming.
func (s *Service) OpenAsset(ctx context.Context, id int64, name string) (AssetFile, error) {
	if id <= 0 || !ValidAssetName(name) {
		return AssetFile{}, ErrAssetNotFound
	}
	if _, err := s.repo.Get(ctx, id); err != nil {
		if errors.Is(err, ErrJobNotFound) {
			return AssetFile{}, ErrJobNotFound
		}
		return AssetFile{}, err
	}
	file, asset, err := s.store.OpenAsset(id, name)
	if err != nil {
		if errors.Is(err, ErrAssetNotFound) {
			return AssetFile{}, ErrAssetNotFound
		}
		return AssetFile{}, err
	}
	return AssetFile{File: file, Asset: asset}, nil
}

// BuildImportZip builds an importer-compatible ZIP from the current Markdown
// and only the referenced bundle image assets.
func (s *Service) BuildImportZip(ctx context.Context, id int64) ([]byte, error) {
	if id <= 0 {
		return nil, ErrJobNotFound
	}
	job, err := s.repo.Get(ctx, id)
	if err != nil {
		if errors.Is(err, ErrJobNotFound) {
			return nil, ErrJobNotFound
		}
		return nil, err
	}
	if job.Status != entity.PDFJobStatusSucceeded || job.Markdown == nil {
		return nil, ErrJobNotReady
	}
	return s.store.BuildImportZip(id, *job.Markdown)
}
