package pdftools

import (
	"fmt"

	"mahasigma/backend/internal/pdfjobs"
)

// Size limits re-exported from the neutral contract package.
const (
	MaxPDFBytes                = pdfjobs.MaxPDFBytes
	MaxMarkdownBytes           = pdfjobs.MaxMarkdownBytes
	MaxImportArchiveBytes      = pdfjobs.MaxImportArchiveBytes
	MaxImportTotalUncompressed = pdfjobs.MaxImportTotalUncompressed
	MaxImportEntries           = pdfjobs.MaxImportEntries
	MaxImportImages            = pdfjobs.MaxImportImages
	MaxImportImageBytes        = pdfjobs.MaxImportImageBytes
)

// Sentinel errors re-exported from the neutral contract package.
var (
	ErrJobNotFound      = pdfjobs.ErrJobNotFound
	ErrJobConflict      = pdfjobs.ErrJobConflict
	ErrInvalidPDF       = pdfjobs.ErrInvalidPDF
	ErrJobNotEditable   = pdfjobs.ErrJobNotEditable
	ErrJobNotReady      = pdfjobs.ErrJobNotReady
	ErrJobActive        = pdfjobs.ErrJobActive
	ErrMarkdownTooLarge = pdfjobs.ErrMarkdownTooLarge
	ErrMarkdownInvalid  = pdfjobs.ErrMarkdownInvalid
	ErrAssetNotFound    = pdfjobs.ErrAssetNotFound
	ErrInvalidJobID     = pdfjobs.ErrInvalidJobID
	ErrSourceMissing    = pdfjobs.ErrSourceMissing
)

// ExportError is a client-facing (422) problem while building the import ZIP.
type ExportError struct {
	Code    string
	Message string
}

func (e *ExportError) Error() string { return e.Message }

func exportError(code, format string, args ...any) *ExportError {
	return &ExportError{Code: code, Message: fmt.Sprintf(format, args...)}
}
