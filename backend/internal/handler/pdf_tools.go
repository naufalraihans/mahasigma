package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/pdfjobs"
	"mahasigma/backend/internal/pdftools"
	"mahasigma/backend/internal/requestctx"
	"mahasigma/backend/internal/timezone"
)

const (
	pdfUploadBodyOverhead = 1 << 20 // multipart boundaries/headers above the 32 MiB PDF limit
	pdfMarkdownBodyLimit  = 6 << 20 // worst-case JSON escaping of a 1,000,000-byte markdown string
	pdfSettingsBodyLimit  = 1 << 20
	pdfDefaultPerPage     = 50
	pdfMaxPerPage         = 100
	pdfMaxPage            = 1_000_000
)

// PDFToolsService is implemented by *pdftools.Service. A nil service means the
// feature is disabled or unconfigured; every endpoint then answers 503.
type PDFToolsService interface {
	CreateJob(ctx context.Context, createdBy int64, filename string, content []byte) (entity.PDFJob, error)
	ListJobs(ctx context.Context, page, perPage int) ([]entity.PDFJob, int, error)
	GetJob(ctx context.Context, id int64) (pdftools.JobDetail, error)
	UpdateMarkdown(ctx context.Context, id int64, markdown string) (pdftools.JobDetail, error)
	DeleteJob(ctx context.Context, id int64) error
	OpenAsset(ctx context.Context, id int64, name string) (pdftools.AssetFile, error)
	BuildImportZip(ctx context.Context, id int64) ([]byte, error)
}

var _ PDFToolsService = (*pdftools.Service)(nil)

// PDFToolSettingsService is implemented by *pdftools.SettingsService.
type PDFToolSettingsService interface {
	Metadata(ctx context.Context) (pdftools.SettingsMetadata, error)
	Update(ctx context.Context, updatedBy int64, input pdftools.SettingsUpdate) (pdftools.SettingsMetadata, error)
	TestConnection(ctx context.Context, input pdftools.SettingsTestInput) (pdftools.SettingsTestResult, error)
}

var _ PDFToolSettingsService = (*pdftools.SettingsService)(nil)

// PDFToolsHandler implements the generated OpenAPI strict server operations
// for the admin PDF tools API (jobs + provider settings).
type PDFToolsHandler struct {
	service  PDFToolsService
	settings PDFToolSettingsService
	logger   *slog.Logger
}

func NewPDFToolsHandler(service PDFToolsService, settings PDFToolSettingsService, logger *slog.Logger) *PDFToolsHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &PDFToolsHandler{service: service, settings: settings, logger: logger}
}

// CreatePdfToolJob handles POST /v1/admin/pdf-tools/jobs. The request body is
// multipart/form-data with exactly one "file" part containing a PDF.
func (h *PDFToolsHandler) CreatePdfToolJob(ctx context.Context, request api.CreatePdfToolJobRequestObject) (api.CreatePdfToolJobResponseObject, error) {
	if h.service == nil {
		return pdfCreateUnavailable(), nil
	}
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.CreatePdfToolJob401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	if request.Body == nil {
		return pdfCreateValidation("file", "Gunakan multipart/form-data dengan satu field file berisi PDF"), nil
	}

	content, filename, status, code, message := readPDFUpload(request.Body)
	if status != 0 {
		switch status {
		case http.StatusRequestEntityTooLarge:
			return api.CreatePdfToolJob413JSONResponse{PayloadTooLargeJSONResponse: api.PayloadTooLargeJSONResponse(errorResponse(code, message))}, nil
		default:
			return pdfCreateValidation(code, message), nil
		}
	}

	job, err := h.service.CreateJob(ctx, user.ID, pdftools.SanitizeFilename(filename), content)
	if err != nil {
		switch {
		case errors.Is(err, pdfjobs.ErrInvalidPDF):
			return pdfCreateValidation("file", "File wajib berupa PDF yang valid"), nil
		case errors.Is(err, pdfjobs.ErrProviderKeyUnreadable):
			return pdfCreateConflict("PROVIDER_KEY_UNREADABLE", "API key provider tersimpan tidak dapat didekripsi (SESSION_SECRET berubah?). Simpan ulang API key di Pengaturan PDF Tools."), nil
		case errors.Is(err, pdfjobs.ErrProviderNotConfigured):
			return pdfCreateConflict("PROVIDER_NOT_CONFIGURED", "Konfigurasi provider vision belum lengkap. Buka Pengaturan PDF Tools dan isi Base URL, Model, serta API Key."), nil
		default:
			h.logger.Error("create PDF job failed", "error", err)
			return api.CreatePdfToolJob500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
		}
	}
	return api.CreatePdfToolJob201JSONResponse(newPDFJobSummary(job)), nil
}

