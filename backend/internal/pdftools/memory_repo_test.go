package pdftools

import (
	"context"
	"encoding/json"
	"sort"
	"sync"
	"time"

	"mahasigma/backend/internal/entity"
)

type progressUpdateRecord struct {
	JobID   int64
	Stage   string
	Current int
	Total   int
	Message *string
}

// memRepo is a concurrency-safe in-memory Repository used by service, worker,
// and router tests. It mirrors the PostgreSQL repository's state transitions.
type memRepo struct {
	mu               sync.Mutex
	nextID           int64
	jobs             map[int64]*entity.PDFJob
	progressLog      []progressUpdateRecord
	createCommitErr  error
	markInterruptedN int
	heartbeatCount   int
}

func newMemRepo() *memRepo {
	return &memRepo{jobs: make(map[int64]*entity.PDFJob)}
}

func cloneStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func cloneIntPtr(value *int) *int {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func cloneTimePtr(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func cloneJob(job *entity.PDFJob) entity.PDFJob {
	cloned := *job
	cloned.CreatedBy = func() *int64 {
		if job.CreatedBy == nil {
			return nil
		}
		value := *job.CreatedBy
		return &value
	}()
	cloned.ProgressStage = cloneStringPtr(job.ProgressStage)
	cloned.ProgressCurrent = cloneIntPtr(job.ProgressCurrent)
	cloned.ProgressTotal = cloneIntPtr(job.ProgressTotal)
	cloned.ProgressMessage = cloneStringPtr(job.ProgressMessage)
	cloned.Markdown = cloneStringPtr(job.Markdown)
	cloned.ErrorCode = cloneStringPtr(job.ErrorCode)
	cloned.ErrorMessage = cloneStringPtr(job.ErrorMessage)
	cloned.ResultSummary = append(json.RawMessage(nil), job.ResultSummary...)
	cloned.StartedAt = cloneTimePtr(job.StartedAt)
	cloned.FinishedAt = cloneTimePtr(job.FinishedAt)
	return cloned
}

func stringPointer(value string) *string { return &value }
func intPointer(value int) *int          { return &value }

func entityStubJob(id int64, status string, createdAt time.Time) entity.PDFJob {
	stage := status
	return entity.PDFJob{
		ID:               id,
		OriginalFilename: "stale.pdf",
		Status:           status,
		ProgressStage:    &stage,
		ProgressCurrent:  intPointer(1),
		ProgressTotal:    intPointer(3),
		CreatedAt:        createdAt,
		UpdatedAt:        createdAt,
	}
}

func (r *memRepo) CreateQueued(ctx context.Context, createdBy *int64, filename string, prepare func(id int64) error) (entity.PDFJob, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFJob{}, err
	}
	r.mu.Lock()
	r.nextID++
	id := r.nextID
	now := time.Now()
	job := &entity.PDFJob{
		ID:               id,
		CreatedBy:        createdBy,
		OriginalFilename: filename,
		Status:           entity.PDFJobStatusQueued,
		ProgressStage:    stringPointer("queued"),
		ProgressCurrent:  intPointer(0),
		ProgressTotal:    intPointer(0),
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	commitErr := r.createCommitErr
	r.mu.Unlock()

	if prepare != nil {
		if err := prepare(id); err != nil {
			return entity.PDFJob{}, err
		}
	}
	if commitErr != nil {
		return entity.PDFJob{}, commitErr
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs[id] = job
	return cloneJob(job), nil
}

// seedJob stores a job directly, bypassing prepare, for test setup.
func (r *memRepo) seedJob(job entity.PDFJob) entity.PDFJob {
	r.mu.Lock()
	defer r.mu.Unlock()
	if job.ID > r.nextID {
		r.nextID = job.ID
	}
	if job.CreatedAt.IsZero() {
		job.CreatedAt = time.Now()
	}
	if job.UpdatedAt.IsZero() {
		job.UpdatedAt = job.CreatedAt
	}
	stored := cloneJob(&job)
	r.jobs[job.ID] = &stored
	return cloneJob(&stored)
}

func (r *memRepo) List(ctx context.Context, limit int, offset int64) ([]entity.PDFJob, int, error) {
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
	start := int(offset)
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	jobs := make([]entity.PDFJob, 0, end-start)
	for _, job := range all[start:end] {
		light := cloneJob(job)
		light.Markdown = nil
		light.ResultSummary = nil
		jobs = append(jobs, light)
	}
	return jobs, total, nil
}

func (r *memRepo) Get(ctx context.Context, id int64) (entity.PDFJob, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFJob{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return entity.PDFJob{}, ErrJobNotFound
	}
	return cloneJob(job), nil
}

func (r *memRepo) UpdateMarkdown(ctx context.Context, id int64, markdown string) (entity.PDFJob, error) {
	if err := ctx.Err(); err != nil {
		return entity.PDFJob{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return entity.PDFJob{}, ErrJobNotFound
	}
	if job.Status != entity.PDFJobStatusSucceeded {
		return entity.PDFJob{}, ErrJobConflict
	}
	job.Markdown = stringPointer(markdown)
	job.UpdatedAt = time.Now()
	return cloneJob(job), nil
}

func (r *memRepo) DeleteTerminal(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return ErrJobNotFound
	}
	if job.Status != entity.PDFJobStatusSucceeded && job.Status != entity.PDFJobStatusFailed {
		return ErrJobConflict
	}
	delete(r.jobs, id)
	return nil
}

func (r *memRepo) ClaimNextQueued(ctx context.Context) (entity.PDFJob, bool, error) {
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
	next.ProgressStage = stringPointer("starting")
	next.ProgressCurrent = intPointer(0)
	next.ProgressTotal = intPointer(0)
	next.ProgressMessage = nil
	next.ErrorCode = nil
	next.ErrorMessage = nil
	return cloneJob(next), true, nil
}

func (r *memRepo) Heartbeat(ctx context.Context, id int64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok || job.Status != entity.PDFJobStatusRunning {
		return nil
	}
	job.UpdatedAt = time.Now()
	r.heartbeatCount++
	return nil
}

func (r *memRepo) UpdateProgress(ctx context.Context, id int64, stage string, current, total int, message *string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok || job.Status != entity.PDFJobStatusRunning {
		return nil
	}
	job.ProgressStage = stringPointer(stage)
	job.ProgressCurrent = intPointer(current)
	job.ProgressTotal = intPointer(total)
	job.ProgressMessage = cloneStringPtr(message)
	job.UpdatedAt = time.Now()
	r.progressLog = append(r.progressLog, progressUpdateRecord{JobID: id, Stage: stage, Current: current, Total: total, Message: cloneStringPtr(message)})
	return nil
}

func (r *memRepo) CompleteJob(ctx context.Context, id int64, markdown string, summary []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok || job.Status != entity.PDFJobStatusRunning {
		return ErrJobConflict
	}
	now := time.Now()
	job.Status = entity.PDFJobStatusSucceeded
	job.Markdown = stringPointer(markdown)
	job.ResultSummary = append(json.RawMessage(nil), summary...)
	job.ProgressStage = stringPointer("completed")
	job.ProgressMessage = nil
	job.ErrorCode = nil
	job.ErrorMessage = nil
	job.FinishedAt = &now
	job.UpdatedAt = now
	return nil
}

func (r *memRepo) FailJob(ctx context.Context, id int64, code, message string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok || job.Status != entity.PDFJobStatusRunning {
		return ErrJobConflict
	}
	now := time.Now()
	job.Status = entity.PDFJobStatusFailed
	job.ErrorCode = stringPointer(code)
	job.ErrorMessage = stringPointer(message)
	job.ProgressStage = stringPointer("failed")
	job.ProgressMessage = nil
	job.FinishedAt = &now
	job.UpdatedAt = now
	return nil
}

func (r *memRepo) MarkInterrupted(ctx context.Context, updatedBefore time.Time) ([]int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.markInterruptedN++
	ids := make([]int64, 0)
	for id, job := range r.jobs {
		if job.Status != entity.PDFJobStatusRunning || !job.UpdatedAt.Before(updatedBefore) {
			continue
		}
		now := time.Now()
		job.Status = entity.PDFJobStatusFailed
		job.ErrorCode = stringPointer(ErrorCodeInterrupted)
		job.ErrorMessage = stringPointer("Pemrosesan terhenti karena server dimulai ulang")
		job.ProgressStage = stringPointer("failed")
		job.ProgressMessage = nil
		job.FinishedAt = &now
		job.UpdatedAt = now
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

func (r *memRepo) progressUpdates(jobID int64) []progressUpdateRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := make([]progressUpdateRecord, 0)
	for _, record := range r.progressLog {
		if record.JobID == jobID {
			result = append(result, record)
		}
	}
	return result
}
