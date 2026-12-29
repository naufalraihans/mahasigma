package entity

import (
	"encoding/json"
	"time"
)

const (
	PDFJobStatusQueued    = "queued"
	PDFJobStatusRunning   = "running"
	PDFJobStatusSucceeded = "succeeded"
	PDFJobStatusFailed    = "failed"
)

// PDFJob is one admin-only PDF-to-Markdown conversion job. Source PDF bytes and
// provider secrets are intentionally absent: they live only on private disk and
// in the API process environment respectively.
type PDFJob struct {
	ID               int64
	CreatedBy        *int64
	OriginalFilename string
	Status           string
	ProgressStage    *string
	ProgressCurrent  *int
	ProgressTotal    *int
	ProgressMessage  *string
	Markdown         *string
	ErrorCode        *string
	ErrorMessage     *string
	ResultSummary    json.RawMessage
	CreatedAt        time.Time
	StartedAt        *time.Time
	FinishedAt       *time.Time
	UpdatedAt        time.Time
}