// readPDFUpload reads exactly one "file" part from a multipart body. When
// status is non-zero the upload is rejected; for validation failures code is
// the field name and message is the validation message.
func readPDFUpload(reader *multipart.Reader) (content []byte, filename string, status int, code, message string) {
	for partIndex := 0; ; partIndex++ {
		part, partErr := reader.NextPart()
		if errors.Is(partErr, io.EOF) {
			break
		}
		if partErr != nil {
			if isMaxBytesError(partErr) {
				return nil, "", http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Ukuran request melebihi batas"
			}
			return nil, "", http.StatusUnprocessableEntity, "file", "Request multipart tidak valid"
		}
		if partIndex > 0 || part.FormName() != "file" || part.FileName() == "" {
			_ = part.Close()
			return nil, "", http.StatusUnprocessableEntity, "file", "Hanya satu field file berisi PDF yang diperbolehkan"
		}
		filename = part.FileName()
		data, readErr := io.ReadAll(io.LimitReader(part, pdfjobs.MaxPDFBytes+1))
		_ = part.Close()
		if readErr != nil {
			if isMaxBytesError(readErr) {
				return nil, "", http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Ukuran request melebihi batas"
			}
			return nil, "", http.StatusUnprocessableEntity, "file", "Request multipart tidak valid"
		}
		if len(data) > pdfjobs.MaxPDFBytes {
			return nil, "", http.StatusRequestEntityTooLarge, "PDF_TOO_LARGE", "Ukuran file PDF melebihi batas 32 MiB"
		}
		content = data
	}
	if len(content) == 0 {
		return nil, "", http.StatusUnprocessableEntity, "file", "File PDF wajib diisi"
	}
	if !bytes.HasPrefix(content, []byte("%PDF-")) {
		return nil, "", http.StatusUnprocessableEntity, "file", "File wajib berupa PDF yang valid"
	}
	return content, filename, 0, "", ""
}

func isMaxBytesError(err error) bool {
	var maxBytesErr *http.MaxBytesError
	return errors.As(err, &maxBytesErr)
}

// ListPdfToolJobs handles GET /v1/admin/pdf-tools/jobs?page=&per_page=.
func (h *PDFToolsHandler) ListPdfToolJobs(ctx context.Context, request api.ListPdfToolJobsRequestObject) (api.ListPdfToolJobsResponseObject, error) {
	if h.service == nil {
		return api.ListPdfToolJobs503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse(pdfToolsUnavailable())}, nil
	}
	page, perPage := 1, pdfDefaultPerPage
	if request.Params.Page != nil {
		page = *request.Params.Page
	}
	if request.Params.PerPage != nil {
		perPage = *request.Params.PerPage
	}
	if page < 1 || page > pdfMaxPage {
		return pdfListValidation("page", "Page minimal 1"), nil
	}
	if perPage < 1 || perPage > pdfMaxPerPage {
		return pdfListValidation("per_page", "Per page harus 1-100"), nil
	}

	jobs, total, err := h.service.ListJobs(ctx, page, perPage)
	if err != nil {
		h.logger.Error("list PDF jobs failed", "error", err)
		return api.ListPdfToolJobs500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.PdfJobSummary, 0, len(jobs))
	for _, job := range jobs {
		data = append(data, newPDFJobSummary(job))
	}
	totalPages := 0
	if total > 0 {
		totalPages = (total + perPage - 1) / perPage
	}
	return api.ListPdfToolJobs200JSONResponse{
		Data: data,
		Meta: pageMeta(page, perPage, total, totalPages),
	}, nil
}

