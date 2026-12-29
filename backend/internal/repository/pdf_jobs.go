package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/pdfjobs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pdfJobFullColumns = `id, created_by, original_filename, status, progress_stage, progress_current, progress_total, progress_message, markdown, error_code, error_message, result_summary, created_at, started_at, finished_at, updated_at`
	pdfJobListColumns = `id, created_by, original_filename, status, progress_stage, progress_current, progress_total, progress_message, error_code, error_message, created_at, started_at, finished_at, updated_at`
)

// PDFJobs persists PDF tool jobs in PostgreSQL. Source PDFs, provider
// credentials, and tool output streams never pass through this repository.
type PDFJobs struct {
	pool *pgxpool.Pool
}

func NewPDFJobs(pool *pgxpool.Pool) *PDFJobs {
	return &PDFJobs{pool: pool}
}

var _ pdfjobs.Repository = (*PDFJobs)(nil)

// CreateQueued inserts a queued job and invokes prepare(id) with the generated
// id before committing. The worker only sees the row after commit, by which
// time prepare must have written the private source PDF. If prepare or commit
// fails the transaction is rolled back.
func (r *PDFJobs) CreateQueued(ctx context.Context, createdBy *int64, filename string, prepare func(id int64) error) (entity.PDFJob, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return entity.PDFJob{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `
		INSERT INTO pdf_jobs (created_by, original_filename, progress_stage, progress_current, progress_total)
		VALUES ($1, $2, 'queued', 0, 0)
		RETURNING `+pdfJobFullColumns, createdBy, filename)
	job, err := scanPDFJob(row, true)
	if err != nil {
		return entity.PDFJob{}, err
	}
	if prepare != nil {
		if err := prepare(job.ID); err != nil {
			return entity.PDFJob{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.PDFJob{}, err
	}
	return job, nil
}

// List returns newest-first light job rows (without Markdown or summary) and
// the total job count.
func (r *PDFJobs) List(ctx context.Context, limit int, offset int64) ([]entity.PDFJob, int, error) {
	var total int
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM pdf_jobs`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.pool.Query(ctx, `
		SELECT `+pdfJobListColumns+`
		FROM pdf_jobs
		ORDER BY created_at DESC, id DESC
		LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	jobs := make([]entity.PDFJob, 0)
	for rows.Next() {
		job, err := scanPDFJob(rows, false)
		if err != nil {
			return nil, 0, err
		}
		jobs = append(jobs, job)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return jobs, total, nil
}

func (r *PDFJobs) Get(ctx context.Context, id int64) (entity.PDFJob, error) {
	row := r.pool.QueryRow(ctx, `SELECT `+pdfJobFullColumns+` FROM pdf_jobs WHERE id = $1`, id)
	return scanPDFJob(row, true)
}

// UpdateMarkdown edits Markdown only while the job is succeeded. A conditional
// miss returns ErrJobConflict when the row exists in another state and
// ErrJobNotFound when the row does not exist.
func (r *PDFJobs) UpdateMarkdown(ctx context.Context, id int64, markdown string) (entity.PDFJob, error) {
	row := r.pool.QueryRow(ctx, `
		UPDATE pdf_jobs
		SET markdown = $2, updated_at = now()
		WHERE id = $1 AND status = 'succeeded'
		RETURNING `+pdfJobFullColumns, id, markdown)
	job, err := scanPDFJob(row, true)
	if err == nil {
		return job, nil
	}
	if !errors.Is(err, pdfjobs.ErrJobNotFound) {
		return entity.PDFJob{}, err
	}
	if _, stateErr := r.jobStatus(ctx, id); stateErr != nil {
		return entity.PDFJob{}, stateErr
	}
	return entity.PDFJob{}, pdfjobs.ErrJobConflict
}

// DeleteTerminal deletes a succeeded/failed job row. A conditional miss
// returns ErrJobConflict when the row still exists in an active state.
func (r *PDFJobs) DeleteTerminal(ctx context.Context, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM pdf_jobs WHERE id = $1 AND status IN ('succeeded', 'failed')`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	if _, stateErr := r.jobStatus(ctx, id); stateErr != nil {
		return stateErr
	}
	return pdfjobs.ErrJobConflict
}

func (r *PDFJobs) jobStatus(ctx context.Context, id int64) (string, error) {
	var status string
	err := r.pool.QueryRow(ctx, `SELECT status FROM pdf_jobs WHERE id = $1`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", pdfjobs.ErrJobNotFound
	}
	if err != nil {
		return "", err
	}
	return status, nil
}

// ClaimNextQueued atomically claims the oldest queued job using
// FOR UPDATE SKIP LOCKED, marking it running.
func (r *PDFJobs) ClaimNextQueued(ctx context.Context) (entity.PDFJob, bool, error) {
	row := r.pool.QueryRow(ctx, `
		UPDATE pdf_jobs
		SET status = 'running',
		    started_at = now(),
		    updated_at = now(),
		    progress_stage = 'starting',
		    progress_current = 0,
		    progress_total = 0,
		    progress_message = NULL,
		    error_code = NULL,
		    error_message = NULL
		WHERE id = (
			SELECT id FROM pdf_jobs
			WHERE status = 'queued'
			ORDER BY created_at ASC, id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING `+pdfJobFullColumns)
	job, err := scanPDFJob(row, true)
	if errors.Is(err, pdfjobs.ErrJobNotFound) {
		return entity.PDFJob{}, false, nil
	}
	if err != nil {
		return entity.PDFJob{}, false, err
	}
	return job, true, nil
}

// Heartbeat refreshes updated_at for a running job so other API instances can
// distinguish a live job from one orphaned by a crash.
func (r *PDFJobs) Heartbeat(ctx context.Context, id int64) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE pdf_jobs
		SET updated_at = now()
		WHERE id = $1 AND status = 'running'`, id)
	return err
}

// UpdateProgress stores sanitized progress for a running job only.
func (r *PDFJobs) UpdateProgress(ctx context.Context, id int64, stage string, current, total int, message *string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE pdf_jobs
		SET progress_stage = $2,
		    progress_current = $3,
		    progress_total = $4,
		    progress_message = $5,
		    updated_at = now()
		WHERE id = $1 AND status = 'running'`, id, stage, current, total, message)
	return err
}

// CompleteJob stores the final Markdown and optional aggregate summary for a
// running job.
func (r *PDFJobs) CompleteJob(ctx context.Context, id int64, markdown string, summary []byte) error {
	var summaryArg any
	if len(summary) > 0 {
		summaryArg = string(summary)
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE pdf_jobs
		SET status = 'succeeded',
		    markdown = $2,
		    result_summary = $3::jsonb,
		    progress_stage = 'completed',
		    progress_message = NULL,
		    error_code = NULL,
		    error_message = NULL,
		    finished_at = now(),
		    updated_at = now()
		WHERE id = $1 AND status = 'running'`, id, markdown, summaryArg)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pdfjobs.ErrJobConflict
	}
	return nil
}

// FailJob marks a running job failed with a sanitized error code/message.
func (r *PDFJobs) FailJob(ctx context.Context, id int64, code, message string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE pdf_jobs
		SET status = 'failed',
		    error_code = $2,
		    error_message = $3,
		    progress_stage = 'failed',
		    progress_message = NULL,
		    finished_at = now(),
		    updated_at = now()
		WHERE id = $1 AND status = 'running'`, id, code, message)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pdfjobs.ErrJobConflict
	}
	return nil
}

// MarkInterrupted fails stale running jobs (updated_at older than updatedBefore,
// for example orphaned by a crash or forced stop) and returns their ids so the
// worker can remove partial files. Fresh running jobs potentially owned by
// another live API instance are never touched. Queued jobs are untouched.
func (r *PDFJobs) MarkInterrupted(ctx context.Context, updatedBefore time.Time) ([]int64, error) {
	rows, err := r.pool.Query(ctx, `
		UPDATE pdf_jobs
		SET status = 'failed',
		    error_code = 'INTERRUPTED',
		    error_message = 'Pemrosesan terhenti karena server dimulai ulang',
		    progress_stage = 'failed',
		    progress_message = NULL,
		    finished_at = now(),
		    updated_at = now()
		WHERE status = 'running' AND updated_at < $1
		RETURNING id`, updatedBefore)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

type pdfJobScanner interface {
	Scan(dest ...any) error
}

func scanPDFJob(row pdfJobScanner, full bool) (entity.PDFJob, error) {
	var job entity.PDFJob
	var err error
	if full {
		var summary []byte
		err = row.Scan(
			&job.ID, &job.CreatedBy, &job.OriginalFilename, &job.Status,
			&job.ProgressStage, &job.ProgressCurrent, &job.ProgressTotal, &job.ProgressMessage,
			&job.Markdown, &job.ErrorCode, &job.ErrorMessage, &summary,
			&job.CreatedAt, &job.StartedAt, &job.FinishedAt, &job.UpdatedAt,
		)
		if err == nil && len(summary) > 0 {
			job.ResultSummary = append(json.RawMessage(nil), summary...)
		}
	} else {
		err = row.Scan(
			&job.ID, &job.CreatedBy, &job.OriginalFilename, &job.Status,
			&job.ProgressStage, &job.ProgressCurrent, &job.ProgressTotal, &job.ProgressMessage,
			&job.ErrorCode, &job.ErrorMessage,
			&job.CreatedAt, &job.StartedAt, &job.FinishedAt, &job.UpdatedAt,
		)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.PDFJob{}, pdfjobs.ErrJobNotFound
	}
	if err != nil {
		return entity.PDFJob{}, err
	}
	return job, nil
}