// GetPdfToolJob handles GET /v1/admin/pdf-tools/jobs/{id}.
func (h *PDFToolsHandler) GetPdfToolJob(ctx context.Context, request api.GetPdfToolJobRequestObject) (api.GetPdfToolJobResponseObject, error) {
	if h.service == nil {
		return api.GetPdfToolJob503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse(pdfToolsUnavailable())}, nil
	}
	detail, err := h.service.GetJob(ctx, int64(request.Id))
	if err != nil {
		switch {
		case errors.Is(err, pdfjobs.ErrJobNotFound):
			return api.GetPdfToolJob404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(pdfJobNotFound())}, nil
		default:
			h.logger.Error("get PDF job failed", "job_id", request.Id, "error", err)
			return api.GetPdfToolJob500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
		}
	}
	return api.GetPdfToolJob200JSONResponse(newPDFJobDetail(detail)), nil
}

// UpdatePdfToolJobMarkdown handles PUT /v1/admin/pdf-tools/jobs/{id}/markdown.
func (h *PDFToolsHandler) UpdatePdfToolJobMarkdown(ctx context.Context, request api.UpdatePdfToolJobMarkdownRequestObject) (api.UpdatePdfToolJobMarkdownResponseObject, error) {
	if h.service == nil {
		return api.UpdatePdfToolJobMarkdown503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse(pdfToolsUnavailable())}, nil
	}
	if request.Body == nil {
		return api.UpdatePdfToolJobMarkdown422JSONResponse(validationResponse("markdown", "markdown wajib berupa string")), nil
	}
	detail, err := h.service.UpdateMarkdown(ctx, int64(request.Id), request.Body.Markdown)
	if err != nil {
		switch {
		case errors.Is(err, pdfjobs.ErrJobNotFound):
			return api.UpdatePdfToolJobMarkdown404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(pdfJobNotFound())}, nil
		case errors.Is(err, pdfjobs.ErrJobNotEditable):
			return api.UpdatePdfToolJobMarkdown409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("JOB_NOT_EDITABLE", "Markdown hanya dapat diedit setelah job berhasil diproses"))}, nil
		case errors.Is(err, pdfjobs.ErrMarkdownTooLarge):
			return api.UpdatePdfToolJobMarkdown422JSONResponse(errorResponseWithDetails("MARKDOWN_TOO_LARGE", "Markdown melebihi batas 1.000.000 byte UTF-8", api.ErrorDetail{Field: "markdown", Message: "Maksimal 1.000.000 byte UTF-8"})), nil
		case errors.Is(err, pdfjobs.ErrMarkdownInvalid):
			return api.UpdatePdfToolJobMarkdown422JSONResponse(validationResponse("markdown", "Markdown mengandung karakter yang tidak didukung")), nil
		default:
			h.logger.Error("update PDF job markdown failed", "job_id", request.Id, "error", err)
			return api.UpdatePdfToolJobMarkdown500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
		}
	}
	return api.UpdatePdfToolJobMarkdown200JSONResponse(newPDFJobDetail(detail)), nil
}

// GetPdfToolSettings handles GET /v1/admin/pdf-tools/settings.
func (h *PDFToolsHandler) GetPdfToolSettings(ctx context.Context, _ api.GetPdfToolSettingsRequestObject) (api.GetPdfToolSettingsResponseObject, error) {
	if h.settings == nil {
		return api.GetPdfToolSettings503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse(pdfToolsUnavailable())}, nil
	}
	meta, err := h.settings.Metadata(ctx)
	if err != nil {
		h.logger.Error("get PDF tool settings failed", "error", err)
		return api.GetPdfToolSettings500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetPdfToolSettings200JSONResponse(newPdfToolSettingsResponse(meta)), nil
}

// UpdatePdfToolSettings handles PUT /v1/admin/pdf-tools/settings. Strict JSON
// validation (unknown fields, required fields, body limit) runs in
// StrictPDFToolsRequestBodies before this method.
func (h *PDFToolsHandler) UpdatePdfToolSettings(ctx context.Context, request api.UpdatePdfToolSettingsRequestObject) (api.UpdatePdfToolSettingsResponseObject, error) {
	if h.settings == nil {
		return api.UpdatePdfToolSettings503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse(pdfToolsUnavailable())}, nil
	}
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.UpdatePdfToolSettings401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	if request.Body == nil {
		return api.UpdatePdfToolSettings422JSONResponse(validationResponse("body", "Request JSON tidak valid")), nil
	}
	input := pdftools.SettingsUpdate{BaseURL: request.Body.BaseUrl, ModelName: request.Body.ModelName}
	if request.Body.ApiKey != nil {
		input.APIKey = *request.Body.ApiKey
	}
	meta, err := h.settings.Update(ctx, user.ID, input)
	if err != nil {
		var validationErr *pdftools.ValidationError
		if errors.As(err, &validationErr) {
			return api.UpdatePdfToolSettings422JSONResponse(errorResponseWithDetails("VALIDATION_ERROR", "Request tidak valid", api.ErrorDetail{Field: validationErr.Field, Message: validationErr.Message})), nil
		}
		h.logger.Error("update PDF tool settings failed", "error", err)
		return api.UpdatePdfToolSettings500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.UpdatePdfToolSettings200JSONResponse(newPdfToolSettingsResponse(meta)), nil
}

// TestPdfToolSettings handles POST /v1/admin/pdf-tools/settings/test. It never
// persists settings; provider/network failures are returned as 200 with
// ok=false and a fixed safe code/message, while invalid/missing configuration
// is 422 VALIDATION_ERROR with a field.
func (h *PDFToolsHandler) TestPdfToolSettings(ctx context.Context, request api.TestPdfToolSettingsRequestObject) (api.TestPdfToolSettingsResponseObject, error) {
	if h.settings == nil {
		return api.TestPdfToolSettings503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse(pdfToolsUnavailable())}, nil
	}
	if _, ok := requestctx.User(ctx); !ok {
		return api.TestPdfToolSettings401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	input := pdftools.SettingsTestInput{}
	if request.Body != nil {
		if request.Body.BaseUrl != nil {
			input.BaseURL = *request.Body.BaseUrl
		}
		if request.Body.ModelName != nil {
			input.ModelName = *request.Body.ModelName
		}
		if request.Body.ApiKey != nil {
			input.APIKey = *request.Body.ApiKey
		}
	}
	result, err := h.settings.TestConnection(ctx, input)
	if err != nil {
		var validationErr *pdftools.ValidationError
		if errors.As(err, &validationErr) {
			return api.TestPdfToolSettings422JSONResponse(errorResponseWithDetails("VALIDATION_ERROR", "Request tidak valid", api.ErrorDetail{Field: validationErr.Field, Message: validationErr.Message})), nil
		}
		h.logger.Error("test PDF tool settings connection failed", "error", err)
		return api.TestPdfToolSettings500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.TestPdfToolSettings200JSONResponse(newPdfToolTestResultResponse(result)), nil
}

// GetPdfToolJobAsset handles GET /v1/admin/pdf-tools/jobs/{id}/assets/{filename}.
func (h *PDFToolsHandler) GetPdfToolJobAsset(ctx context.Context, request api.GetPdfToolJobAssetRequestObject) (api.GetPdfToolJobAssetResponseObject, error) {
	if h.service == nil {
		return api.GetPdfToolJobAsset503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse(pdfToolsUnavailable())}, nil
	}
	if !pdftools.ValidAssetName(request.Filename) {
		return api.GetPdfToolJobAsset404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(pdfAssetNotFound())}, nil
	}
	assetFile, err := h.service.OpenAsset(ctx, int64(request.Id), request.Filename)
	if err != nil {
		switch {
		case errors.Is(err, pdfjobs.ErrJobNotFound), errors.Is(err, pdfjobs.ErrAssetNotFound):
			return api.GetPdfToolJobAsset404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(pdfAssetNotFound())}, nil
		default:
			h.logger.Error("open PDF job asset failed", "job_id", request.Id, "error", err)
			return api.GetPdfToolJobAsset500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
		}
	}
	body := assetFile.File
	length := assetFile.Asset.Bytes
	switch assetFile.Asset.Mime {
	case "image/png":
		return api.GetPdfToolJobAsset200ImagepngResponse{Body: body, ContentLength: length}, nil
	case "image/jpeg":
		return api.GetPdfToolJobAsset200ImagejpegResponse{Body: body, ContentLength: length}, nil
	case "image/webp":
		return api.GetPdfToolJobAsset200ImagewebpResponse{Body: body, ContentLength: length}, nil
	default:
		_ = body.Close()
		return api.GetPdfToolJobAsset404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(pdfAssetNotFound())}, nil
	}
}

// DownloadPdfToolJobZip handles GET /v1/admin/pdf-tools/jobs/{id}/download.
func (h *PDFToolsHandler) DownloadPdfToolJobZip(ctx context.Context, request api.DownloadPdfToolJobZipRequestObject) (api.DownloadPdfToolJobZipResponseObject, error) {
	if h.service == nil {
		return api.DownloadPdfToolJobZip503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse(pdfToolsUnavailable())}, nil
	}
	archive, err := h.service.BuildImportZip(ctx, int64(request.Id))
	if err != nil {
		var exportErr *pdftools.ExportError
		switch {
		case errors.Is(err, pdfjobs.ErrJobNotFound):
			return api.DownloadPdfToolJobZip404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(pdfJobNotFound())}, nil
		case errors.Is(err, pdfjobs.ErrJobNotReady):
			return api.DownloadPdfToolJobZip409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("JOB_NOT_READY", "Job belum berhasil diproses"))}, nil
		case errors.As(err, &exportErr):
			return api.DownloadPdfToolJobZip422JSONResponse(errorResponse(exportErr.Code, exportErr.Message)), nil
		default:
			h.logger.Error("build PDF job import zip failed", "job_id", request.Id, "error", err)
			return api.DownloadPdfToolJobZip500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
		}
	}
	return api.DownloadPdfToolJobZip200ApplicationzipResponse{Body: bytes.NewReader(archive), ContentLength: int64(len(archive))}, nil
}

// DeletePdfToolJob handles DELETE /v1/admin/pdf-tools/jobs/{id}.
func (h *PDFToolsHandler) DeletePdfToolJob(ctx context.Context, request api.DeletePdfToolJobRequestObject) (api.DeletePdfToolJobResponseObject, error) {
	if h.service == nil {
		return api.DeletePdfToolJob503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse(pdfToolsUnavailable())}, nil
	}
	err := h.service.DeleteJob(ctx, int64(request.Id))
	if err != nil {
		switch {
		case errors.Is(err, pdfjobs.ErrJobNotFound):
			return api.DeletePdfToolJob404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(pdfJobNotFound())}, nil
		case errors.Is(err, pdfjobs.ErrJobActive):
			return api.DeletePdfToolJob409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("JOB_ACTIVE", "Job yang masih antre atau berjalan tidak dapat dihapus"))}, nil
		default:
			h.logger.Error("delete PDF job failed", "job_id", request.Id, "error", err)
			return api.DeletePdfToolJob500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
		}
	}
	return api.DeletePdfToolJob204Response{}, nil
}

// pdfToolsStrictServerOptions adapts generated strict-handler request decode
// failures to the PDF tools field names. Body size and strict JSON checks run
// earlier in StrictPDFToolsRequestBodies, so multipart is the usual error here.
func pdfToolsStrictServerOptions() api.StrictHTTPServerOptions {
	return api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			if strings.Contains(err.Error(), "multipart") {
				writeAuthValidationError(w, "file", "Request multipart tidak valid")
				return
			}
			writeAuthValidationError(w, "markdown", "Request JSON tidak valid")
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, _ error) {
			slog.Error("generated PDF tools handler failed")
			writeAuthInternalError(w)
		},
	}
}

// RegisterAdminPDFToolsRoutes mounts the generated PDF tools routes on a
// dedicated mux. The surrounding RequireAuth + RequireAdmin middleware in the
// router protects them; these routes are never mounted publicly.
func RegisterAdminPDFToolsRoutes(mux *http.ServeMux, pdfToolsHandler *PDFToolsHandler) {
	if pdfToolsHandler == nil {
		return
	}
	pdfMux := http.NewServeMux()
	strict := api.NewStrictHandlerWithOptions(strictAPIHandlers{PDFToolsHandler: pdfToolsHandler}, nil, pdfToolsStrictServerOptions())
	api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:       pdfMux,
		ErrorHandlerFunc: lessonRequestValidationError,
	})
	pdfMux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_ = WriteError(w, http.StatusNotFound, "NOT_FOUND", "Resource tidak ditemukan")
	})
	routes := PDFToolsAvailabilityGuard(pdfToolsHandler, PDFToolsPrivateResponseHeaders(StrictPDFToolsRequestBodies(pdfMux)))
	mux.Handle("/v1/admin/pdf-tools/", routes)
}

// PDFToolsAvailabilityGuard answers 503 before any multipart/JSON body parsing
// when the feature is disabled or not fully configured.
func PDFToolsAvailabilityGuard(pdfToolsHandler *PDFToolsHandler, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if pdfToolsHandler.service == nil || pdfToolsHandler.settings == nil {
			_ = WriteError(w, http.StatusServiceUnavailable, "PDF_TOOLS_UNAVAILABLE", "Fitur PDF tools sedang tidak tersedia")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// StrictPDFToolsRequestBodies enforces body limits before generated decoding
// and performs strict JSON validation for the markdown update endpoint
// (unknown fields, trailing data, invalid UTF-8, missing/null markdown).
func StrictPDFToolsRequestBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/admin/pdf-tools/jobs":
			r.Body = http.MaxBytesReader(w, r.Body, pdfjobs.MaxPDFBytes+pdfUploadBodyOverhead)
			next.ServeHTTP(w, r)
			return
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/v1/admin/pdf-tools/jobs/") && strings.HasSuffix(r.URL.Path, "/markdown"):
			if !validatePDFMarkdownBody(w, r) {
				return
			}
		case r.Method == http.MethodPut && r.URL.Path == "/v1/admin/pdf-tools/settings":
			if !validatePDFSettingsBody(w, r) {
				return
			}
		case r.Method == http.MethodPost && r.URL.Path == "/v1/admin/pdf-tools/settings/test":
			if !validatePDFSettingsTestBody(w, r) {
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// validatePDFSettingsTestBody strictly validates the optional override body
// for POST /v1/admin/pdf-tools/settings/test: a JSON object with only
// base_url (string), model_name (string), api_key (string or null).
func validatePDFSettingsTestBody(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, pdfSettingsBodyLimit)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		if isMaxBytesError(err) {
			_ = WriteError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Ukuran request melebihi batas")
			return false
		}
		writeAuthValidationError(w, "body", "Request JSON tidak valid")
		return false
	}
	if !utf8.Valid(body) {
		writeAuthValidationError(w, "body", "Request JSON tidak valid")
		return false
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		writeAuthValidationError(w, "body", "Request harus berupa objek JSON")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	var fields map[string]json.RawMessage
	if err := decoder.Decode(&fields); err != nil || fields == nil {
		writeAuthValidationError(w, "body", "Request JSON tidak valid")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeAuthValidationError(w, "body", "Request JSON tidak valid")
		return false
	}
	for key, raw := range fields {
		trimmedRaw := bytes.TrimSpace(raw)
		switch key {
		case "base_url":
			if len(trimmedRaw) == 0 || trimmedRaw[0] != '"' {
				writeAuthValidationError(w, "base_url", "base_url wajib berupa string")
				return false
			}
			var value string
			if err := json.Unmarshal(trimmedRaw, &value); err != nil {
				writeAuthValidationError(w, "base_url", "base_url wajib berupa string")
				return false
			}
		case "model_name":
			if len(trimmedRaw) == 0 || trimmedRaw[0] != '"' {
				writeAuthValidationError(w, "model_name", "model_name wajib berupa string")
				return false
			}
			var value string
			if err := json.Unmarshal(trimmedRaw, &value); err != nil {
				writeAuthValidationError(w, "model_name", "model_name wajib berupa string")
				return false
			}
		case "api_key":
			if bytes.Equal(trimmedRaw, []byte("null")) {
				continue
			}
			if len(trimmedRaw) == 0 || trimmedRaw[0] != '"' {
				writeAuthValidationError(w, "api_key", "api_key wajib berupa string atau null")
				return false
			}
			var value string
			if err := json.Unmarshal(trimmedRaw, &value); err != nil {
				writeAuthValidationError(w, "api_key", "api_key wajib berupa string atau null")
				return false
			}
		default:
			writeAuthValidationError(w, "body", "Field tidak dikenal")
			return false
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return true
}

func validatePDFSettingsBody(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, pdfSettingsBodyLimit)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		if isMaxBytesError(err) {
			_ = WriteError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Ukuran request melebihi batas")
			return false
		}
		writeAuthValidationError(w, "body", "Request JSON tidak valid")
		return false
	}
	if !utf8.Valid(body) {
		writeAuthValidationError(w, "body", "Request JSON tidak valid")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var payload struct {
		BaseURL   *string `json:"base_url"`
		ModelName *string `json:"model_name"`
		APIKey    *string `json:"api_key"`
	}
	if err := decoder.Decode(&payload); err != nil {
		writeAuthValidationError(w, "body", "Request JSON tidak valid")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeAuthValidationError(w, "body", "Request JSON tidak valid")
		return false
	}
	if payload.BaseURL == nil {
		writeAuthValidationError(w, "base_url", "base_url wajib berupa string")
		return false
	}
	if payload.ModelName == nil {
		writeAuthValidationError(w, "model_name", "model_name wajib berupa string")
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return true
}

func validatePDFMarkdownBody(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, pdfMarkdownBodyLimit)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		if isMaxBytesError(err) {
			_ = WriteError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Ukuran request melebihi batas")
			return false
		}
		writeAuthValidationError(w, "markdown", "Request JSON tidak valid")
		return false
	}
	if !utf8.Valid(body) {
		writeAuthValidationError(w, "markdown", "Request JSON tidak valid")
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var payload struct {
		Markdown *string `json:"markdown"`
	}
	if err := decoder.Decode(&payload); err != nil {
		writeAuthValidationError(w, "markdown", "Request JSON tidak valid")
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeAuthValidationError(w, "markdown", "Request JSON tidak valid")
		return false
	}
	if payload.Markdown == nil {
		writeAuthValidationError(w, "markdown", "markdown wajib berupa string")
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return true
}

// PDFToolsPrivateResponseHeaders adds private caching and safety headers to
// GET responses under the PDF tools job path (assets and ZIP download). The
// generated binary responses set Content-Type/Content-Length themselves.
func PDFToolsPrivateResponseHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/admin/pdf-tools/jobs/") {
			w = &pdfToolsHeaderWriter{ResponseWriter: w, request: r}
		}
		next.ServeHTTP(w, r)
	})
}

type pdfToolsHeaderWriter struct {
	http.ResponseWriter
	request     *http.Request
	wroteHeader bool
}

func (w *pdfToolsHeaderWriter) WriteHeader(status int) {
	if !w.wroteHeader {
		w.wroteHeader = true
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		if w.request.Method == http.MethodGet && strings.HasSuffix(w.request.URL.Path, "/download") {
			header.Set("Cache-Control", "no-store")
			if status == http.StatusOK {
				if id, ok := pdfJobIDFromDownloadPath(w.request.URL.Path); ok {
					header.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fmt.Sprintf("pdf-soal-%d.zip", id)))
				}
			}
		} else {
			header.Set("Cache-Control", "private, no-store")
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *pdfToolsHeaderWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func pdfJobIDFromDownloadPath(path string) (int64, bool) {
	segments := strings.Split(strings.Trim(path, "/"), "/")
	for i := 0; i+3 < len(segments); i++ {
		if segments[i] == "pdf-tools" && segments[i+1] == "jobs" && segments[i+3] == "download" {
			id, err := strconv.ParseInt(segments[i+2], 10, 64)
			return id, err == nil && id > 0
		}
	}
	return 0, false
}

func newPDFJobSummary(job entity.PDFJob) api.PdfJobSummary {
	return api.PdfJobSummary{
		Id:               job.ID,
		Status:           api.PdfJobStatus(job.Status),
		OriginalFilename: job.OriginalFilename,
		Stage:            job.ProgressStage,
		Current:          job.ProgressCurrent,
		Total:            job.ProgressTotal,
		ProgressMessage:  job.ProgressMessage,
		ErrorCode:        job.ErrorCode,
		ErrorMessage:     job.ErrorMessage,
		CreatedAt:        timezone.InGMT7(job.CreatedAt),
		StartedAt:        pdfTimePointer(job.StartedAt),
		FinishedAt:       pdfTimePointer(job.FinishedAt),
		UpdatedAt:        timezone.InGMT7(job.UpdatedAt),
	}
}

func newPDFJobDetail(detail pdftools.JobDetail) api.PdfJobDetail {
	job := detail.Job
	summary := newPDFJobSummary(job)
	assets := make([]api.PdfJobAsset, 0, len(detail.Assets))
	for _, asset := range detail.Assets {
		assets = append(assets, api.PdfJobAsset{
			Name:  asset.Name,
			Kind:  api.PdfJobAssetKind(asset.Kind),
			Mime:  asset.Mime,
			Bytes: asset.Bytes,
			Url:   fmt.Sprintf("/v1/admin/pdf-tools/jobs/%d/assets/%s", job.ID, url.PathEscape(asset.Name)),
		})
	}
	markdownBytes := 0
	if job.Markdown != nil {
		markdownBytes = len(*job.Markdown)
	}
	var resultSummary *map[string]any
	if len(job.ResultSummary) > 0 {
		var parsed map[string]any
		if err := json.Unmarshal(job.ResultSummary, &parsed); err == nil && parsed != nil {
			resultSummary = &parsed
		}
	}
	return api.PdfJobDetail{
		Assets:           assets,
		CreatedAt:        summary.CreatedAt,
		Current:          summary.Current,
		ErrorCode:        summary.ErrorCode,
		ErrorMessage:     summary.ErrorMessage,
		FinishedAt:       summary.FinishedAt,
		Id:               summary.Id,
		Markdown:         job.Markdown,
		MarkdownBytes:    markdownBytes,
		OriginalFilename: summary.OriginalFilename,
		ProgressMessage:  summary.ProgressMessage,
		ResultSummary:    resultSummary,
		Stage:            summary.Stage,
		StartedAt:        summary.StartedAt,
		Status:           summary.Status,
		Total:            summary.Total,
		UpdatedAt:        summary.UpdatedAt,
	}
}

func pdfTimePointer(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	converted := timezone.InGMT7(*value)
	return &converted
}

func pdfToolsUnavailable() api.ErrorResponse {
	return errorResponse("PDF_TOOLS_UNAVAILABLE", "Fitur PDF tools sedang tidak tersedia")
}

func pdfJobNotFound() api.ErrorResponse {
	return errorResponse("NOT_FOUND", "Job tidak ditemukan")
}

func pdfAssetNotFound() api.ErrorResponse {
	return errorResponse("NOT_FOUND", "Aset tidak ditemukan")
}

func errorResponseWithDetails(code, message string, details ...api.ErrorDetail) api.ErrorResponse {
	return api.ErrorResponse{Error: api.Error{Code: code, Message: message, Details: &details}}
}

func pdfCreateConflict(code, message string) api.CreatePdfToolJobResponseObject {
	return api.CreatePdfToolJob409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse(code, message))}
}

func newPdfToolSettingsResponse(meta pdftools.SettingsMetadata) api.PdfToolSettings {
	source := api.PdfToolSettingsSource(meta.Source)
	switch source {
	case api.Database, api.Env, api.None:
	default:
		source = api.None
	}
	return api.PdfToolSettings{
		BaseUrl:    meta.BaseURL,
		ModelName:  meta.ModelName,
		ApiKeySet:  meta.APIKeySet,
		Configured: meta.Configured,
		Source:     source,
		UpdatedAt:  pdfTimePointer(meta.UpdatedAt),
	}
}

func newPdfToolTestResultResponse(result pdftools.SettingsTestResult) api.PdfToolSettingsTestResult {
	latency := result.LatencyMS
	if latency < 0 {
		latency = 0
	}
	return api.PdfToolSettingsTestResult{
		Ok:        result.OK,
		Code:      pdfToolTestCode(result.Code),
		Message:   result.Message,
		LatencyMs: latency,
		ModelName: result.ModelName,
	}
}

func pdfToolTestCode(code string) api.PdfToolTestCode {
	switch code {
	case pdftools.ProviderCodeConnected:
		return api.CONNECTED
	case pdftools.ProviderCodeAuthFailed:
		return api.PROVIDERAUTHFAILED
	case pdftools.ProviderCodeModelNotFound:
		return api.PROVIDERMODELNOTFOUND
	case pdftools.ProviderCodeRateLimited:
		return api.PROVIDERRATELIMITED
	case pdftools.ProviderCodeUnavailable:
		return api.PROVIDERUNAVAILABLE
	case pdftools.ProviderCodeUnreachable:
		return api.PROVIDERUNREACHABLE
	default:
		return api.PROVIDERINVALIDRESPONSE
	}
}

func pdfCreateValidation(field, message string) api.CreatePdfToolJobResponseObject {
	return api.CreatePdfToolJob422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse(field, message))}
}

func pdfCreateUnavailable() api.CreatePdfToolJobResponseObject {
	return api.CreatePdfToolJob503JSONResponse{ServiceUnavailableJSONResponse: api.ServiceUnavailableJSONResponse(pdfToolsUnavailable())}
}

func pdfListValidation(field, message string) api.ListPdfToolJobsResponseObject {
	return api.ListPdfToolJobs422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse(field, message))}
}
